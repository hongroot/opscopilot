package kubernetes

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type Event struct {
	Name string `json:"name"`
	Namespace string `json:"namespace"`
	Type string `json:"type"`
	Reason string `json:"reason"`
	Message string `json:"message"`
	InvolvedKind string `json:"involved_kind"`
	InvolvedName string `json:"involved_name"`
	Count int32 `json:"count"`
	FirstSeen time.Time `json:"first_seen,omitempty"`
	LastSeen time.Time `json:"last_seen,omitempty"`
}

type Workload struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Namespace string `json:"namespace"`
	DesiredReplicas int32 `json:"desired_replicas"`
	ReadyReplicas int32 `json:"ready_replicas"`
	AvailableReplicas int32 `json:"available_replicas"`
	UpdatedReplicas int32 `json:"updated_replicas"`
}

type PersistentVolumeClaim struct {
	Name string `json:"name"`
	Namespace string `json:"namespace"`
	Phase string `json:"phase"`
	StorageClass string `json:"storage_class,omitempty"`
	Capacity string `json:"capacity,omitempty"`
	VolumeName string `json:"volume_name,omitempty"`
	AccessModes []string `json:"access_modes,omitempty"`
}

type DiagnosticFinding struct {
	Severity string `json:"severity"`
	Code string `json:"code"`
	ResourceKind string `json:"resource_kind"`
	Namespace string `json:"namespace,omitempty"`
	ResourceName string `json:"resource_name"`
	Summary string `json:"summary"`
	Evidence string `json:"evidence,omitempty"`
}

type DiagnosticReport struct {
	ClusterID string `json:"cluster_id"`
	GeneratedAt time.Time `json:"generated_at"`
	Findings []DiagnosticFinding `json:"findings"`
	Truncated bool `json:"truncated"`
	Source string `json:"source"`
}

type eventList struct {
	Metadata listMeta `json:"metadata"`
	Items []struct {
		Metadata struct{Name string `json:"name"`;Namespace string `json:"namespace"`} `json:"metadata"`
		InvolvedObject struct{Kind string `json:"kind"`;Name string `json:"name"`} `json:"involvedObject"`
		Reason string `json:"reason"`
		Message string `json:"message"`
		Type string `json:"type"`
		Count int32 `json:"count"`
		FirstTimestamp time.Time `json:"firstTimestamp"`
		LastTimestamp time.Time `json:"lastTimestamp"`
		EventTime time.Time `json:"eventTime"`
		Source struct{Component string `json:"component"`} `json:"source"`
	} `json:"items"`
}

type workloadList struct {
	Metadata listMeta `json:"metadata"`
	Items []struct {
		Metadata struct{Name string `json:"name"`;Namespace string `json:"namespace"`} `json:"metadata"`
		Spec struct{Replicas *int32 `json:"replicas"`} `json:"spec"`
		Status struct{
			ReadyReplicas int32 `json:"readyReplicas"`
			AvailableReplicas int32 `json:"availableReplicas"`
			UpdatedReplicas int32 `json:"updatedReplicas"`
			DesiredNumberScheduled int32 `json:"desiredNumberScheduled"`
			NumberReady int32 `json:"numberReady"`
			NumberAvailable int32 `json:"numberAvailable"`
			UpdatedNumberScheduled int32 `json:"updatedNumberScheduled"`
		} `json:"status"`
	} `json:"items"`
}

type pvcList struct {
	Metadata listMeta `json:"metadata"`
	Items []struct{
		Metadata struct{Name string `json:"name"`;Namespace string `json:"namespace"`;Annotations map[string]string `json:"annotations"`} `json:"metadata"`
		Spec struct{StorageClassName string `json:"storageClassName"`;VolumeName string `json:"volumeName"`;AccessModes []string `json:"accessModes"`} `json:"spec"`
		Status struct{Phase string `json:"phase"`;Capacity map[string]string `json:"capacity"`} `json:"status"`
	} `json:"items"`
}

func resourceCollectionPath(base,namespace,resource string) (string,error) {
	if namespace=="" { return base+"/"+resource,nil }
	if len(namespace)>63||!namespacePattern.MatchString(namespace) { return "",ErrInvalidNamespace }
	return base+"/namespaces/"+url.PathEscape(namespace)+"/"+resource,nil
}

