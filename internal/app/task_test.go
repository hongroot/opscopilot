package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/testsuite"
	"github.com/hongroot/opscopilot/internal/auth"
	"github.com/hongroot/opscopilot/internal/policy"
	k8sconnector "github.com/hongroot/opscopilot/internal/connectors/kubernetes"
)

type memoryTaskRepository struct { states []TaskState; events []string; audit []AuditEvent; auditErr error; task TaskState; taskPlan TaskPlan; approvals map[string]Approval; policies map[string]policy.Rule; clusters map[string]KubernetesCluster }
func (m *memoryTaskRepository) CreateTask(context.Context, TaskInput) error { return nil }
func (m *memoryTaskRepository) UpdateTask(_ context.Context, _ string, state TaskState, event string) error { m.states=append(m.states,state); m.events=append(m.events,event); return nil }
func (m *memoryTaskRepository) GetTask(_ context.Context,tenant,id string)(TaskState,error){ if m.task.ID==id && m.task.TenantID==tenant{return m.task,nil}; return TaskState{},ErrTaskNotFound }
func (m *memoryTaskRepository) ListTasks(context.Context,string,int,int)([]TaskState,int,error){ return nil,0,nil }
func (m *memoryTaskRepository) GetTaskPlan(_ context.Context,tenant,id string)(TaskPlan,error){if m.taskPlan.TenantID==tenant&&m.taskPlan.TaskID==id{return m.taskPlan,nil};return TaskPlan{},ErrTaskNotFound}
func (m *memoryTaskRepository) AppendAudit(_ context.Context,e AuditEvent) error {
	if m.auditErr!=nil{return m.auditErr}
	e.ID=int64(len(m.audit)+1)
	for i:=len(m.audit)-1;i>=0;i--{if m.audit[i].TenantID==e.TenantID{e.PreviousHash=m.audit[i].EventHash;break}}
	if e.CreatedAt.IsZero(){e.CreatedAt=time.Now().UTC()}
	e.CanonicalPayload,_=CanonicalAuditPayload(e)
	e.EventHash,_=ComputeAuditEventHash(e)
	m.audit=append(m.audit,e);return nil
}
func (m *memoryTaskRepository) ListAuditEvents(_ context.Context,tenant string,after int64,limit int)([]AuditEvent,error){
	items:=[]AuditEvent{};for _,e:=range m.audit{if e.TenantID==tenant&&e.ID>after{items=append(items,e);if len(items)>=limit{break}}};return items,nil
}
func (m *memoryTaskRepository) VerifyAuditChain(_ context.Context,tenant string)(AuditVerification,error){
	items:=[]AuditEvent{};for _,e:=range m.audit{if e.TenantID==tenant{items=append(items,e)}};return VerifyAuditChain(items),nil
}
func (m *memoryTaskRepository) CreateApproval(_ context.Context,a Approval) error {
	if m.approvals==nil { m.approvals=map[string]Approval{} }
	for _,existing:=range m.approvals { if existing.TenantID==a.TenantID && existing.TaskID==a.TaskID && existing.Status==ApprovalPending { return errors.New("pending approval exists") } }
	m.approvals[a.ID]=a; return nil
}
func (m *memoryTaskRepository) GetApproval(_ context.Context,tenant,id string)(Approval,error){
	a,ok:=m.approvals[id];if !ok || a.TenantID!=tenant{return Approval{},ErrApprovalNotFound}
	if a.Status==ApprovalPending && !time.Now().Before(a.ExpiresAt){a.Status=ApprovalExpired;m.approvals[id]=a}
	return a,nil
}
func (m *memoryTaskRepository) DecideApproval(_ context.Context,tenant,id,approver,status,reason,digest string,now time.Time)(Approval,error){
	a,err:=m.GetApproval(context.Background(),tenant,id);if err!=nil{return a,err}
	if a.Status!=ApprovalPending{return a,ErrApprovalConflict}
	if approver==a.Requester{return a,errors.New("self approval")}
	if digest!=a.PlanDigest{return a,ErrApprovalPlanChanged}
	a.Status=status;a.Approver=approver;a.DecisionReason=reason;a.DecidedAt=&now;m.approvals[id]=a;return a,nil
}
func (m *memoryTaskRepository) RevokeApproval(_ context.Context,tenant,id,actor,reason string,now time.Time)error{
	a,err:=m.GetApproval(context.Background(),tenant,id);if err!=nil{return err}
	if a.Status!=ApprovalApproved||!now.Before(a.ExpiresAt){return ErrApprovalNotRevocable}
	a.Status=ApprovalRevoked;a.RevokedBy=actor;a.RevocationReason=reason;a.RevokedAt=&now;m.approvals[id]=a;return nil
}
func (m *memoryTaskRepository) ListApprovals(_ context.Context,tenant,status string,limit,offset int)([]Approval,int,error){
	items:=[]Approval{};for _,a:=range m.approvals{if a.TenantID==tenant&&(status==""||a.Status==status){items=append(items,a)}}
	total:=len(items);if offset>=len(items){return []Approval{},total,nil};end:=offset+limit;if end>len(items){end=len(items)};return items[offset:end],total,nil
}

