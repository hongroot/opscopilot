package app

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	k8s "github.com/hongroot/opscopilot/internal/connectors/kubernetes"
	"github.com/hongroot/opscopilot/internal/authz"
)

var ErrKubernetesClusterNotFound=errors.New("Kubernetes cluster not found")
var clusterIDPattern=regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

type KubernetesCluster struct {
	TenantID string `json:"tenant_id,omitempty"`
	ClusterID string `json:"cluster_id"`
	DisplayName string `json:"display_name"`
	CredentialRef string `json:"credential_ref"`
	Enabled bool `json:"enabled"`
	CreatedBy string `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
}

type KubernetesRepository interface {
	CreateKubernetesCluster(context.Context,KubernetesCluster)error
	ListKubernetesClusters(context.Context,string,bool,int,int)([]KubernetesCluster,int,error)
	GetKubernetesCluster(context.Context,string,string)(KubernetesCluster,error)
	DisableKubernetesCluster(context.Context,string,string,time.Time)error
}

type KubernetesReader interface {
	Summary(context.Context,k8s.ClusterRef)(k8s.Summary,error)
	ListNodes(context.Context,k8s.ClusterRef,int)([]k8s.Node,bool,error)
	ListPods(context.Context,k8s.ClusterRef,string,int)([]k8s.Pod,bool,error)
	ListEvents(context.Context,k8s.ClusterRef,string,int)([]k8s.Event,bool,error)
	ListWorkloads(context.Context,k8s.ClusterRef,string,int)([]k8s.Workload,bool,error)
	ListPersistentVolumeClaims(context.Context,k8s.ClusterRef,string,int)([]k8s.PersistentVolumeClaim,bool,error)
	Diagnostics(context.Context,k8s.ClusterRef,string,int)(k8s.DiagnosticReport,error)
}

func (h *HTTPHandler) createKubernetesCluster(w http.ResponseWriter,r *http.Request){
	principal,ok:=requireAction(w,r,authz.ActionK8sManage);if !ok{return}
	repo,ok:=h.repository.(KubernetesRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"kubernetes_registry_unavailable","Kubernetes cluster registry is unavailable");return}
	var body struct{ClusterID string `json:"cluster_id"`;DisplayName string `json:"display_name"`;CredentialRef string `json:"credential_ref"`}
	if err:=decodeApprovalJSON(w,r,&body);err!=nil{writeError(w,http.StatusBadRequest,"invalid_json","provide one valid JSON object");return}
	body.ClusterID=strings.TrimSpace(body.ClusterID);body.DisplayName=strings.TrimSpace(body.DisplayName);body.CredentialRef=strings.TrimSpace(body.CredentialRef)
	if !clusterIDPattern.MatchString(body.ClusterID)||!clusterIDPattern.MatchString(body.CredentialRef)||body.DisplayName==""||len(body.DisplayName)>120{
		writeError(w,http.StatusUnprocessableEntity,"invalid_cluster","cluster_id and credential_ref must be safe identifiers; display_name is required and at most 120 characters");return
	}
	cluster:=KubernetesCluster{TenantID:principal.TenantID,ClusterID:body.ClusterID,DisplayName:body.DisplayName,CredentialRef:body.CredentialRef,Enabled:true,CreatedBy:principal.Subject,CreatedAt:time.Now().UTC()}
	if err:=repo.CreateKubernetesCluster(r.Context(),cluster);err!=nil{writeError(w,http.StatusConflict,"cluster_conflict","could not register Kubernetes cluster");return}
	writeJSON(w,http.StatusCreated,map[string]any{"cluster":cluster,"credential_status":"reference_only"})
}

func (h *HTTPHandler) listKubernetesClusters(w http.ResponseWriter,r *http.Request){
	principal,ok:=requireAction(w,r,authz.ActionK8sRead);if !ok{return}
	repo,ok:=h.repository.(KubernetesRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"kubernetes_registry_unavailable","Kubernetes cluster registry is unavailable");return}
	limit,offset:=50,0;var err error
	if raw:=r.URL.Query().Get("limit");raw!=""{limit,err=strconv.Atoi(raw)}
	if err==nil{if raw:=r.URL.Query().Get("offset");raw!=""{offset,err=strconv.Atoi(raw)}}
	if err!=nil||limit<1||limit>100||offset<0{writeError(w,http.StatusBadRequest,"invalid_pagination","limit must be 1..100 and offset non-negative");return}
	includeDisabled:=r.URL.Query().Get("include_disabled")=="true"
	clusters,total,err:=repo.ListKubernetesClusters(r.Context(),principal.TenantID,includeDisabled,limit,offset)
	if err!=nil{writeError(w,http.StatusServiceUnavailable,"kubernetes_registry_unavailable","could not list Kubernetes clusters");return}
	writeJSON(w,http.StatusOK,map[string]any{"clusters":clusters,"total":total,"limit":limit,"offset":offset})
}

func (h *HTTPHandler) disableKubernetesCluster(w http.ResponseWriter,r *http.Request){
	principal,ok:=requireAction(w,r,authz.ActionK8sManage);if !ok{return}
	repo,ok:=h.repository.(KubernetesRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"kubernetes_registry_unavailable","Kubernetes cluster registry is unavailable");return}
	if err:=repo.DisableKubernetesCluster(r.Context(),principal.TenantID,r.PathValue("id"),time.Now().UTC());errors.Is(err,ErrKubernetesClusterNotFound){writeError(w,http.StatusNotFound,"cluster_not_found","Kubernetes cluster was not found or already disabled");return}else if err!=nil{writeError(w,http.StatusServiceUnavailable,"cluster_disable_failed","could not disable Kubernetes cluster");return}
	writeJSON(w,http.StatusOK,map[string]string{"cluster_id":r.PathValue("id"),"status":"disabled"})
}

func (h *HTTPHandler) getKubernetesCluster(w http.ResponseWriter,r *http.Request)(KubernetesCluster,bool){
	principal,ok:=requireAction(w,r,authz.ActionK8sRead);if !ok{return KubernetesCluster{},false}
	repo,ok:=h.repository.(KubernetesRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"kubernetes_registry_unavailable","Kubernetes cluster registry is unavailable");return KubernetesCluster{},false}
	cluster,err:=repo.GetKubernetesCluster(r.Context(),principal.TenantID,r.PathValue("id"))
	if errors.Is(err,ErrKubernetesClusterNotFound){writeError(w,http.StatusNotFound,"cluster_not_found","Kubernetes cluster was not found");return cluster,false}
	if err!=nil{writeError(w,http.StatusServiceUnavailable,"kubernetes_registry_unavailable","could not load Kubernetes cluster");return cluster,false}
	if !cluster.Enabled{writeError(w,http.StatusConflict,"cluster_disabled","Kubernetes cluster is disabled");return cluster,false}
	if h.k8s==nil{writeError(w,http.StatusServiceUnavailable,"kubernetes_disconnected","no Kubernetes credential resolver is configured");return cluster,false}
	return cluster,true
}

func (h *HTTPHandler) getKubernetesSummary(w http.ResponseWriter,r *http.Request){
	cluster,ok:=h.getKubernetesCluster(w,r);if !ok{return}
	result,err:=h.k8s.Summary(r.Context(),k8s.ClusterRef{TenantID:cluster.TenantID,ClusterID:cluster.ClusterID,CredentialRef:cluster.CredentialRef})
	if err!=nil{writeKubernetesConnectorError(w,err,"Kubernetes read-only connection failed");return}
	writeJSON(w,http.StatusOK,map[string]any{"summary":result,"source":"live_kubernetes_api","read_only":true})
}

func (h *HTTPHandler) listKubernetesNodes(w http.ResponseWriter,r *http.Request){
	cluster,ok:=h.getKubernetesCluster(w,r);if !ok{return}
	limit,err:=parseKubernetesLimit(r.URL.Query().Get("limit"))
	if err!=nil{writeError(w,http.StatusBadRequest,"invalid_limit","limit must be 1..100");return}
	items,truncated,err:=h.k8s.ListNodes(r.Context(),k8s.ClusterRef{TenantID:cluster.TenantID,ClusterID:cluster.ClusterID,CredentialRef:cluster.CredentialRef},limit)
	if err!=nil{writeKubernetesConnectorError(w,err,"Kubernetes node query failed");return}
	writeJSON(w,http.StatusOK,map[string]any{"nodes":items,"count":len(items),"truncated":truncated,"read_only":true})
}

func (h *HTTPHandler) listKubernetesPods(w http.ResponseWriter,r *http.Request){
	cluster,ok:=h.getKubernetesCluster(w,r);if !ok{return}
	limit,err:=parseKubernetesLimit(r.URL.Query().Get("limit"))
	if err!=nil{writeError(w,http.StatusBadRequest,"invalid_limit","limit must be 1..100");return}
	items,truncated,err:=h.k8s.ListPods(r.Context(),k8s.ClusterRef{TenantID:cluster.TenantID,ClusterID:cluster.ClusterID,CredentialRef:cluster.CredentialRef},r.URL.Query().Get("namespace"),limit)
	if err!=nil{writeKubernetesConnectorError(w,err,"Kubernetes pod query failed");return}
	writeJSON(w,http.StatusOK,map[string]any{"pods":items,"count":len(items),"truncated":truncated,"read_only":true})
}

func (h *HTTPHandler) listKubernetesEvents(w http.ResponseWriter,r *http.Request){
	cluster,ok:=h.getKubernetesCluster(w,r);if !ok{return}
	limit,err:=parseKubernetesLimit(r.URL.Query().Get("limit"));if err!=nil{writeError(w,http.StatusBadRequest,"invalid_limit","limit must be 1..100");return}
	items,truncated,err:=h.k8s.ListEvents(r.Context(),k8s.ClusterRef{TenantID:cluster.TenantID,ClusterID:cluster.ClusterID,CredentialRef:cluster.CredentialRef},r.URL.Query().Get("namespace"),limit)
	if err!=nil{writeKubernetesConnectorError(w,err,"Kubernetes event query failed");return}
	writeJSON(w,http.StatusOK,map[string]any{"events":items,"count":len(items),"truncated":truncated,"read_only":true})
}

func (h *HTTPHandler) listKubernetesWorkloads(w http.ResponseWriter,r *http.Request){
	cluster,ok:=h.getKubernetesCluster(w,r);if !ok{return}
	limit,err:=parseKubernetesLimit(r.URL.Query().Get("limit"));if err!=nil{writeError(w,http.StatusBadRequest,"invalid_limit","limit must be 1..100");return}
	items,truncated,err:=h.k8s.ListWorkloads(r.Context(),k8s.ClusterRef{TenantID:cluster.TenantID,ClusterID:cluster.ClusterID,CredentialRef:cluster.CredentialRef},r.URL.Query().Get("namespace"),limit)
	if err!=nil{writeKubernetesConnectorError(w,err,"Kubernetes workload query failed");return}
	writeJSON(w,http.StatusOK,map[string]any{"workloads":items,"count":len(items),"truncated":truncated,"read_only":true})
}

func (h *HTTPHandler) listKubernetesStorage(w http.ResponseWriter,r *http.Request){
	cluster,ok:=h.getKubernetesCluster(w,r);if !ok{return}
	limit,err:=parseKubernetesLimit(r.URL.Query().Get("limit"));if err!=nil{writeError(w,http.StatusBadRequest,"invalid_limit","limit must be 1..100");return}
	items,truncated,err:=h.k8s.ListPersistentVolumeClaims(r.Context(),k8s.ClusterRef{TenantID:cluster.TenantID,ClusterID:cluster.ClusterID,CredentialRef:cluster.CredentialRef},r.URL.Query().Get("namespace"),limit)
	if err!=nil{writeKubernetesConnectorError(w,err,"Kubernetes storage query failed");return}
	writeJSON(w,http.StatusOK,map[string]any{"claims":items,"count":len(items),"truncated":truncated,"read_only":true})
}

func (h *HTTPHandler) getKubernetesDiagnostics(w http.ResponseWriter,r *http.Request){
	cluster,ok:=h.getKubernetesCluster(w,r);if !ok{return}
	limit,err:=parseKubernetesLimit(r.URL.Query().Get("limit"));if err!=nil{writeError(w,http.StatusBadRequest,"invalid_limit","limit must be 1..100");return}
	report,err:=h.k8s.Diagnostics(r.Context(),k8s.ClusterRef{TenantID:cluster.TenantID,ClusterID:cluster.ClusterID,CredentialRef:cluster.CredentialRef},r.URL.Query().Get("namespace"),limit)
	if err!=nil{writeKubernetesConnectorError(w,err,"Kubernetes diagnostic collection failed");return}
	writeJSON(w,http.StatusOK,map[string]any{"report":report,"read_only":true,"diagnostic_mode":"deterministic_rules"})
}

func writeKubernetesConnectorError(w http.ResponseWriter,err error,fallback string){
	if errors.Is(err,k8s.ErrInvalidNamespace){writeError(w,http.StatusBadRequest,"invalid_namespace","namespace must be a valid Kubernetes DNS label");return}
	if errors.Is(err,k8s.ErrCredentialUnavailable){writeError(w,http.StatusServiceUnavailable,"kubernetes_disconnected","tenant Kubernetes credential bundle is not mounted");return}
	writeError(w,http.StatusServiceUnavailable,"kubernetes_unavailable",fallback)
}

func parseKubernetesLimit(raw string)(int,error){
	if raw==""{return 50,nil}
	limit,err:=strconv.Atoi(raw)
	if err!=nil||limit<1||limit>100{return 0,errors.New("limit must be 1..100")}
	return limit,nil
}
