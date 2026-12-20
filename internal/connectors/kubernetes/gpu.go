package kubernetes

import (
	"regexp"
	"strings"
)

// Match scheduler resource tokens, not arbitrary mentions of GPU devices.
var gpuShortage = regexp.MustCompile(`(?i)\binsufficient\s+(nvidia\.com/gpu|amd\.com/gpu|nvidia\.com/mig-[0-9]+g\.[0-9]+gb)([[:space:],;:]|\.$|$)`)

func gpuSchedulingFinding(pod Pod) (DiagnosticFinding, bool) {
	if pod.SchedulingReason != "Unschedulable" {
		return DiagnosticFinding{}, false
	}
	match := gpuShortage.FindStringSubmatch(sanitizeEventMessage(pod.SchedulingMessage))
	if match == nil {
		return DiagnosticFinding{}, false
	}
	resource := strings.ToLower(match[1])
	return DiagnosticFinding{
		Severity: "critical", Code: "GPU_SCHEDULING_INSUFFICIENT",
		ResourceKind: "Pod", Namespace: pod.Namespace, ResourceName: pod.Name,
		Summary: "Scheduler reported insufficient " + resource + ". Check requests, eligible nodes and device plugin capacity.",
		Evidence: "Insufficient " + resource,
	}, true
}
