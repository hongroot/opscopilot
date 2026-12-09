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
	input := app.TaskInput{ID:id, Type:"diagnostic", Description:"integration test task", CreatedAt:time.Now().UTC()}
	if err := repo.CreateTask(ctx,input); err != nil { t.Fatalf("CreateTask: %v",err) }
	state := app.TaskState{ID:id,Type:input.Type,Status:app.TaskStatusBlocked,Description:input.Description,Message:"safe blocked",CreatedAt:input.CreatedAt,UpdatedAt:time.Now().UTC()}
	if err := repo.UpdateTask(ctx,state,"test.blocked"); err != nil { t.Fatalf("UpdateTask: %v",err) }
	got, err := repo.GetTask(ctx,id)
	if err != nil { t.Fatalf("GetTask: %v",err) }
	if got.Status != app.TaskStatusBlocked || got.Message != "safe blocked" { t.Fatalf("unexpected persisted state: %#v",got) }
	items,total,err := repo.ListTasks(ctx,10,0)
	if err != nil { t.Fatalf("ListTasks: %v",err) }
	if total < 1 { t.Fatalf("expected at least one task, got %d",total) }
	found := false
	for _, item := range items { if item.ID == id { found = true } }
	if !found { t.Fatalf("new task %q not present in task list",id) }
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
