package persistence

import (
	"context"
	"database/sql"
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
	// API and worker start concurrently and share this database. Serialize schema
	// changes across processes; CREATE TABLE IF NOT EXISTS alone is not race-safe
	// in PostgreSQL because concurrent catalog type creation can still collide.
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil { return fmt.Errorf("begin schema migration: %w", err) }
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(731904221)`); err != nil {
		return fmt.Errorf("lock schema migrations: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("create schema migration ledger: %w", err)
	}
	var applied bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, 1).Scan(&applied); err != nil {
		return fmt.Errorf("check task migration version: %w", err)
	}
	if !applied {
		body, err := migrationFS.ReadFile("migrations/001_tasks.sql")
		if err != nil { return err }
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("apply task migration: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, 1); err != nil {
			return fmt.Errorf("record task migration: %w", err)
		}
	}
	if err := tx.Commit(); err != nil { return fmt.Errorf("commit schema migration: %w", err) }
	return nil
}

func (p *Postgres) CreateTask(ctx context.Context, in app.TaskInput) error {
	params, err := json.Marshal(in.Parameters); if err != nil { return err }
	tx, err := p.db.BeginTx(ctx, nil); if err != nil { return err }; defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO tasks(id, task_type, description, parameters, status, created_at, updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$6)`, in.ID, in.Type, in.Description, params, app.TaskStatusQueued, in.CreatedAt)
	if err != nil { return err }
	_, err = tx.ExecContext(ctx, `INSERT INTO task_events(task_id,event_type,payload,created_at) VALUES($1,$2,$3,$4)`, in.ID, "task.created", json.RawMessage(`{}`), in.CreatedAt)
	if err != nil { return err }
	return tx.Commit()
}

func (p *Postgres) UpdateTask(ctx context.Context, state app.TaskState, eventType string) error {
	payload, err := json.Marshal(state); if err != nil { return err }
	tx, err := p.db.BeginTx(ctx, nil); if err != nil { return err }; defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE tasks SET status=$2,message=$3,updated_at=$4 WHERE id=$1`, state.ID, state.Status, state.Message, state.UpdatedAt)
	if err != nil { return err }
	n, err := res.RowsAffected(); if err != nil { return err }; if n == 0 { return app.ErrTaskNotFound }
	_, err = tx.ExecContext(ctx, `INSERT INTO task_events(task_id,event_type,payload,created_at) VALUES($1,$2,$3,$4)`, state.ID, eventType, payload, state.UpdatedAt)
	if err != nil { return err }
	return tx.Commit()
}

func (p *Postgres) GetTask(ctx context.Context, id string) (app.TaskState, error) {
	var s app.TaskState
	err := p.db.QueryRowContext(ctx, `SELECT id,task_type,status,description,COALESCE(message,''),created_at,updated_at FROM tasks WHERE id=$1`, id).
		Scan(&s.ID,&s.Type,&s.Status,&s.Description,&s.Message,&s.CreatedAt,&s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) { return s, app.ErrTaskNotFound }; return s, err
}

func (p *Postgres) ListTasks(ctx context.Context, limit, offset int) ([]app.TaskState, int, error) {
	var total int
	if err := p.db.QueryRowContext(ctx, `SELECT count(*) FROM tasks`).Scan(&total); err != nil { return nil,0,err }
	rows, err := p.db.QueryContext(ctx, `SELECT id,task_type,status,description,COALESCE(message,''),created_at,updated_at FROM tasks ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil { return nil,0,err }; defer rows.Close()
	items := make([]app.TaskState,0)
	for rows.Next() {
		var s app.TaskState
		if err := rows.Scan(&s.ID,&s.Type,&s.Status,&s.Description,&s.Message,&s.CreatedAt,&s.UpdatedAt); err != nil { return nil,0,err }
		items = append(items,s)
	}
	return items,total,rows.Err()
}