func (c *Connector) ListEvents(ctx context.Context,ref ClusterRef,namespace string,limit int)([]Event,bool,error){
	bundle,err:=c.loadBundle(ref);if err!=nil{return nil,false,err}
	path,err:=resourceCollectionPath("/api/v1",namespace,"events");if err!=nil{return nil,false,err}
	var data eventList
	if err:=c.getJSON(ctx,bundle,fmt.Sprintf("%s?limit=%d",path,boundedLimit(limit,100)),&data);err!=nil{return nil,false,err}
	items:=make([]Event,0,len(data.Items))
	for _,item:=range data.Items{
		last:=item.LastTimestamp;if last.IsZero(){last=item.EventTime}
		items=append(items,Event{Name:item.Metadata.Name,Namespace:item.Metadata.Namespace,Type:item.Type,Reason:item.Reason,Message:sanitizeEventMessage(item.Message),InvolvedKind:item.InvolvedObject.Kind,InvolvedName:item.InvolvedObject.Name,Count:item.Count,FirstSeen:item.FirstTimestamp,LastSeen:last})
	}
	return items,data.Metadata.Continue!="",nil
}

func (c *Connector) ListWorkloads(ctx context.Context,ref ClusterRef,namespace string,limit int)([]Workload,bool,error){
	bundle,err:=c.loadBundle(ref);if err!=nil{return nil,false,err}
	limit=boundedLimit(limit,100)
	items:=make([]Workload,0)
	truncated:=false
	for _,resource:=range []struct{kind,name string}{{"Deployment","deployments"},{"StatefulSet","statefulsets"},{"DaemonSet","daemonsets"}}{
		path,err:=resourceCollectionPath("/apis/apps/v1",namespace,resource.name);if err!=nil{return nil,false,err}
		var data workloadList
		if err:=c.getJSON(ctx,bundle,fmt.Sprintf("%s?limit=%d",path,limit),&data);err!=nil{return nil,false,err}
		truncated=truncated||data.Metadata.Continue!=""
		for _,item:=range data.Items{
			desired:=int32(1);ready:=item.Status.ReadyReplicas;available:=item.Status.AvailableReplicas;updated:=item.Status.UpdatedReplicas
			if resource.kind=="DaemonSet"{desired=item.Status.DesiredNumberScheduled;ready=item.Status.NumberReady;available=item.Status.NumberAvailable;updated=item.Status.UpdatedNumberScheduled}else if item.Spec.Replicas!=nil{desired=*item.Spec.Replicas}
			items=append(items,Workload{Kind:resource.kind,Name:item.Metadata.Name,Namespace:item.Metadata.Namespace,DesiredReplicas:desired,ReadyReplicas:ready,AvailableReplicas:available,UpdatedReplicas:updated})
		}
	}
	sort.Slice(items,func(i,j int)bool{if items[i].Namespace!=items[j].Namespace{return items[i].Namespace<items[j].Namespace};if items[i].Kind!=items[j].Kind{return items[i].Kind<items[j].Kind};return items[i].Name<items[j].Name})
	return items,truncated,nil
}

func (c *Connector) ListPersistentVolumeClaims(ctx context.Context,ref ClusterRef,namespace string,limit int)([]PersistentVolumeClaim,bool,error){
	bundle,err:=c.loadBundle(ref);if err!=nil{return nil,false,err}
	path,err:=resourceCollectionPath("/api/v1",namespace,"persistentvolumeclaims");if err!=nil{return nil,false,err}
	var data pvcList
	if err:=c.getJSON(ctx,bundle,fmt.Sprintf("%s?limit=%d",path,boundedLimit(limit,100)),&data);err!=nil{return nil,false,err}
	items:=make([]PersistentVolumeClaim,0,len(data.Items))
	for _,item:=range data.Items{items=append(items,PersistentVolumeClaim{Name:item.Metadata.Name,Namespace:item.Metadata.Namespace,Phase:item.Status.Phase,StorageClass:item.Spec.StorageClassName,Capacity:item.Status.Capacity["storage"],VolumeName:item.Spec.VolumeName,AccessModes:item.Spec.AccessModes})}
	return items,data.Metadata.Continue!="",nil
}

