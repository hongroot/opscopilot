package persistence

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
)

func TestPostgresTaskLifecycle(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo, err := OpenPostgres(ctx, dsn)
	if err != nil { t.Fatalf("OpenPostgres: %v", err) }
	defer repo.Close()

	id := fmt.Sprintf("test-%d", time.Now().UnixNano())
	input := app.TaskInput{TenantID:"tenant-a",CreatedBySubject:"subject-a",ID:id, Type:"diagnostic", Description:"integration test task", CreatedAt:time.Now().UTC()}
	if err := repo.CreateTask(ctx,input); err != nil { t.Fatalf("CreateTask: %v",err) }
	state := app.TaskState{ID:id,Type:input.Type,Status:app.TaskStatusBlocked,Description:input.Description,Message:"safe blocked",CreatedAt:input.CreatedAt,UpdatedAt:time.Now().UTC()}
	if err := repo.UpdateTask(ctx,"tenant-a",state,"test.blocked"); err != nil { t.Fatalf("UpdateTask: %v",err) }
	got, err := repo.GetTask(ctx,"tenant-a",id)
	if err != nil { t.Fatalf("GetTask: %v",err) }
	if got.Status != app.TaskStatusBlocked || got.Message != "safe blocked" { t.Fatalf("unexpected persisted state: %#v",got) }
	items,total,err := repo.ListTasks(ctx,"tenant-a",10,0)
	if err != nil { t.Fatalf("ListTasks: %v",err) }
	if total < 1 { t.Fatalf("expected at least one task, got %d",total) }
	found := false
	for _, item := range items { if item.ID == id { found = true } }
	if !found { t.Fatalf("new task %q not present in task list",id) }

	// A different tenant must neither enumerate nor mutate this task.
	other, otherTotal, err := repo.ListTasks(ctx,"tenant-b",10,0)
	if err != nil { t.Fatalf("tenant-b ListTasks: %v",err) }
	for _, item := range other { if item.ID == id { t.Fatalf("tenant-b observed tenant-a task %q",id) } }
	if otherTotal != 0 { t.Fatalf("tenant-b total=%d, want 0",otherTotal) }
	if _, err := repo.GetTask(ctx,"tenant-b",id); err != app.ErrTaskNotFound { t.Fatalf("cross-tenant GetTask error=%v, want ErrTaskNotFound",err) }
	if err := repo.UpdateTask(ctx,"tenant-b",state,"tenant-b.forbidden"); err != app.ErrTaskNotFound { t.Fatalf("cross-tenant UpdateTask error=%v, want ErrTaskNotFound",err) }

}

func TestConcurrentStartupMigrations(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }

	const starters = 4
	errs := make(chan error, starters)
	for i := 0; i < starters; i++ {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			repo, err := OpenPostgres(ctx, dsn)
			if err != nil { errs <- err; return }
			errs <- repo.Close()
		}()
	}
	for i := 0; i < starters; i++ {
		if err := <-errs; err != nil { t.Fatalf("concurrent OpenPostgres failed: %v", err) }
	}
}

func TestAuditLedgerHashChainAndAppendOnly(t *testing.T) {
	dsn:=os.Getenv("DATABASE_URL")
	if dsn=="" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }
	ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
	repo,err:=OpenPostgres(ctx,dsn);if err!=nil{t.Fatal(err)};defer repo.Close()
	tenant:=fmt.Sprintf("audit-tenant-%d",time.Now().UnixNano())
	first:=app.AuditEvent{TenantID:tenant,ActorSubject:"subject-a",Action:"GET /api/v1/tasks",Outcome:"attempt",ResourcePath:"/api/v1/tasks",CreatedAt:time.Now().UTC()}
	if err:=repo.AppendAudit(ctx,first);err!=nil{t.Fatalf("append first audit event: %v",err)}
	second:=first;second.Outcome="success";second.HTTPStatus=200;second.CreatedAt=time.Now().UTC()
	if err:=repo.AppendAudit(ctx,second);err!=nil{t.Fatalf("append second audit event: %v",err)}
	var previous,hash string
	if err:=repo.db.QueryRowContext(ctx,`SELECT previous_hash,event_hash FROM audit_events WHERE tenant_id=$1 ORDER BY id DESC LIMIT 1`,tenant).Scan(&previous,&hash);err!=nil{t.Fatal(err)}
	if previous=="" || hash=="" || previous==hash { t.Fatalf("invalid hash chain previous=%q current=%q",previous,hash) }
	if _,err:=repo.db.ExecContext(ctx,`UPDATE audit_events SET outcome='tampered' WHERE tenant_id=$1`,tenant);err==nil{t.Fatal("audit ledger accepted UPDATE; expected append-only trigger to reject it")}
}
