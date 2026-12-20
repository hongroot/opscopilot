package kubernetes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestServiceDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		partial    bool
	}{
		{"readyLater", "", false},
		{"empty", "SERVICE_NO_ENDPOINTS", false},
		{"unready", "SERVICE_NO_READY_ENDPOINTS", false},
		{"forbidden", "SERVICE_CHECK_INCOMPLETE", true},
		{"pageCap", "SERVICE_CHECK_INCOMPLETE", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pages atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Query().Get("limit") != "100" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
				switch r.URL.Path {
				case "/api/v1/services":
					fmt.Fprint(w, `{"items":[
						{"metadata":{"name":"api","namespace":"prod"},"spec":{"selector":{"app":"api"}}},
						{"metadata":{"name":"manual","namespace":"prod"},"spec":{}},
						{"metadata":{"name":"external","namespace":"prod"},"spec":{"type":"ExternalName","selector":{"app":"api"}}}
					]}`)
				case "/apis/discovery.k8s.io/v1/endpointslices":
					page := pages.Add(1)
					if page > 1 && r.URL.Query().Get("continue") != "a+/=" {
						t.Error("lost continuation token")
					}
					if tc.name == "forbidden" {
						http.Error(w, "denied", http.StatusForbidden)
						return
					}
					if tc.name == "pageCap" || (tc.name == "readyLater" && page == 1) {
						fmt.Fprint(w, `{"metadata":{"continue":"a+/="},"items":[]}`)
						return
					}
					endpoints := `[{"conditions":{"ready":false}},{"conditions":{"ready":true,"terminating":true}}]`
					if tc.name == "empty" {
						endpoints = "[]"
					} else if tc.name == "readyLater" {
						endpoints = "[{}]"
					}
					fmt.Fprintf(w, `{"items":[
						{"metadata":{"namespace":"dev","labels":{"kubernetes.io/service-name":"api"}},"endpoints":[{}]},
						{"metadata":{"namespace":"prod","labels":{"kubernetes.io/service-name":"api"}},"endpoints":%s}
					]}`, endpoints)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			root := t.TempDir()
			writeDiagnosticBundle(t, root, "tenant-a", "prod", server.URL, server.Certificate().Raw)
			ref := ClusterRef{TenantID: "tenant-a", ClusterID: "cluster-a", CredentialRef: "prod"}
			got, partial := NewConnector(root).serviceDiagnostics(context.Background(), ref, "", 100)
			if partial != tc.partial || (tc.code == "" && len(got) != 0) ||
				(tc.code != "" && (len(got) != 1 || got[0].Code != tc.code)) {
				t.Fatalf("got %+v partial=%v", got, partial)
			}
		})
	}
}