func (m *memoryTaskRepository) CreatePolicy(_ context.Context,r policy.Rule) error {
	if m.policies==nil {m.policies=map[string]policy.Rule{}}
	if _,ok:=m.policies[r.ID];ok{return errors.New("duplicate policy")}
	m.policies[r.ID]=r;return nil
}
func (m *memoryTaskRepository) ListPolicies(_ context.Context,tenant string,includeDisabled bool,limit,offset int)([]policy.Rule,int,error){
	items:=[]policy.Rule{};for _,r:=range m.policies{if r.TenantID==tenant&&(includeDisabled||r.Enabled){items=append(items,r)}}
	total:=len(items);if offset>=len(items){return []policy.Rule{},total,nil};end:=offset+limit;if end>len(items){end=len(items)};return items[offset:end],total,nil
}
func (m *memoryTaskRepository) DisablePolicy(_ context.Context,tenant,id string,at time.Time)error{
	r,ok:=m.policies[id];if !ok||r.TenantID!=tenant||!r.Enabled{return ErrPolicyNotFound};r.Enabled=false;m.policies[id]=r;return nil
}

func (m *memoryTaskRepository) CreateKubernetesCluster(_ context.Context,cluster KubernetesCluster)error{
	if m.clusters==nil{m.clusters=map[string]KubernetesCluster{}}
	key:=cluster.TenantID+"/"+cluster.ClusterID
	if _,ok:=m.clusters[key];ok{return errors.New("duplicate cluster")}
	m.clusters[key]=cluster;return nil
}
func (m *memoryTaskRepository) ListKubernetesClusters(_ context.Context,tenant string,includeDisabled bool,limit,offset int)([]KubernetesCluster,int,error){
	items:=[]KubernetesCluster{};for _,cluster:=range m.clusters{if cluster.TenantID==tenant&&(includeDisabled||cluster.Enabled){items=append(items,cluster)}}
	total:=len(items);if offset>=len(items){return []KubernetesCluster{},total,nil};end:=offset+limit;if end>len(items){end=len(items)};return items[offset:end],total,nil
}
func (m *memoryTaskRepository) GetKubernetesCluster(_ context.Context,tenant,id string)(KubernetesCluster,error){
	cluster,ok:=m.clusters[tenant+"/"+id];if !ok{return KubernetesCluster{},ErrKubernetesClusterNotFound};return cluster,nil
}
func (m *memoryTaskRepository) DisableKubernetesCluster(_ context.Context,tenant,id string,at time.Time)error{
	key:=tenant+"/"+id;cluster,ok:=m.clusters[key];if !ok||!cluster.Enabled{return ErrKubernetesClusterNotFound};cluster.Enabled=false;cluster.DisabledAt=&at;m.clusters[key]=cluster;return nil
}

