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
)

type memoryTaskRepository struct { states []TaskState; events []string; audit []AuditEvent; auditErr error }
func (m *memoryTaskRepository) CreateTask(context.Context, TaskInput) error { return nil }
func (m *memoryTaskRepository) UpdateTask(_ context.Context, _ string, state TaskState, event string) error { m.states=append(m.states,state); m.events=append(m.events,event); return nil }
func (m *memoryTaskRepository) GetTask(context.Context,string,string)(TaskState,error){ return TaskState{},ErrTaskNotFound }
func (m *memoryTaskRepository) ListTasks(context.Context,string,int,int)([]TaskState,int,error){ return nil,0,nil }
func (m *memoryTaskRepository) AppendAudit(_ context.Context,e AuditEvent) error { if m.auditErr!=nil{return m.auditErr}; m.audit=append(m.audit,e); return nil }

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
