package app

import "testing"

func TestValidateTaskRequest(t *testing.T) {
	tests := []struct {
		name string
		req  TaskRequest
		wantErr bool
	}{
		{name: "diagnostic accepted", req: TaskRequest{Type: "diagnostic", Description: "Check cluster health"}},
		{name: "recommendation accepted", req: TaskRequest{Type: "recommendation", Description: "Suggest capacity changes"}},
		{name: "change accepted but not executed", req: TaskRequest{Type: "change", Description: "Scale deployment"}},
		{name: "missing description", req: TaskRequest{Type: "diagnostic"}, wantErr: true},
		{name: "unsupported type", req: TaskRequest{Type: "shell", Description: "run arbitrary shell"}, wantErr: true},
		{name: "secret parameter rejected", req: TaskRequest{Type: "diagnostic", Description: "inspect", Parameters: map[string]any{"api_token": "do-not-accept"}}, wantErr: true},
		
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateTaskRequest(tt.req)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateTaskRequest() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