func TestValidateTaskRequest(t *testing.T) {
	tests := []struct { name string; req TaskRequest; wantErr bool }{
		{name:"diagnostic accepted",req:TaskRequest{Type:"diagnostic",Description:"Check cluster health"}},
		{name:"recommendation accepted",req:TaskRequest{Type:"recommendation",Description:"Suggest capacity changes"}},
		{name:"change accepted but not executed",req:TaskRequest{Type:"change",Description:"Scale deployment"}},
		{name:"missing description",req:TaskRequest{Type:"diagnostic"},wantErr:true},
		{name:"unsupported type",req:TaskRequest{Type:"shell",Description:"run arbitrary shell"},wantErr:true},
		{name:"secret parameter rejected",req:TaskRequest{Type:"diagnostic",Description:"inspect",Parameters:map[string]any{"api_token":"do-not-accept"}},wantErr:true},
		{name:"nested secret rejected",req:TaskRequest{Type:"diagnostic",Description:"inspect",Parameters:map[string]any{"nested":map[string]any{"client_secret":"do-not-accept"}}},wantErr:true},
		{name:"oversized parameters rejected",req:TaskRequest{Type:"diagnostic",Description:"inspect",Parameters:map[string]any{"payload":string(make([]byte,65*1024))}},wantErr:true},
	}
	for _,tt:=range tests { t.Run(tt.name,func(t *testing.T){ err:=ValidateTaskRequest(tt.req); if (err!=nil)!=tt.wantErr { t.Fatalf("ValidateTaskRequest() error=%v wantErr=%v",err,tt.wantErr) } }) }
}

func TestTaskWorkflowPersistsSafeBlockedResult(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env:=suite.NewTestWorkflowEnvironment()
	repo:=&memoryTaskRepository{}
	env.RegisterActivity(&TaskActivities{Repository:repo})
	input:=TaskInput{TenantID:"tenant-test",CreatedBySubject:"subject-test",ID:"task-e2e-1",Type:"diagnostic",Description:"Inspect cluster health",CreatedAt:time.Now().UTC()}
	env.ExecuteWorkflow(TaskWorkflow,input)
	if !env.IsWorkflowCompleted() { t.Fatal("workflow did not complete") }
	if err:=env.GetWorkflowError(); err!=nil { t.Fatalf("workflow error: %v",err) }
	var result TaskState
	if err:=env.GetWorkflowResult(&result); err!=nil { t.Fatalf("workflow result: %v",err) }
	if result.Status!=TaskStatusBlocked { t.Fatalf("status=%q, want %q",result.Status,TaskStatusBlocked) }
	if len(repo.states)!=2 || repo.states[0].Status!=TaskStatusRunning || repo.states[1].Status!=TaskStatusBlocked { t.Fatalf("unexpected persisted lifecycle: %#v",repo.states) }
	if len(repo.events)!=2 || repo.events[0]!="task.running" || repo.events[1]!="task.blocked" { t.Fatalf("unexpected event history: %#v",repo.events) }
}

func TestTaskAPIRejectsMalformedPaginationAndSetsSecurityHeaders(t *testing.T) {
	repo := &memoryTaskRepository{}
	middleware, err := auth.NewMiddleware(context.Background(), "development", "", "")
	if err != nil { t.Fatal(err) }
	handler := middleware(NewHTTPHandler(nil, "queue", nil, repo))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks?limit=abc", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest { t.Fatalf("status=%d, want 400", rec.Code) }
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" { t.Fatalf("X-Content-Type-Options=%q", got) }
	if got := rec.Header().Get("Cache-Control"); got != "no-store" { t.Fatalf("Cache-Control=%q", got) }
}

