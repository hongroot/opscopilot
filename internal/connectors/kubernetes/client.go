package kubernetes

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var ErrCredentialUnavailable = errors.New("Kubernetes credential bundle is unavailable")
var ErrInvalidNamespace = errors.New("invalid Kubernetes namespace")
var credentialRefPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")
var namespacePattern = regexp.MustCompile("^[a-z0-9]([-a-z0-9]*[a-z0-9])?$")

type ClusterRef struct {
	TenantID string
	ClusterID string
	CredentialRef string
}

type Summary struct {
	ClusterID string `json:"cluster_id"`
	ServerVersion string `json:"server_version"`
	NodeCount int `json:"node_count"`
	ReadyNodeCount int `json:"ready_node_count"`
	NamespaceCount int `json:"namespace_count"`
	PodCount int `json:"pod_count"`
	PodPhases map[string]int `json:"pod_phases"`
	Truncated bool `json:"truncated"`
}

type Node struct {
	Name string `json:"name"`
	Ready bool `json:"ready"`
	KubeletVersion string `json:"kubelet_version"`
}

type ContainerIssue struct {
	ContainerName string `json:"container_name"`
	Reason string `json:"reason"`
	Message string `json:"message,omitempty"`
	ExitCode int32 `json:"exit_code,omitempty"`
	RestartCount int64 `json:"restart_count"`
}

type Pod struct {
	Name string `json:"name"`
	Namespace string `json:"namespace"`
	Phase string `json:"phase"`
	NodeName string `json:"node_name"`
	ContainerRestarts int64 `json:"container_restarts"`
	ContainerIssues []ContainerIssue `json:"container_issues,omitempty"`
	SchedulingReason string `json:"scheduling_reason,omitempty"`
	SchedulingMessage string `json:"scheduling_message,omitempty"`
}

type CredentialBundle struct {
	APIServer string `json:"api_server"`
	BearerToken string `json:"bearer_token"`
	CAPEM string `json:"ca_pem"`
}

type Connector struct {
	credentialsDir string
	timeout time.Duration
}

func NewConnector(credentialsDir string) *Connector {
	if credentialsDir == "" {
		credentialsDir = "/var/run/secrets/opscopilot/kubernetes"
	}
	return &Connector{credentialsDir: credentialsDir, timeout: 5 * time.Second}
}

func (c *Connector) credentialPath(tenantID, ref string) (string, error) {
	if strings.TrimSpace(tenantID) == "" || !credentialRefPattern.MatchString(ref) {
		return "", errors.New("invalid tenant or Kubernetes credential reference")
	}
	sum := sha256.Sum256([]byte(tenantID))
	tenantDir := hex.EncodeToString(sum[:])
	root, err := filepath.Abs(c.credentialsDir)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(root, tenantDir, ref+".json")
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", ErrCredentialUnavailable
	}
	if !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
		return "", errors.New("Kubernetes credential reference escapes configured secret directory")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0440 == 0 || info.Mode().Perm()&0137 != 0 {
		return "", errors.New("Kubernetes credential bundle must be readable by its owner or dedicated fsGroup, with no group write or world access")
	}
	if info.Size() > 128*1024 {
		return "", errors.New("Kubernetes credential bundle exceeds 128 KiB")
	}
	return resolved, nil
}

func (c *Connector) loadBundle(ref ClusterRef) (CredentialBundle, error) {
	path, err := c.credentialPath(ref.TenantID, ref.CredentialRef)
	if err != nil {
		return CredentialBundle{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return CredentialBundle{}, ErrCredentialUnavailable
	}
	var bundle CredentialBundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		return bundle, errors.New("Kubernetes credential bundle is invalid JSON")
	}
	if err := validateBundle(bundle); err != nil {
		return bundle, err
	}
	return bundle, nil
}

func validateBundle(bundle CredentialBundle) error {
	if len(bundle.BearerToken) == 0 || len(bundle.BearerToken) > 8192 || len(bundle.CAPEM) > 64*1024 {
		return errors.New("Kubernetes credential bundle is incomplete or exceeds limits")
	}
	u, err := url.Parse(bundle.APIServer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("Kubernetes API server must be an HTTPS origin without credentials or path")
	}
	return nil
}