func (c *Connector) Diagnostics(ctx context.Context,ref ClusterRef,namespace string,limit int)(DiagnosticReport,error){
	report:=DiagnosticReport{ClusterID:ref.ClusterID,GeneratedAt:time.Now().UTC(),Findings:[]DiagnosticFinding{},Source:"live_kubernetes_api"}
	var nodes []Node
	var pods []Pod
	var events []Event
	var workloads []Workload
	var pvcs []PersistentVolumeClaim
	var nodeTruncated,podTruncated,eventTruncated,workloadTruncated,pvcTruncated bool
	var wg sync.WaitGroup
	errs:=make(chan error,5)
	var serviceFindings []DiagnosticFinding
	var servicePartial bool
	var volcanoFindings []DiagnosticFinding
	var volcanoPartial bool
	wg.Add(7)
	go func() {
		defer wg.Done()
		volcanoFindings, volcanoPartial = c.volcanoDiagnostics(ctx, ref, namespace, limit, report.GeneratedAt)
	}()
	go func() {
		defer wg.Done()
		serviceFindings, servicePartial = c.serviceDiagnostics(ctx, ref, namespace, limit)
	}()
	go func(){defer wg.Done();var err error;nodes,nodeTruncated,err=c.ListNodes(ctx,ref,limit);if err!=nil{errs<-err}}()
	go func(){defer wg.Done();var err error;pods,podTruncated,err=c.ListPods(ctx,ref,namespace,limit);if err!=nil{errs<-err}}()
	go func(){defer wg.Done();var err error;events,eventTruncated,err=c.ListEvents(ctx,ref,namespace,limit);if err!=nil{errs<-err}}()
	go func(){defer wg.Done();var err error;workloads,workloadTruncated,err=c.ListWorkloads(ctx,ref,namespace,limit);if err!=nil{errs<-err}}()
	go func(){defer wg.Done();var err error;pvcs,pvcTruncated,err=c.ListPersistentVolumeClaims(ctx,ref,namespace,limit);if err!=nil{errs<-err}}()
	wg.Wait();close(errs);for err:=range errs{if err!=nil{return report,err}}
	report.Findings = append(report.Findings, serviceFindings...)
	report.Findings = append(report.Findings, volcanoFindings...)
	report.Truncated=volcanoPartial||servicePartial||nodeTruncated||podTruncated||eventTruncated||workloadTruncated||pvcTruncated
	for _,node:=range nodes{if !node.Ready{report.Findings=append(report.Findings,DiagnosticFinding{Severity:"critical",Code:"NODE_NOT_READY",ResourceKind:"Node",ResourceName:node.Name,Summary:"Kubernetes node is not Ready"})}}
	for _,pod:=range pods{
		if finding, ok := gpuSchedulingFinding(pod); ok {
			report.Findings = append(report.Findings, finding)
		}
		if pod.SchedulingReason=="Unschedulable"{report.Findings=append(report.Findings,DiagnosticFinding{Severity:"critical",Code:"POD_UNSCHEDULABLE",ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:"Pod cannot be scheduled onto a node",Evidence:sanitizeEventMessage(pod.SchedulingReason+" "+pod.SchedulingMessage)})}else if pod.SchedulingReason!=""{report.Findings=append(report.Findings,DiagnosticFinding{Severity:"warning",Code:"POD_SCHEDULING_BLOCKED",ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:"Pod scheduling is blocked",Evidence:pod.SchedulingReason+" "+pod.SchedulingMessage})}
		phase:=strings.ToLower(pod.Phase);if phase==""{phase="unknown"}
		switch phase{
		case "failed":report.Findings=append(report.Findings,DiagnosticFinding{Severity:"critical",Code:"POD_FAILED",ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:"Pod phase is Failed"})
		case "pending":report.Findings=append(report.Findings,DiagnosticFinding{Severity:"warning",Code:"POD_PENDING",ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:"Pod remains Pending"})
		case "unknown":report.Findings=append(report.Findings,DiagnosticFinding{Severity:"warning",Code:"POD_PHASE_UNKNOWN",ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:"Pod phase is Unknown"})
		}
		for _,issue:=range pod.ContainerIssues{
			severity:="warning";code:="CONTAINER_STATE";summary:="Container reports a non-ready state"
			switch issue.Reason{
			case "CrashLoopBackOff":severity="critical";code="CONTAINER_CRASH_LOOP";summary="Container is in CrashLoopBackOff"
			case "ImagePullBackOff","ErrImagePull":severity="critical";code="CONTAINER_IMAGE_PULL";summary="Container image cannot be pulled"
			case "OOMKilled":severity="critical";code="CONTAINER_OOM_KILLED";summary="Container was terminated after an out-of-memory event"
			case "CreateContainerConfigError":severity="critical";code="CONTAINER_CONFIG_ERROR";summary="Container configuration could not be created"
			case "ContainerCannotRun":severity="critical";code="CONTAINER_CANNOT_RUN";summary="Container cannot start"
			}
			evidence:=fmt.Sprintf("container=%s reason=%s restart_count=%d exit_code=%d",issue.ContainerName,issue.Reason,issue.RestartCount,issue.ExitCode)
			if issue.Message!=""{evidence+=" message="+sanitizeEventMessage(issue.Message)}
			report.Findings=append(report.Findings,DiagnosticFinding{Severity:severity,Code:code,ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:summary,Evidence:evidence})
		}
		if pod.ContainerRestarts>=10{report.Findings=append(report.Findings,DiagnosticFinding{Severity:"critical",Code:"CONTAINER_RESTARTS_HIGH",ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:"Pod container restart count is high",Evidence:fmt.Sprintf("restart_count=%d",pod.ContainerRestarts)})}else if pod.ContainerRestarts>=3{report.Findings=append(report.Findings,DiagnosticFinding{Severity:"warning",Code:"CONTAINER_RESTARTS",ResourceKind:"Pod",Namespace:pod.Namespace,ResourceName:pod.Name,Summary:"Pod containers have restarted repeatedly",Evidence:fmt.Sprintf("restart_count=%d",pod.ContainerRestarts)})}
	}
	for _, event := range events {
		if strings.EqualFold(event.Type, "Warning") {
			report.Findings = append(report.Findings, warningFinding(event))
		}
	}
	for _,workload:=range workloads{if workload.DesiredReplicas>workload.ReadyReplicas{severity:="warning";if workload.DesiredReplicas>0&&workload.ReadyReplicas==0{severity="critical"};report.Findings=append(report.Findings,DiagnosticFinding{Severity:severity,Code:"WORKLOAD_REPLICAS_UNREADY",ResourceKind:workload.Kind,Namespace:workload.Namespace,ResourceName:workload.Name,Summary:"Workload has fewer Ready replicas than desired",Evidence:fmt.Sprintf("ready=%d desired=%d",workload.ReadyReplicas,workload.DesiredReplicas)})}}
	for _,pvc:=range pvcs{if !strings.EqualFold(pvc.Phase,"Bound"){severity:="warning";if strings.EqualFold(pvc.Phase,"Lost"){severity="critical"};report.Findings=append(report.Findings,DiagnosticFinding{Severity:severity,Code:"PVC_NOT_BOUND",ResourceKind:"PersistentVolumeClaim",Namespace:pvc.Namespace,ResourceName:pvc.Name,Summary:"PersistentVolumeClaim is not Bound",Evidence:"phase="+pvc.Phase})}}
	sort.SliceStable(report.Findings,func(i,j int)bool{rank:=func(s string)int{switch s{case "critical":return 0;case "warning":return 1;default:return 2}};if rank(report.Findings[i].Severity)!=rank(report.Findings[j].Severity){return rank(report.Findings[i].Severity)<rank(report.Findings[j].Severity)};if report.Findings[i].Namespace!=report.Findings[j].Namespace{return report.Findings[i].Namespace<report.Findings[j].Namespace};if report.Findings[i].ResourceKind!=report.Findings[j].ResourceKind{return report.Findings[i].ResourceKind<report.Findings[j].ResourceKind};return report.Findings[i].ResourceName<report.Findings[j].ResourceName})
	return report,nil
}