func TestTaskAPIRejectsTrailingJSON(t *testing.T) {
	repo := &memoryTaskRepository{}
	handler := NewHTTPHandler(nil, "queue", nil, repo)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(`{"type":"diagnostic","description":"inspect"} {"type":"change"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest { t.Fatalf("status=%d, want 400", rec.Code) }
}

func TestTemporalPayloadRetainsTenantScope(t *testing.T) {
	input := TaskInput{TenantID:"tenant-a",CreatedBySubject:"subject-a",ID:"task-1",Type:"diagnostic",Description:"inspect"}
	encoded, err := json.Marshal(input)
	if err != nil { t.Fatal(err) }
	var decoded TaskInput
	if err := json.Unmarshal(encoded,&decoded); err != nil { t.Fatal(err) }
	if decoded.TenantID != input.TenantID || decoded.CreatedBySubject != input.CreatedBySubject {
		t.Fatalf("Temporal task payload lost tenant ownership: %#v",decoded)
	}

	state := TaskState{TenantID:"tenant-a",ID:"task-1",Status:TaskStatusCancelled}
	encoded, err = json.Marshal(state)
	if err != nil { t.Fatal(err) }
	var decodedState TaskState
	if err := json.Unmarshal(encoded,&decodedState); err != nil { t.Fatal(err) }
	if decodedState.TenantID != state.TenantID {
		t.Fatalf("Temporal activity state lost tenant scope: %#v",decodedState)
	}
}

func TestTaskAPICreateRequiresAuthenticatedPrincipal(t *testing.T) {
	repo := &memoryTaskRepository{}
	handler := NewHTTPHandler(nil,"queue",nil,repo)
	req := httptest.NewRequest(http.MethodPost,"/api/v1/tasks",strings.NewReader(`{"type":"diagnostic","description":"inspect"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec,req)
	if rec.Code != http.StatusUnauthorized { t.Fatalf("status=%d, want 401",rec.Code) }
}

func TestTaskAPIEnforcesRolePermissions(t *testing.T) {
	repo:=&memoryTaskRepository{}
	handler:=NewHTTPHandler(nil,"queue",nil,repo)
	viewer:=auth.Principal{Subject:"viewer-1",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}}
	request:=func(method,path,body string) *httptest.ResponseRecorder {
		req:=httptest.NewRequest(method,path,strings.NewReader(body))
		req=req.WithContext(auth.WithPrincipal(req.Context(),viewer))
		rec:=httptest.NewRecorder()
		handler.ServeHTTP(rec,req)
		return rec
	}
	if got:=request(http.MethodGet,"/api/v1/tasks","");got.Code!=http.StatusOK { t.Fatalf("viewer list status=%d, want 200",got.Code) }
	if got:=request(http.MethodPost,"/api/v1/tasks",`{"type":"diagnostic","description":"inspect"}`);got.Code!=http.StatusForbidden { t.Fatalf("viewer create status=%d, want 403",got.Code) }
	if got:=request(http.MethodPost,"/api/v1/tasks/task-1/cancel","");got.Code!=http.StatusForbidden { t.Fatalf("viewer cancel status=%d, want 403",got.Code) }
	if len(repo.audit)!=6 { t.Fatalf("audit event count=%d, want 6 (attempt + outcome for each request)",len(repo.audit)) }
	if repo.audit[2].Outcome!="attempt" || repo.audit[3].Outcome!="denied" { t.Fatalf("denied request audit sequence incorrect: %#v",repo.audit[3:5]) }
}

func TestTaskAPIFailsClosedWhenAuditLedgerUnavailable(t *testing.T) {
	repo:=&memoryTaskRepository{auditErr:errors.New("audit database unavailable")}
	handler:=NewHTTPHandler(nil,"queue",nil,repo)
	principal:=auth.Principal{Subject:"operator-1",TenantID:"tenant-a",Roles:[]string{"ops_operator"}}
	req:=httptest.NewRequest(http.MethodGet,"/api/v1/tasks",nil)
	req=req.WithContext(auth.WithPrincipal(req.Context(),principal))
	rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req)
	if rec.Code!=http.StatusServiceUnavailable { t.Fatalf("status=%d, want 503 when audit append fails",rec.Code) }
}


