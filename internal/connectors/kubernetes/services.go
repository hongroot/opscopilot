package kubernetes

import (
	"context"
	"fmt"
	"net/url"
)

type serviceKey struct {
	Namespace string
	Name      string
}

type serviceList struct {
	Metadata listMeta
	Items    []struct {
		Metadata serviceKey
		Spec     struct {
			Type     string
			Selector map[string]string
		}
	}
}

type sliceList struct {
	Metadata listMeta
	Items    []struct {
		Metadata struct {
			Namespace string
			Labels    map[string]string
		}
		Endpoints []struct {
			Conditions struct {
				Ready       *bool
				Terminating bool
			}
		}
	}
}

type backendCounts struct {
	slices, total, ready int
}

// A partial slice list cannot prove that any service lacks ready backends.
func (c *Connector) serviceDiagnostics(ctx context.Context, ref ClusterRef, namespace string, limit int) ([]DiagnosticFinding, bool) {
	unavailable := func(reason string) ([]DiagnosticFinding, bool) {
		return []DiagnosticFinding{{
			Severity: "warning", Code: "SERVICE_CHECK_INCOMPLETE",
			ResourceKind: "Cluster", ResourceName: ref.ClusterID, Namespace: namespace,
			Summary: "Service backend health unknown", Evidence: reason,
		}}, true
	}
	bundle, err := c.loadBundle(ref)
	if err != nil {
		return unavailable("Credentials unavailable")
	}
	services, err := resourceCollectionPath("/api/v1", namespace, "services")
	if err != nil {
		return unavailable("Invalid namespace")
	}
	slices, err := resourceCollectionPath("/apis/discovery.k8s.io/v1", namespace, "endpointslices")
	if err != nil {
		return unavailable("Invalid namespace")
	}
	query := fmt.Sprintf("?limit=%d", boundedLimit(limit, 100))
	var list serviceList
	if err := c.getJSON(ctx, bundle, services+query, &list); err != nil || list.Items == nil {
		return unavailable("Cannot list Services. Check API access and list permissions.")
	}
	partial := list.Metadata.Continue != ""
	counts := make(map[serviceKey]*backendCounts)
	var keys []serviceKey
	for _, svc := range list.Items {
		if svc.Spec.Type == "ExternalName" || len(svc.Spec.Selector) == 0 {
			continue
		}
		keys = append(keys, svc.Metadata)
		counts[svc.Metadata] = &backendCounts{}
	}
	if len(keys) == 0 {
		return nil, partial
	}
	path := slices + query
	for page := 0; ; page++ {
		if page == 5 {
			return unavailable("EndpointSlice scan exceeded five pages. Narrow the namespace.")
		}
		var batch sliceList
		if err := c.getJSON(ctx, bundle, path, &batch); err != nil || batch.Items == nil {
			return unavailable("Cannot list EndpointSlices. Check discovery.k8s.io/v1 and list permissions.")
		}
		for _, slice := range batch.Items {
			key := serviceKey{slice.Metadata.Namespace, slice.Metadata.Labels["kubernetes.io/service-name"]}
			b := counts[key]
			if b == nil {
				continue
			}
			b.slices++
			for _, ep := range slice.Endpoints {
				b.total++
				c := ep.Conditions
				if !c.Terminating && (c.Ready == nil || *c.Ready) {
					b.ready++
				}
			}
		}
		if batch.Metadata.Continue == "" {
			break
		}
		path = slices + query + "&continue=" + url.QueryEscape(batch.Metadata.Continue)
	}
	var findings []DiagnosticFinding
	for _, key := range keys {
		b := counts[key]
		if b.ready > 0 {
			continue
		}
		f := DiagnosticFinding{
			Severity: "warning", Code: "SERVICE_NO_READY_ENDPOINTS",
			ResourceKind: "Service", Namespace: key.Namespace, ResourceName: key.Name,
			Summary: "No ready non-terminating endpoints. Check Pod readiness and rollout status.",
			Evidence: fmt.Sprintf("slices=%d endpoints=%d ready_non_terminating=0", b.slices, b.total),
		}
		if b.total == 0 {
			f.Code = "SERVICE_NO_ENDPOINTS"
			f.Summary = "No endpoints observed. Check Service selectors and workload replicas."
		}
		findings = append(findings, f)
	}
	return findings, partial
}
