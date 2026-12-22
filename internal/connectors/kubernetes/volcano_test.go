package kubernetes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVolcanoGangThreshold(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		phase string
		running int32
		age time.Duration
		cleared, want bool
	}{
		{"Pending", 1, 5*time.Minute, false, true},
		{"Inqueue", 0, time.Hour, false, true},
		{"Pending", 1, 299*time.Second, false, false},
		{"Pending", 1, -time.Minute, false, false},
		{"Running", 1, time.Hour, false, false},
		{"Pending", 2, time.Hour, false, false},
		{"Pending", 1, time.Hour, true, false},
	} {
		var p volcanoGroup
		p.Spec.MinMember = 2
		p.Status.Phase, p.Status.Running = tc.phase, tc.running
		p.Status.Conditions = append(p.Status.Conditions, struct {
			Type, Status string
			LastTransitionTime time.Time
		}{"Unschedulable", "True", now.Add(-tc.age)})
		if tc.cleared {
			c := p.Status.Conditions[0]
			c.Status, c.LastTransitionTime = "False", now
			p.Status.Conditions = append(p.Status.Conditions, c)
		}
		if _, ok := p.stalled(now); ok != tc.want {
			t.Errorf("unexpected result for %+v", tc)
		}
	}
}

func TestVolcanoReadOnlyDiscovery(t *testing.T) {
	for _, status := range []int{200, 403, 404} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.RequestURI() != "/apis/scheduling.volcano.sh/v1beta1/namespaces/ml/podgroups?limit=100" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
				w.WriteHeader(status)
				fmt.Fprint(w, `{"metadata":{"continue":"more"},"items":[{"metadata":{"namespace":"ml","name":"llm"},"spec":{"minMember":8,"queue":"train"},"status":{"phase":"Pending","running":3,"conditions":[{"type":"Unschedulable","status":"True","lastTransitionTime":"2025-01-01T00:00:00Z","message":"token=hidden"}]}}]}`)
			}))
			defer srv.Close()
			root := t.TempDir()
			writeDiagnosticBundle(t, root, "tenant-a", "prod", srv.URL, srv.Certificate().Raw)
			ref := ClusterRef{TenantID: "tenant-a", ClusterID: "cluster-a", CredentialRef: "prod"}
			got, partial := NewConnector(root).volcanoDiagnostics(context.Background(), ref, "ml", 200, time.Date(2025,1,2,0,0,0,0,time.UTC))
			switch status {
			case 200:
				if !partial || len(got) != 1 || got[0].Code != "VOLCANO_GANG_BLOCKED" || got[0].ResourceName != "llm" ||
					!strings.Contains(got[0].Evidence, "running=3 minMember=8") || strings.Contains(got[0].Evidence, "hidden") {
					t.Fatalf("incorrect finding %+v", got)
				}
			case 403:
				if len(got) != 1 || got[0].Code != "VOLCANO_CHECK_INCOMPLETE" {
					t.Fatalf("permission failure: %+v", got)
				}
			case 404:
				if len(got) != 0 || partial {
					t.Fatalf("optional CRD: %+v", got)
				}
			}
		})
	}
}
