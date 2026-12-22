package kubernetes

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

type volcanoGroup struct {
	Metadata struct{ Name, Namespace string }
	Spec struct {
		MinMember int32
		Queue string
	}
	Status struct {
		Phase string
		Running int32
		Conditions []struct {
			Type, Status string
			LastTransitionTime time.Time
		}
	}
}

const gangWaitThreshold = 5 * time.Minute

func (p volcanoGroup) stalled(now time.Time) (DiagnosticFinding, bool) {
	s := p.Status
	if (s.Phase != "Pending" && s.Phase != "Inqueue") || p.Spec.MinMember < 1 ||
		s.Running < 0 || s.Running >= p.Spec.MinMember {
		return DiagnosticFinding{}, false
	}
	var blocked, cleared time.Time
	for _, c := range s.Conditions {
		switch {
		case c.Type == "Unschedulable" && c.Status == "True":
			if c.LastTransitionTime.After(blocked) {
				blocked = c.LastTransitionTime
			}
		case c.Type == "Unschedulable" || (c.Type == "Scheduled" && c.Status == "True"):
			if c.LastTransitionTime.IsZero() {
				return DiagnosticFinding{}, false
			}
			if c.LastTransitionTime.After(cleared) {
				cleared = c.LastTransitionTime
			}
		}
	}
	if !blocked.After(cleared) || now.Sub(blocked) < gangWaitThreshold {
		return DiagnosticFinding{}, false
	}
	return DiagnosticFinding{
		Severity: "warning", Code: "VOLCANO_GANG_BLOCKED",
		ResourceKind: "PodGroup", Namespace: p.Metadata.Namespace, ResourceName: p.Metadata.Name,
		Summary: "Volcano Gang 调度持续受阻，请检查队列配额、节点资源和调度约束。",
		Evidence: fmt.Sprintf("queue=%s phase=%s running=%d minMember=%d Unschedulable=True since=%s",
			p.Spec.Queue, s.Phase, s.Running, p.Spec.MinMember, blocked.UTC().Format(time.RFC3339)),
	}, true
}

func (c *Connector) volcanoDiagnostics(ctx context.Context, ref ClusterRef, ns string, limit int, now time.Time) ([]DiagnosticFinding, bool) {
	unavailable := []DiagnosticFinding{{
		Severity: "warning", Code: "VOLCANO_CHECK_INCOMPLETE", ResourceKind: "Cluster",
		ResourceName: ref.ClusterID, Namespace: ns,
		Summary: "无法读取 Volcano PodGroup，请检查 API 和 podgroups 的 list 权限。",
	}}
	path, err := resourceCollectionPath("/apis/scheduling.volcano.sh/v1beta1", ns, "podgroups")
	if err != nil {
		return unavailable, false
	}
	bundle, err := c.loadBundle(ref)
	if err != nil {
		return unavailable, false
	}
	var list struct {
		Metadata listMeta
		Items []volcanoGroup
	}
	err = c.getJSON(ctx, bundle, fmt.Sprintf("%s?limit=%d", path, boundedLimit(limit, 100)), &list)
	if err == kubeStatusError(http.StatusNotFound) {
		// Optional CRD is not served on this cluster.
		return nil, false
	}
	if err != nil || list.Items == nil {
		return unavailable, false
	}
	var findings []DiagnosticFinding
	for _, group := range list.Items {
		if f, ok := group.stalled(now); ok {
			findings = append(findings, f)
		}
	}
	return findings, list.Metadata.Continue != ""
}