func (c *Connector) httpClient(bundle CredentialBundle) (*http.Client, error) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(bundle.CAPEM)) {
		return nil, errors.New("Kubernetes CA bundle is invalid")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}}
	return &http.Client{
		Transport: transport,
		Timeout: c.timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}, nil
}

type kubeStatusError int

func (s kubeStatusError) Error() string {
	return fmt.Sprintf("Kubernetes API returned HTTP %d", int(s))
}

func (c *Connector) getJSON(ctx context.Context, bundle CredentialBundle, path string, out any) error {
	client, err := c.httpClient(bundle)
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(bundle.APIServer, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+bundle.BearerToken)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Kubernetes read request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return kubeStatusError(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024+1))
	if err != nil {
		return err
	}
	if len(raw) > 2*1024*1024 {
		return errors.New("Kubernetes API response exceeded 2 MiB")
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("Kubernetes API returned invalid JSON")
	}
	return nil
}

type versionResponse struct {
	GitVersion string `json:"gitVersion"`
}

type listMeta struct {
	Continue string `json:"continue"`
}

type nodeList struct {
	Metadata listMeta `json:"metadata"`
	Items []struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Status struct {
			Conditions []struct {
				Type string `json:"type"`
				Status string `json:"status"`
			} `json:"conditions"`
			NodeInfo struct {
				KubeletVersion string `json:"kubeletVersion"`
			} `json:"nodeInfo"`
		} `json:"status"`
	} `json:"items"`
}

type namespaceList struct {
	Metadata listMeta `json:"metadata"`
	Items []struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	} `json:"items"`
}

