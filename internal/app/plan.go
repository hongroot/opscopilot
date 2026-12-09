package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

var ErrTaskPlanIntegrity = errors.New("task plan digest is missing or invalid")

type TaskPlan struct {
	TenantID string `json:"tenant_id"`
	TaskID string `json:"task_id"`
	Type string `json:"type"`
	Description string `json:"description"`
	Parameters map[string]any `json:"parameters,omitempty"`
	Digest string `json:"plan_digest"`
}

type TaskPlanRepository interface {
	GetTaskPlan(context.Context, string, string) (TaskPlan, error)
}

// CanonicalTaskPlanDigest hashes only the immutable task intent. encoding/json
// sorts map keys, making the digest deterministic for the same decoded payload.
func CanonicalTaskPlanDigest(in TaskInput) (string,error) {
	canonical:=struct {
		TenantID string `json:"tenant_id"`
		TaskID string `json:"task_id"`
		Type string `json:"type"`
		Description string `json:"description"`
		Parameters map[string]any `json:"parameters"`
	}{in.TenantID,in.ID,in.Type,in.Description,in.Parameters}
	encoded,err:=json.Marshal(canonical)
	if err!=nil{return "",err}
	sum:=sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]),nil
}