func TestChangeApprovalRequiresIndependentApprover(t *testing.T) {
	repo:=&memoryTaskRepository{taskPlan:TaskPlan{TenantID:"tenant-a",TaskID:"task-change",Type:"change",Digest:strings.Repeat("a",64)}}
	handler:=NewHTTPHandler(nil,"queue",nil,repo)
	request:=func(method,path,body string,p auth.Principal)*httptest.ResponseRecorder{
		req:=httptest.NewRequest(method,path,strings.NewReader(body));req=req.WithContext(auth.WithPrincipal(req.Context(),p))
		rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req);return rec
	}
	operator:=auth.Principal{Subject:"requester",TenantID:"tenant-a",Roles:[]string{"ops_operator"}}
	approver:=auth.Principal{Subject:"reviewer",TenantID:"tenant-a",Roles:[]string{"ops_approver"}}
	created:=request(http.MethodPost,"/api/v1/tasks/task-change/approval",`{"rationale":"Need controlled rollout"}`,operator)
	if created.Code!=http.StatusCreated {t.Fatalf("request approval status=%d body=%s",created.Code,created.Body.String())}
	var payload struct{Approval Approval `json:"approval"`}
	if err:=json.Unmarshal(created.Body.Bytes(),&payload);err!=nil{t.Fatal(err)}
	if payload.Approval.RiskLevel!="high"||payload.Approval.RiskTier!="L2"||payload.Approval.PlanDigest!=strings.Repeat("a",64)||payload.Approval.Status!=ApprovalPending{t.Fatalf("unexpected approval: %#v",payload.Approval)}
	self:=request(http.MethodPost,"/api/v1/approvals/"+payload.Approval.ID+"/decision",`{"decision":"approve","reason":"looks fine"}`,auth.Principal{Subject:"requester",TenantID:"tenant-a",Roles:[]string{"ops_admin"}})
	if self.Code!=http.StatusForbidden {t.Fatalf("self approval status=%d, want 403",self.Code)}
	viewer:=request(http.MethodPost,"/api/v1/approvals/"+payload.Approval.ID+"/decision",`{"decision":"approve","reason":"looks fine"}`,auth.Principal{Subject:"viewer",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}})
	if viewer.Code!=http.StatusForbidden {t.Fatalf("viewer decision status=%d, want 403",viewer.Code)}
	repo.taskPlan.Digest=strings.Repeat("b",64)
	changed:=request(http.MethodPost,"/api/v1/approvals/"+payload.Approval.ID+"/decision",`{"decision":"approve","reason":"reviewed"}`,approver)
	if changed.Code!=http.StatusConflict{t.Fatalf("changed plan decision status=%d, want 409",changed.Code)}
	repo.taskPlan.Digest=strings.Repeat("a",64)
	decided:=request(http.MethodPost,"/api/v1/approvals/"+payload.Approval.ID+"/decision",`{"decision":"approve","reason":"Reviewed evidence and rollback plan"}`,approver)
	if decided.Code!=http.StatusOK {t.Fatalf("approver decision status=%d body=%s",decided.Code,decided.Body.String())}
	var final struct{Approval Approval `json:"approval"`;ExecutionStatus string `json:"execution_status"`}
	if err:=json.Unmarshal(decided.Body.Bytes(),&final);err!=nil{t.Fatal(err)}
	if final.Approval.Status!=ApprovalApproved||final.Approval.Approver!="reviewer"||final.ExecutionStatus!="not_executed"{t.Fatalf("unexpected decision result: %#v",final)}
	unauthorized:=request(http.MethodPost,"/api/v1/approvals/"+payload.Approval.ID+"/revoke",`{"reason":"policy change"}`,operator)
	if unauthorized.Code!=http.StatusForbidden{t.Fatalf("operator revoke status=%d, want 403",unauthorized.Code)}
	revoked:=request(http.MethodPost,"/api/v1/approvals/"+payload.Approval.ID+"/revoke",`{"reason":"emergency stop"}`,auth.Principal{Subject:"admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}})
	if revoked.Code!=http.StatusOK{t.Fatalf("admin revoke status=%d body=%s",revoked.Code,revoked.Body.String())}
	var revokeResult struct{Approval Approval `json:"approval"`}
	if err:=json.Unmarshal(revoked.Body.Bytes(),&revokeResult);err!=nil{t.Fatal(err)}
	if revokeResult.Approval.Status!=ApprovalRevoked||revokeResult.Approval.RevokedBy!="admin"{t.Fatalf("unexpected revocation: %#v",revokeResult.Approval)}
}

func TestChangeRiskCannotBeLoweredByTaskParameters(t *testing.T) {
	risk,err:=ChangeRisk(TaskState{Type:"change"})
	if err!=nil||risk!="high"{t.Fatalf("risk=%q err=%v; want high",risk,err)}
	if _,err:=ChangeRisk(TaskState{Type:"diagnostic"});err==nil{t.Fatal("diagnostic tasks must not enter change approval flow")}
}


func TestPolicyManagementAndPreviewAreAdvisoryOnly(t *testing.T) {
	repo:=&memoryTaskRepository{}
	handler:=NewHTTPHandler(nil,"queue",nil,repo)
	admin:=auth.Principal{Subject:"policy-admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}}
	operator:=auth.Principal{Subject:"operator",TenantID:"tenant-a",Roles:[]string{"ops_operator"}}
	request:=func(method,path,body string,p auth.Principal)*httptest.ResponseRecorder{
		req:=httptest.NewRequest(method,path,strings.NewReader(body));req=req.WithContext(auth.WithPrincipal(req.Context(),p))
		rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req);return rec
	}
	created:=request(http.MethodPost,"/api/v1/policies",`{"name":"prod deploy","action":"k8s:deploy","effect":"allow","priority":100,"subject_roles":["ops_admin"],"environment":"production"}`,admin)
	if created.Code!=http.StatusCreated{t.Fatalf("create policy status=%d body=%s",created.Code,created.Body.String())}
	var result struct{Policy policy.Rule `json:"policy"`}
	if err:=json.Unmarshal(created.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
	if result.Policy.TenantID!="tenant-a"||result.Policy.CreatedBy!="policy-admin"{t.Fatalf("policy tenant/creator not derived from principal: %#v",result.Policy)}
	preview:=request(http.MethodPost,"/api/v1/policies/evaluate",`{"action":"k8s:deploy","environment":"production"}`,operator)
	if preview.Code!=http.StatusForbidden{t.Fatalf("operator policy preview status=%d, want 403",preview.Code)}
	preview=request(http.MethodPost,"/api/v1/policies/evaluate",`{"action":"k8s:deploy","environment":"production"}`,admin)
	if preview.Code!=http.StatusOK{t.Fatalf("admin policy preview status=%d body=%s",preview.Code,preview.Body.String())}
	var decision struct{Decision policy.Decision `json:"decision"`;AdvisoryOnly bool `json:"advisory_only"`;Trusted bool `json:"trusted_resource_context"`;ExecutionAuthorized bool `json:"execution_authorized"`}
	if err:=json.Unmarshal(preview.Body.Bytes(),&decision);err!=nil{t.Fatal(err)}
	if !decision.Decision.Allowed||!decision.AdvisoryOnly||decision.Trusted||decision.ExecutionAuthorized{t.Fatalf("policy preview incorrectly treated as execution authorization: %#v",decision)}
	disabled:=request(http.MethodPost,"/api/v1/policies/"+result.Policy.ID+"/disable","",admin)
	if disabled.Code!=http.StatusOK{t.Fatalf("disable policy status=%d body=%s",disabled.Code,disabled.Body.String())}
}


func TestAuditVerificationAndExportAreAdminOnly(t *testing.T) {
	repo:=&memoryTaskRepository{}
	handler:=NewHTTPHandler(nil,"queue",nil,repo)
	admin:=auth.Principal{Subject:"admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}}
	viewer:=auth.Principal{Subject:"viewer",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}}
	if err:=repo.AppendAudit(context.Background(),AuditEvent{TenantID:"tenant-a",ActorSubject:"user",Action:"GET /healthz",Outcome:"success",HTTPStatus:200,ResourcePath:"/healthz",CreatedAt:time.Now().UTC()});err!=nil{t.Fatal(err)}
	request:=func(path string,p auth.Principal)*httptest.ResponseRecorder{
		req:=httptest.NewRequest(http.MethodGet,path,nil);req=req.WithContext(auth.WithPrincipal(req.Context(),p))
		rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req);return rec
	}
	denied:=request("/api/v1/audit/verify",viewer)
	if denied.Code!=http.StatusForbidden{t.Fatalf("viewer audit verify status=%d, want 403",denied.Code)}
	verified:=request("/api/v1/audit/verify",admin)
	if verified.Code!=http.StatusOK{t.Fatalf("admin audit verify status=%d body=%s",verified.Code,verified.Body.String())}
	var result struct{Verification AuditVerification `json:"verification"`}
	if err:=json.Unmarshal(verified.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
	if !result.Verification.Valid||!result.Verification.ChainLinked{t.Fatalf("audit verification failed: %#v",result.Verification)}
	exported:=request("/api/v1/audit/export?limit=10",admin)
	if exported.Code!=http.StatusOK{t.Fatalf("audit export status=%d body=%s",exported.Code,exported.Body.String())}
	var export struct{Events []AuditEvent `json:"events"`}
	if err:=json.Unmarshal(exported.Body.Bytes(),&export);err!=nil{t.Fatal(err)}
	if len(export.Events)==0||export.Events[0].CanonicalPayload==""{t.Fatalf("audit export omitted canonical payload: %#v",export)}
}


type memoryKubernetesReader struct{}
func (memoryKubernetesReader) Summary(_ context.Context,ref k8sconnector.ClusterRef)(k8sconnector.Summary,error){return k8sconnector.Summary{ClusterID:ref.ClusterID,ServerVersion:"v1.test"},nil}
func (memoryKubernetesReader) ListNodes(context.Context,k8sconnector.ClusterRef,int)([]k8sconnector.Node,bool,error){return []k8sconnector.Node{{Name:"node-a",Ready:true}},true,nil}
func (memoryKubernetesReader) ListPods(context.Context,k8sconnector.ClusterRef,string,int)([]k8sconnector.Pod,bool,error){return []k8sconnector.Pod{{Name:"pod-a",Namespace:"default",Phase:"Running"}},false,nil}
func (memoryKubernetesReader) ListEvents(context.Context,k8sconnector.ClusterRef,string,int)([]k8sconnector.Event,bool,error){return []k8sconnector.Event{{Name:"event-a",Type:"Warning",Reason:"FailedMount"}},false,nil}
func (memoryKubernetesReader) ListWorkloads(context.Context,k8sconnector.ClusterRef,string,int)([]k8sconnector.Workload,bool,error){return []k8sconnector.Workload{{Kind:"Deployment",Name:"api",Namespace:"default",DesiredReplicas:2,ReadyReplicas:1}},false,nil}
func (memoryKubernetesReader) ListPersistentVolumeClaims(context.Context,k8sconnector.ClusterRef,string,int)([]k8sconnector.PersistentVolumeClaim,bool,error){return []k8sconnector.PersistentVolumeClaim{{Name:"data",Namespace:"default",Phase:"Pending"}},false,nil}
func (memoryKubernetesReader) Diagnostics(_ context.Context,ref k8sconnector.ClusterRef,_ string,_ int)(k8sconnector.DiagnosticReport,error){return k8sconnector.DiagnosticReport{ClusterID:ref.ClusterID,Source:"live_kubernetes_api",Findings:[]k8sconnector.DiagnosticFinding{{Severity:"critical",Code:"POD_FAILED"}}},nil}

func TestKubernetesClusterRegistryIsTenantScopedAndDisconnectedIsExplicit(t *testing.T) {
	repo:=&memoryTaskRepository{}
	handler:=NewHTTPHandler(nil,"queue",nil,repo)
	admin:=auth.Principal{Subject:"admin",TenantID:"tenant-a",Roles:[]string{"ops_admin"}}
	viewer:=auth.Principal{Subject:"viewer",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}}
	operator:=auth.Principal{Subject:"operator",TenantID:"tenant-a",Roles:[]string{"ops_operator"}}
	request:=func(method,path,body string,p auth.Principal)*httptest.ResponseRecorder{
		req:=httptest.NewRequest(method,path,strings.NewReader(body));req=req.WithContext(auth.WithPrincipal(req.Context(),p))
		rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req);return rec
	}
	created:=request(http.MethodPost,"/api/v1/kubernetes/clusters",`{"cluster_id":"prod-a","display_name":"Production A","credential_ref":"prod-a"}`,admin)
	if created.Code!=http.StatusCreated{t.Fatalf("create cluster status=%d body=%s",created.Code,created.Body.String())}
	unauthorized:=request(http.MethodPost,"/api/v1/kubernetes/clusters",`{"cluster_id":"prod-b","display_name":"Production B","credential_ref":"prod-b"}`,operator)
	if unauthorized.Code!=http.StatusForbidden{t.Fatalf("operator cluster manage status=%d, want 403",unauthorized.Code)}
	listed:=request(http.MethodGet,"/api/v1/kubernetes/clusters", "",viewer)
	if listed.Code!=http.StatusOK{t.Fatalf("viewer list status=%d body=%s",listed.Code,listed.Body.String())}
	var list struct{Clusters []KubernetesCluster `json:"clusters"`}
	if err:=json.Unmarshal(listed.Body.Bytes(),&list);err!=nil{t.Fatal(err)}
	if len(list.Clusters)!=1||list.Clusters[0].CredentialRef!="prod-a"{t.Fatalf("unexpected tenant cluster list: %#v",list)}
	disconnected:=request(http.MethodGet,"/api/v1/kubernetes/clusters/prod-a/summary","",viewer)
	if disconnected.Code!=http.StatusServiceUnavailable||!strings.Contains(disconnected.Body.String(),"kubernetes_disconnected"){t.Fatalf("disconnected connector did not fail explicitly: %d %s",disconnected.Code,disconnected.Body.String())}
	disabled:=request(http.MethodPost,"/api/v1/kubernetes/clusters/prod-a/disable","",admin)
	if disabled.Code!=http.StatusOK{t.Fatalf("disable cluster status=%d body=%s",disabled.Code,disabled.Body.String())}
	hidden:=request(http.MethodGet,"/api/v1/kubernetes/clusters", "",auth.Principal{Subject:"other",TenantID:"tenant-b",Roles:[]string{"ops_admin"}})
	var other struct{Total int `json:"total"`}
	if err:=json.Unmarshal(hidden.Body.Bytes(),&other);err!=nil{t.Fatal(err)}
	if other.Total!=0{t.Fatalf("cross-tenant cluster leaked: %s",hidden.Body.String())}
}


