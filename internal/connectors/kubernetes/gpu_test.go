package kubernetes

import "testing"

func TestGPUSchedulingEvidence(t *testing.T) {
	for _, tc := range []struct {
		message, resource string
	}{
		{"0/8 nodes are available: 2 Insufficient nvidia.com/gpu, 6 Insufficient cpu.", "nvidia.com/gpu"},
		{"1 insufficient amd.com/gpu.", "amd.com/gpu"},
		{"Insufficient nvidia.com/mig-1g.10gb", "nvidia.com/mig-1g.10gb"},
		{"Insufficient nvidia.com/gpu.shared", ""},
		{"Insufficient memory, gpu node unavailable", ""},
		{"password=hidden Insufficient nvidia.com/gpu", ""},
	} {
		pod := Pod{Name: "trainer", Namespace: "ml", SchedulingReason: "Unschedulable", SchedulingMessage: tc.message}
		f, ok := gpuSchedulingFinding(pod)
		if ok != (tc.resource != "") || ok && (f.Evidence != "Insufficient "+tc.resource || f.Namespace != "ml" || f.ResourceName != "trainer") {
			t.Errorf("%q: unexpected finding %+v", tc.message, f)
		}
		pod.SchedulingReason = ""
		if _, ok := gpuSchedulingFinding(pod); ok {
			t.Error("matched without a scheduling failure")
		}
	}
}
