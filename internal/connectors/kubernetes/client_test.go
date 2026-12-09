package kubernetes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func writeBundle(t *testing.T,root,tenant,ref,serverURL string,certDER []byte) {
	t.Helper()
	sum:=sha256.Sum256([]byte(tenant))
	dir:=filepath.Join(root,hex.EncodeToString(sum[:]))
	if err:=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
	ca:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:certDER})
	raw,err:=json.Marshal(CredentialBundle{APIServer:serverURL,BearerToken:"unit-test-token",CAPEM:string(ca)})
	if err!=nil{t.Fatal(err)}
	path:=filepath.Join(dir,ref+".json")
	if err:=os.WriteFile(path,raw,0600);err!=nil{t.Fatal(err)}
}

func TestReadOnlyConnectorSummaryAndPodListing(t *testing.T) {
	mux:=http.NewServeMux()
	mux.HandleFunc("/version",func(w http.ResponseWriter,r *http.Request){if r.Method!=http.MethodGet{t.Errorf("non-GET method %s",r.Method)};if r.Header.Get("Authorization")!="Bearer unit-test-token"{t.Errorf("missing bearer token")};w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"gitVersion":"v1.31.4"}`))})
	mux.HandleFunc("/api/v1/nodes",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"node-a"},"status":{"conditions":[{"type":"Ready","status":"True"}],"nodeInfo":{"kubeletVersion":"v1.31.4"}}}]}`))})
	mux.HandleFunc("/api/v1/namespaces",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"default"}},{"metadata":{"name":"production"}}]}`))})
	mux.HandleFunc("/api/v1/pods",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"api-0","namespace":"production"},"spec":{"nodeName":"node-a"},"status":{"phase":"Running","containerStatuses":[{"restartCount":2}]}}]}`))})
	mux.HandleFunc("/api/v1/namespaces/production/pods",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"api-0","namespace":"production"},"spec":{"nodeName":"node-a"},"status":{"phase":"Running","containerStatuses":[{"restartCount":2}]}}]}`))})
	server:=httptest.NewTLSServer(mux);defer server.Close()
	root:=t.TempDir();writeBundle(t,root,"tenant-a","cluster-a",server.URL,server.Certificate().Raw)
	connector:=NewConnector(root);ref:=ClusterRef{TenantID:"tenant-a",ClusterID:"cluster-a",CredentialRef:"cluster-a"}
	summary,err:=connector.Summary(context.Background(),ref)
	if err!=nil{t.Fatal(err)}
	if summary.ServerVersion!="v1.31.4"||summary.NodeCount!=1||summary.ReadyNodeCount!=1||summary.NamespaceCount!=2||summary.PodCount!=1||summary.PodPhases["Running"]!=1{t.Fatalf("unexpected summary: %#v",summary)}
	nodes,truncatedNodes,err:=connector.ListNodes(context.Background(),ref,1000)
	if err!=nil{t.Fatal(err)}
	if truncatedNodes||len(nodes)!=1||!nodes[0].Ready||nodes[0].KubeletVersion!="v1.31.4"{t.Fatalf("unexpected nodes: %#v",nodes)}
	pods,truncatedPods,err:=connector.ListPods(context.Background(),ref,"production",20)
	if err!=nil{t.Fatal(err)}
	if truncatedPods||len(pods)!=1||pods[0].ContainerRestarts!=2||pods[0].NodeName!="node-a"{t.Fatalf("unexpected pods: %#v",pods)}
}

func TestCredentialReferenceCannotEscapeTenantSecretDirectory(t *testing.T) {
	connector:=NewConnector(t.TempDir())
	for _,ref:=range []string{"../other","/etc/passwd","a/b",""}{
		if _,err:=connector.credentialPath("tenant-a",ref);err==nil{t.Fatalf("credential ref %q was accepted",ref)}
	}
}

func TestCredentialBundlePermissionsAreRestricted(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){}));defer server.Close()
	root:=t.TempDir();writeBundle(t,root,"tenant-a","cluster-a",server.URL,server.Certificate().Raw)
	sum:=sha256.Sum256([]byte("tenant-a"));path:=filepath.Join(root,hex.EncodeToString(sum[:]),"cluster-a.json")
	connector:=NewConnector(root);ref:=ClusterRef{TenantID:"tenant-a",CredentialRef:"cluster-a"}
	if err:=os.Chmod(path,0440);err!=nil{t.Fatal(err)}
	if _,err:=connector.loadBundle(ref);err!=nil{t.Fatalf("dedicated fsGroup-readable bundle rejected: %v",err)}
	if err:=os.Chmod(path,0644);err!=nil{t.Fatal(err)}
	if _,err:=connector.loadBundle(ref);err==nil{t.Fatal("world-readable credential bundle was accepted")}
}

func TestAPIServerMustUseHTTPSOrigin(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){}));defer server.Close()
	ca:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:server.Certificate().Raw})
	valid:=CredentialBundle{APIServer:server.URL,BearerToken:"token",CAPEM:string(ca)}
	if err:=validateBundle(valid);err!=nil{t.Fatalf("valid HTTPS origin rejected: %v",err)}
	for _,apiServer:=range []string{"http://127.0.0.1:8080","https://user:pass@example.com","https://example.com/path","https://example.com?token=x"}{
		bundle:=valid;bundle.APIServer=apiServer
		if err:=validateBundle(bundle);err==nil{t.Fatalf("invalid API server accepted: %s",apiServer)}
	}
}


func TestMissingCredentialBundleIsExplicitlyDisconnected(t *testing.T) {
	connector:=NewConnector(t.TempDir())
	_,err:=connector.Summary(context.Background(),ClusterRef{TenantID:"tenant-a",ClusterID:"cluster-a",CredentialRef:"cluster-a"})
	if !errors.Is(err,ErrCredentialUnavailable){t.Fatalf("missing bundle error=%v, want ErrCredentialUnavailable",err)}
}