type podList struct {
	Metadata listMeta `json:"metadata"`
	Items []struct {
		Metadata struct {
			Name string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Spec struct {
			NodeName string `json:"nodeName"`
		} `json:"spec"`
		Status struct {
			Phase string `json:"phase"`
			Conditions []struct { Type string `json:"type"`; Status string `json:"status"`; Reason string `json:"reason"`; Message string `json:"message"` } `json:"conditions"`
			ContainerStatuses []struct {
				Name string `json:"name"`
				RestartCount int64 `json:"restartCount"`
				State struct {
					Waiting struct { Reason string `json:"reason"`; Message string `json:"message"` } `json:"waiting"`
					Terminated struct { Reason string `json:"reason"`; ExitCode int32 `json:"exitCode"` } `json:"terminated"`
				} `json:"state"`
				LastTerminationState struct {
					Terminated struct { Reason string `json:"reason"`; ExitCode int32 `json:"exitCode"` } `json:"terminated"`
				} `json:"lastState"`
			} `json:"containerStatuses"`
		} `json:"status"`
	} `json:"items"`
}

func (c *Connector) Summary(ctx context.Context, ref ClusterRef) (Summary, error) {
	bundle, err := c.loadBundle(ref)
	if err != nil {
		return Summary{}, err
	}
	var version versionResponse
	if err := c.getJSON(ctx, bundle, "/version", &version); err != nil {
		return Summary{}, err
	}
	var nodes nodeList
	if err := c.getJSON(ctx, bundle, "/api/v1/nodes?limit=500", &nodes); err != nil {
		return Summary{}, err
	}
	var namespaces namespaceList
	if err := c.getJSON(ctx, bundle, "/api/v1/namespaces?limit=500", &namespaces); err != nil {
		return Summary{}, err
	}
	var pods podList
	if err := c.getJSON(ctx, bundle, "/api/v1/pods?limit=1000", &pods); err != nil {
		return Summary{}, err
	}
	result := Summary{
		ClusterID: ref.ClusterID, ServerVersion: version.GitVersion,
		NodeCount: len(nodes.Items), NamespaceCount: len(namespaces.Items),
		PodCount: len(pods.Items), PodPhases: map[string]int{},
		Truncated: nodes.Metadata.Continue != "" || namespaces.Metadata.Continue != "" || pods.Metadata.Continue != "",
	}
	for _, node := range nodes.Items {
		for _, condition := range node.Status.Conditions {
			if condition.Type == "Ready" && condition.Status == "True" {
				result.ReadyNodeCount++
				break
			}
		}
	}
	for _, pod := range pods.Items {
		phase := pod.Status.Phase
		if phase == "" {
			phase = "Unknown"
		}
		result.PodPhases[phase]++
	}
	return result, nil
}

func (c *Connector) ListNodes(ctx context.Context, ref ClusterRef, limit int) ([]Node, bool, error) {
	bundle, err := c.loadBundle(ref)
	if err != nil {
		return nil, false, err
	}
	limit = boundedLimit(limit, 100)
	var data nodeList
	if err := c.getJSON(ctx, bundle, fmt.Sprintf("/api/v1/nodes?limit=%d", limit), &data); err != nil {
		return nil, false, err
	}
	items := make([]Node, 0, len(data.Items))
	for _, item := range data.Items {
		n := Node{Name: item.Metadata.Name, KubeletVersion: item.Status.NodeInfo.KubeletVersion}
		for _, condition := range item.Status.Conditions {
			if condition.Type == "Ready" && condition.Status == "True" {
				n.Ready = true
				break
			}
		}
		items = append(items, n)
	}
	return items, data.Metadata.Continue != "", nil
}

func (c *Connector) ListPods(ctx context.Context, ref ClusterRef, namespace string, limit int) ([]Pod, bool, error) {
	bundle, err := c.loadBundle(ref)
	if err != nil {
		return nil, false, err
	}
	limit = boundedLimit(limit, 100)
	path := "/api/v1/pods"
	if namespace != "" {
		if len(namespace) > 63 || !namespacePattern.MatchString(namespace) {
			return nil, false, ErrInvalidNamespace
		}
		path = "/api/v1/namespaces/" + url.PathEscape(namespace) + "/pods"
	}
	path += fmt.Sprintf("?limit=%d", limit)
	var data podList
	if err := c.getJSON(ctx, bundle, path, &data); err != nil {
		return nil, false, err
	}
	items := make([]Pod, 0, len(data.Items))
	for _, item := range data.Items {
		p := Pod{Name: item.Metadata.Name, Namespace: item.Metadata.Namespace, Phase: item.Status.Phase, NodeName: item.Spec.NodeName}
		for _,condition:=range item.Status.Conditions{if condition.Type=="PodScheduled"&&condition.Status=="False"{p.SchedulingReason=condition.Reason;p.SchedulingMessage=sanitizeEventMessage(condition.Message)}}
		for _, status := range item.Status.ContainerStatuses {
			p.ContainerRestarts += status.RestartCount
			issue:=ContainerIssue{ContainerName:status.Name,RestartCount:status.RestartCount}
			if status.State.Waiting.Reason!=""{issue.Reason=status.State.Waiting.Reason;issue.Message=sanitizeEventMessage(status.State.Waiting.Message)}
			if issue.Reason==""&&status.State.Terminated.Reason!=""{issue.Reason=status.State.Terminated.Reason;issue.ExitCode=status.State.Terminated.ExitCode}
			if issue.Reason != "" && issue.Reason != "Completed" {
				p.ContainerIssues = append(p.ContainerIssues, issue)
			}
			// A waiting container can also have evidence from its previous run.
			last := status.LastTerminationState.Terminated
			if last.Reason != "" && last.Reason != "Completed" && last.Reason != issue.Reason &&
				(issue.Reason == "" || last.Reason == "OOMKilled") {
				p.ContainerIssues = append(p.ContainerIssues, ContainerIssue{
					ContainerName: status.Name, RestartCount: status.RestartCount,
					Reason: last.Reason, ExitCode: last.ExitCode, Message: "previous termination",
				})
			}
		}
		items = append(items, p)
	}
	return items, data.Metadata.Continue != "", nil
}

func boundedLimit(value, max int) int {
	if value < 1 {
		return 50
	}
	if value > max {
		return max
	}
	return value
}