func sanitizeEventMessage(message string)string{
	message=strings.TrimSpace(message)
	if len(message)>500{message=message[:500]}
	lower:=strings.ToLower(message)
	for _,key:=range []string{"bearer ","token=","token:","password=","password:","secret=","secret:","authorization:","authorization="}{if idx:=strings.Index(lower,key);idx>=0{message=message[:idx]+"[redacted]";lower=strings.ToLower(message)}}
	return message
}

func warningFinding(event Event) DiagnosticFinding {
	f := DiagnosticFinding{
		Severity: "warning", Code: "K8S_WARNING_EVENT",
		ResourceKind: event.InvolvedKind, Namespace: event.Namespace, ResourceName: event.InvolvedName,
		Summary: "Kubernetes Warning event: " + event.Reason,
		Evidence: sanitizeEventMessage(event.Message),
	}
	switch event.Reason {
	case "FailedScheduling", "FailedCreate":
		f.Severity = "critical"
	case "FailedMount", "FailedMapVolume":
		f.Code, f.Severity = "VOLUME_MOUNT_FAILED", "critical"
		f.Summary = "Volume setup failed. Check the volume source, referenced objects and node mount events."
	case "FailedAttachVolume":
		f.Code, f.Severity = "VOLUME_ATTACH_FAILED", "critical"
		f.Summary = "Volume attachment failed. Check VolumeAttachment, node topology and CSI controller events."
		if strings.Contains(strings.ToLower(f.Evidence), "multi-attach error") {
			f.Code = "VOLUME_MULTI_ATTACH"
			f.Summary = "Conflicting attachment reported. Verify access modes and the previous writer before recovery."
		}
	case "ProvisioningFailed":
		f.Code = "PVC_PROVISIONING_FAILED"
		f.Summary = "Provisioning failed. Check StorageClass, quota and provisioner events."
	case "VolumeResizeFailed", "FileSystemResizeFailed":
		f.Code = "VOLUME_RESIZE_FAILED"
		f.Summary = "Volume expansion failed. Check driver expansion support and filesystem events."
	default:
		return f
	}
	f.Evidence = fmt.Sprintf("reason=%s count=%d %s", event.Reason, event.Count, f.Evidence)
	return f
}
