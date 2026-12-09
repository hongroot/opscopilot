package persistence

import (
	"context"
	"database/sql"
	"crypto/sha256"
	"encoding/hex"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type Postgres struct { db *sql.DB }

func OpenPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil { return nil, fmt.Errorf("open postgres: %w", err) }
	db.SetMaxOpenConns(20); db.SetMaxIdleConns(5); db.SetConnMaxLifetime(30*time.Minute)
	p := &Postgres{db:db}
	if err := db.PingContext(ctx); err != nil { db.Close(); return nil, fmt.Errorf("ping postgres: %w", err) }
	if err := p.migrate(ctx); err != nil { db.Close(); return nil, err }
	return p, nil
}

func (p *Postgres) Close() error { return p.db.Close() }

func (p *Postgres) migrate(ctx context.Context) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil { return fmt.Errorf("begin schema migration: %w", err) }
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(731904221)`); err != nil {
		return fmt.Errorf("lock schema migrations: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil { return fmt.Errorf("create schema migration ledger: %w", err) }
	for version, name := range []string{"001_tasks.sql", "002_tenant_isolation.sql", "003_audit_events.sql", "004_task_approvals.sql", "005_policy_rules.sql", "006_plan_bound_approvals.sql", "007_approval_revocations.sql", "008_audit_canonical_payload.sql"} {
		v := version + 1
		var applied bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, v).Scan(&applied); err != nil {
			return fmt.Errorf("check migration %d: %w", v, err)
		}
		if applied { continue }
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil { return fmt.Errorf("read migration %s: %w", name, err) }
		if _, err := tx.ExecContext(ctx, string(body)); err != nil { return fmt.Errorf("apply migration %s: %w", name, err) }
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, v); err != nil {
			return fmt.Errorf("record migration %d: %w", v, err)
		}
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit schema migration: %w", err) }
	return nil
}

func (p *Postgres) CreateTask(ctx context.Context, in app.TaskInput) error {
	if in.TenantID == "" || in.CreatedBySubject == "" { return errors.New("tenant and creator identity are required") }
	params, err := json.Marshal(in.Parameters); if err != nil { return err }
	planDigest, err := app.CanonicalTaskPlanDigest(in); if err != nil { return err }
	tx, err := p.db.BeginTx(ctx, nil); if err != nil { return err }; defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO tasks(id,tenant_id,created_by_subject,task_type,description,parameters,status,created_at,updated_at,plan_digest)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9)`, in.ID,in.TenantID,in.CreatedBySubject,in.Type,in.Description,params,app.TaskStatusQueued,in.CreatedAt,planDigest)
	if err != nil { return err }
	_, err = tx.ExecContext(ctx, `INSERT INTO task_events(tenant_id,task_id,event_type,payload,created_at) VALUES($1,$2,$3,$4,$5)`,
		in.TenantID,in.ID,"task.created",json.RawMessage(`{}`),in.CreatedAt)
	if err != nil { return err }
	return tx.Commit()
}

func (p *Postgres) UpdateTask(ctx context.Context, tenantID string, state app.TaskState, eventType string) error {
	if tenantID == "" { return errors.New("tenant identity is required") }
	payload, err := json.Marshal(state); if err != nil { return err }
	tx, err := p.db.BeginTx(ctx, nil); if err != nil { return err }; defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE tasks SET status=$3,message=$4,updated_at=$5 WHERE tenant_id=$1 AND id=$2`,
		tenantID,state.ID,state.Status,state.Message,state.UpdatedAt)
	if err != nil { return err }
	n, err := res.RowsAffected(); if err != nil { return err }; if n == 0 { return app.ErrTaskNotFound }
	_, err = tx.ExecContext(ctx, `INSERT INTO task_events(tenant_id,task_id,event_type,payload,created_at) VALUES($1,$2,$3,$4,$5)`,
		tenantID,state.ID,eventType,payload,state.UpdatedAt)
	if err != nil { return err }
	return tx.Commit()
}

func (p *Postgres) GetTask(ctx context.Context, tenantID, id string) (app.TaskState, error) {
	var s app.TaskState
	err := p.db.QueryRowContext(ctx, `SELECT id,task_type,status,description,COALESCE(message,''),created_at,updated_at
		FROM tasks WHERE tenant_id=$1 AND id=$2`, tenantID,id).
		Scan(&s.ID,&s.Type,&s.Status,&s.Description,&s.Message,&s.CreatedAt,&s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) { return s, app.ErrTaskNotFound }; return s, err
}

func (p *Postgres) ListTasks(ctx context.Context, tenantID string, limit, offset int) ([]app.TaskState, int, error) {
	if tenantID == "" { return nil,0,errors.New("tenant identity is required") }
	var total int
	if err := p.db.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE tenant_id=$1`,tenantID).Scan(&total); err != nil { return nil,0,err }
	rows, err := p.db.QueryContext(ctx, `SELECT id,task_type,status,description,COALESCE(message,''),created_at,updated_at
		FROM tasks WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,tenantID,limit,offset)
	if err != nil { return nil,0,err }; defer rows.Close()
	items := make([]app.TaskState,0)
	for rows.Next() {
		var s app.TaskState
		if err := rows.Scan(&s.ID,&s.Type,&s.Status,&s.Description,&s.Message,&s.CreatedAt,&s.UpdatedAt); err != nil { return nil,0,err }
		items = append(items,s)
	}
	return items,total,rows.Err()
}

func (p *Postgres) AppendAudit(ctx context.Context, event app.AuditEvent) error {
	if event.TenantID=="" || event.ActorSubject=="" || event.Action=="" || event.Outcome=="" {
		return errors.New("audit tenant, actor, action and outcome are required")
	}
	tx,err:=p.db.BeginTx(ctx,nil); if err!=nil{return err}; defer tx.Rollback()
	if _,err=tx.ExecContext(ctx,`SELECT pg_advisory_xact_lock(hashtextextended($1, 731904221))`,event.TenantID);err!=nil{return err}
	var previous string
	err=tx.QueryRowContext(ctx,`SELECT event_hash FROM audit_events WHERE tenant_id=$1 ORDER BY id DESC LIMIT 1`,event.TenantID).Scan(&previous)
	if err!=nil && !errors.Is(err,sql.ErrNoRows){return err}
	event.PreviousHash=previous
	if event.CreatedAt.IsZero(){event.CreatedAt=time.Now().UTC()}
	canonical,err:=json.Marshal(struct{
		TenantID string `json:"tenant_id"`
		ActorSubject string `json:"actor_subject"`
		Action string `json:"action"`
		Outcome string `json:"outcome"`
		HTTPStatus int `json:"http_status"`
		ResourcePath string `json:"resource_path"`
		PreviousHash string `json:"previous_hash"`
		CreatedAt time.Time `json:"created_at"`
	}{event.TenantID,event.ActorSubject,event.Action,event.Outcome,event.HTTPStatus,event.ResourcePath,event.PreviousHash,event.CreatedAt})
	if err!=nil{return err}
	sum:=sha256.Sum256(canonical); event.EventHash=hex.EncodeToString(sum[:])
	_,err=tx.ExecContext(ctx,`INSERT INTO audit_events(tenant_id,actor_subject,action,outcome,http_status,resource_path,previous_hash,event_hash,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,event.TenantID,event.ActorSubject,event.Action,event.Outcome,event.HTTPStatus,event.ResourcePath,event.PreviousHash,event.EventHash,event.CreatedAt)
	if err!=nil{return err}
	return tx.Commit()
}