func TestKubernetesResourceListLimitsAndTruncation(t *testing.T) {
	repo:=&memoryTaskRepository{clusters:map[string]KubernetesCluster{"tenant-a/cluster-a":{TenantID:"tenant-a",ClusterID:"cluster-a",DisplayName:"Cluster A",CredentialRef:"cluster-a",Enabled:true}}}
	handler:=NewHTTPHandler(nil,"queue",nil,repo,memoryKubernetesReader{})
	viewer:=auth.Principal{Subject:"viewer",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}}
	request:=func(path string)*httptest.ResponseRecorder{
		req:=httptest.NewRequest(http.MethodGet,path,nil);req=req.WithContext(auth.WithPrincipal(req.Context(),viewer))
		rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req);return rec
	}
	nodes:=request("/api/v1/kubernetes/clusters/cluster-a/nodes")
	if nodes.Code!=http.StatusOK||!strings.Contains(nodes.Body.String(),`"truncated":true`){t.Fatalf("default node list or truncation failed: %d %s",nodes.Code,nodes.Body.String())}
	pods:=request("/api/v1/kubernetes/clusters/cluster-a/pods")
	if pods.Code!=http.StatusOK||!strings.Contains(pods.Body.String(),`"truncated":false`){t.Fatalf("default pod list failed: %d %s",pods.Code,pods.Body.String())}
	invalid:=request("/api/v1/kubernetes/clusters/cluster-a/pods?limit=101")
	if invalid.Code!=http.StatusBadRequest{t.Fatalf("oversized list limit status=%d, want 400",invalid.Code)}
}


func TestKubernetesDiagnosticsAndResourceReadRoutes(t *testing.T) {
	repo:=&memoryTaskRepository{clusters:map[string]KubernetesCluster{"tenant-a/cluster-a":{TenantID:"tenant-a",ClusterID:"cluster-a",DisplayName:"Cluster A",CredentialRef:"cluster-a",Enabled:true}}}
	handler:=NewHTTPHandler(nil,"queue",nil,repo,memoryKubernetesReader{})
	viewer:=auth.Principal{Subject:"viewer",TenantID:"tenant-a",Roles:[]string{"ops_viewer"}}
	for _,path:=range []string{"/api/v1/kubernetes/clusters/cluster-a/events","/api/v1/kubernetes/clusters/cluster-a/workloads","/api/v1/kubernetes/clusters/cluster-a/storage","/api/v1/kubernetes/clusters/cluster-a/diagnostics"}{
		req:=httptest.NewRequest(http.MethodGet,path,nil);req=req.WithContext(auth.WithPrincipal(req.Context(),viewer))
		rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req)
		if rec.Code!=http.StatusOK{t.Fatalf("%s status=%d body=%s",path,rec.Code,rec.Body.String())}
	}
}
