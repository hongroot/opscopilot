package kubernetes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDiagnosticBundle(t *testing.T,root,tenant,ref,serverURL string,certDER []byte){
	t.Helper()
	sum:=sha256.Sum256([]byte(tenant));dir:=filepath.Join(root,hex.EncodeToString(sum[:]))
	if err:=os.MkdirAll(dir,0700);err!=nil{t.Fatal(err)}
	ca:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:certDER})
	raw,err:=json.Marshal(CredentialBundle{APIServer:serverURL,BearerToken:"test-token",CAPEM:string(ca)});if err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(dir,ref+".json"),raw,0600);err!=nil{t.Fatal(err)}
}

func TestReadOnlyEventsWorkloadsPVCAndDiagnostics(t *testing.T){
	mux:=http.NewServeMux()
	mux.HandleFunc("/api/v1/nodes",func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"node-b"},"status":{"conditions":[{"type":"Ready","status":"False"}]}}]}`))})
	mux.HandleFunc("/api/v1/pods",func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"api-0","namespace":"production"},"spec":{"nodeName":"node-b"},"status":{"phase":"Failed","conditions":[{"type":"PodScheduled","status":"False","reason":"Unschedulable","message":"0/3 nodes available: insufficient nvidia.com/gpu password=schedule-secret"}],"containerStatuses":[{"name":"api","restartCount":12,"state":{"waiting":{"reason":"CrashLoopBackOff","message":"retry password=do-not-leak"}},"lastState":{"terminated":{"reason":"OOMKilled","exitCode":137}}}]}}]}`))})
	mux.HandleFunc("/api/v1/events",func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(`{"metadata":{"continue":"next-page"},"items":[{"metadata":{"name":"mount-failed","namespace":"production"},"involvedObject":{"kind":"Pod","name":"api-0"},"type":"Warning","reason":"FailedMount","message":"volume mount failed password=do-not-leak","count":3}]}`))})
	mux.HandleFunc("/apis/apps/v1/deployments",func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"api","namespace":"production"},"spec":{"replicas":2},"status":{"readyReplicas":0,"availableReplicas":0,"updatedReplicas":1}}]}`))})
	mux.HandleFunc("/apis/apps/v1/statefulsets",func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(`{"metadata":{},"items":[]}`))})
	mux.HandleFunc("/apis/apps/v1/daemonsets",func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"agent","namespace":"kube-system"},"status":{"desiredNumberScheduled":2,"numberReady":1,"numberAvailable":1,"updatedNumberScheduled":2}}]}`))})
	mux.HandleFunc("/api/v1/persistentvolumeclaims",func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(`{"metadata":{},"items":[{"metadata":{"name":"data","namespace":"production"},"spec":{"storageClassName":"fast","volumeName":"pv-1","accessModes":["ReadWriteOnce"]},"status":{"phase":"Pending","capacity":{"storage":"20Gi"}}}]}`))})
	server:=httptest.NewTLSServer(mux);defer server.Close()
	root:=t.TempDir();writeDiagnosticBundle(t,root,"tenant-a","prod",server.URL,server.Certificate().Raw)
	connector:=NewConnector(root);ref:=ClusterRef{TenantID:"tenant-a",ClusterID:"cluster-a",CredentialRef:"prod"}
	events,truncated,err:=connector.ListEvents(context.Background(),ref,"",100)
	if err!=nil{t.Fatal(err)}
	if len(events)!=1||!truncated{t.Fatalf("unexpected events: %#v truncated=%v",events,truncated)}
	if strings.Contains(events[0].Message,"do-not-leak")||!strings.Contains(events[0].Message,"[redacted]"){t.Fatalf("event secret was not redacted: %q",events[0].Message)}
	workloads,_,err:=connector.ListWorkloads(context.Background(),ref,"",100)
	if err!=nil{t.Fatal(err)}
	if len(workloads)!=2||workloads[0].Kind==""{t.Fatalf("unexpected workloads: %#v",workloads)}
	pvcs,_,err:=connector.ListPersistentVolumeClaims(context.Background(),ref,"",100)
	if err!=nil{t.Fatal(err)}
	if len(pvcs)!=1||pvcs[0].Phase!="Pending"||pvcs[0].Capacity!="20Gi"{t.Fatalf("unexpected PVCs: %#v",pvcs)}
	report,err:=connector.Diagnostics(context.Background(),ref,"",100)
	if err!=nil{t.Fatal(err)}
	codes:=map[string]bool{};for _,finding:=range report.Findings{codes[finding.Code]=true
		if finding.Code == "CONTAINER_OOM_KILLED" && !strings.Contains(finding.Evidence, "container=api reason=OOMKilled restart_count=12 exit_code=137") {
			t.Fatalf("incorrect previous termination evidence: %s", finding.Evidence)
		}
	}
	for _,code:=range []string{"NODE_NOT_READY","POD_FAILED","POD_UNSCHEDULABLE","GPU_SCHEDULING_INSUFFICIENT","CONTAINER_RESTARTS_HIGH","CONTAINER_CRASH_LOOP","CONTAINER_OOM_KILLED","VOLUME_MOUNT_FAILED","WORKLOAD_REPLICAS_UNREADY","PVC_NOT_BOUND"}{if !codes[code]{t.Fatalf("diagnostic finding %s missing: %#v",code,report.Findings)}}
	if !report.Truncated{t.Fatal("event continuation did not propagate to report")}
	for _,finding:=range report.Findings{for _,secret:=range []string{"do-not-leak","schedule-secret"}{if strings.Contains(finding.Evidence,secret){t.Fatalf("diagnostic evidence leaked secret %q: %#v",secret,finding)}}}
}

func TestNamespaceScopedResourcePathValidation(t *testing.T){
	path,err:=resourceCollectionPath("/api/v1","production","events")
	if err!=nil||path!="/api/v1/namespaces/production/events"{t.Fatalf("unexpected namespace path %q err=%v",path,err)}
	for _,namespace:=range []string{"bad/name","UPPER","",strings.Repeat("a",64)}{
		if namespace==""{continue}
		if _,err:=resourceCollectionPath("/api/v1",namespace,"events");err==nil{t.Fatalf("invalid namespace %q accepted",namespace)}
	}
}

func TestStorageWarningClassification(t *testing.T) {
	for _, tc := range []struct{ reason, message, code, severity string }{
		{"FailedMount", "secret not found", "VOLUME_MOUNT_FAILED", "critical"},
		{"FailedMapVolume", "map failed", "VOLUME_MOUNT_FAILED", "critical"},
		{"FailedAttachVolume", "timeout", "VOLUME_ATTACH_FAILED", "critical"},
		{"FailedAttachVolume", "Multi-Attach error for volume", "VOLUME_MULTI_ATTACH", "critical"},
		{"ProvisioningFailed", "quota", "PVC_PROVISIONING_FAILED", "warning"},
		{"FileSystemResizeFailed", "filesystem", "VOLUME_RESIZE_FAILED", "warning"},
		{"FailedScheduling", "unbound claims", "K8S_WARNING_EVENT", "critical"},
		{"BackOff", "other", "K8S_WARNING_EVENT", "warning"},
	} {
		f := warningFinding(Event{Reason: tc.reason, Message: tc.message + " password=hidden", Namespace: "ml", InvolvedName: "train", Count: 3})
		if f.Code != tc.code || f.Severity != tc.severity || f.Namespace != "ml" || f.ResourceName != "train" || strings.Contains(f.Evidence, "hidden") {
			t.Errorf("%s: unexpected finding %+v", tc.reason, f)
		}
	}
}
