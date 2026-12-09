package persistence

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
	"github.com/hongroot/opscopilot/internal/policy"
)

func TestPostgresTaskLifecycle(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo, err := OpenPostgres(ctx, dsn)
	if err != nil { t.Fatalf("OpenPostgres: %v", err) }
	defer repo.Close()

	id := fmt.Sprintf("test-%d", time.Now().UnixNano())
	input := app.TaskInput{TenantID:"tenant-a",CreatedBySubject:"subject-a",ID:id, Type:"diagnostic", Description:"integration test task", CreatedAt:time.Now().UTC()}
	if err := repo.CreateTask(ctx,input); err != nil { t.Fatalf("CreateTask: %v",err) }
	plan,err:=repo.GetTaskPlan(ctx,"tenant-a",id)
	if err!=nil{t.Fatalf("GetTaskPlan: %v",err)}
	if len(plan.Digest)!=64||plan.TaskID!=id{t.Fatalf("invalid canonical task plan: %#v",plan)}
	state := app.TaskState{ID:id,Type:input.Type,Status:app.TaskStatusBlocked,Description:input.Description,Message:"safe blocked",CreatedAt:input.CreatedAt,UpdatedAt:time.Now().UTC()}
	if err := repo.UpdateTask(ctx,"tenant-a",state,"test.blocked"); err != nil { t.Fatalf("UpdateTask: %v",err) }
	got, err := repo.GetTask(ctx,"tenant-a",id)
	if err != nil { t.Fatalf("GetTask: %v",err) }
	if got.Status != app.TaskStatusBlocked || got.Message != "safe blocked" { t.Fatalf("unexpected persisted state: %#v",got) }
	items,total,err := repo.ListTasks(ctx,"tenant-a",10,0)
	if err != nil { t.Fatalf("ListTasks: %v",err) }
	if total < 1 { t.Fatalf("expected at least one task, got %d",total) }
	found := false
	for _, item := range items { if item.ID == id { found = true } }
	if !found { t.Fatalf("new task %q not present in task list",id) }

	// A different tenant must neither enumerate nor mutate this task.
	other, otherTotal, err := repo.ListTasks(ctx,"tenant-b",10,0)
	if err != nil { t.Fatalf("tenant-b ListTasks: %v",err) }
	for _, item := range other { if item.ID == id { t.Fatalf("tenant-b observed tenant-a task %q",id) } }
	if otherTotal != 0 { t.Fatalf("tenant-b total=%d, want 0",otherTotal) }
	if _, err := repo.GetTask(ctx,"tenant-b",id); err != app.ErrTaskNotFound { t.Fatalf("cross-tenant GetTask error=%v, want ErrTaskNotFound",err) }
	if err := repo.UpdateTask(ctx,"tenant-b",state,"tenant-b.forbidden"); err != app.ErrTaskNotFound { t.Fatalf("cross-tenant UpdateTask error=%v, want ErrTaskNotFound",err) }

}

func TestConcurrentStartupMigrations(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }

	const starters = 4
	errs := make(chan error, starters)
	for i := 0; i < starters; i++ {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			repo, err := OpenPostgres(ctx, dsn)
			if err != nil { errs <- err; return }
			errs <- repo.Close()
		}()
	}
	for i := 0; i < starters; i++ {
		if err := <-errs; err != nil { t.Fatalf("concurrent OpenPostgres failed: %v", err) }
	}
}

func TestAuditLedgerHashChainAndAppendOnly(t *testing.T) {
	dsn:=os.Getenv("DATABASE_URL")
	if dsn=="" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }
	ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
	repo,err:=OpenPostgres(ctx,dsn);if err!=nil{t.Fatal(err)};defer repo.Close()
	tenant:=fmt.Sprintf("audit-tenant-%d",time.Now().UnixNano())
	first:=app.AuditEvent{TenantID:tenant,ActorSubject:"subject-a",Action:"GET /api/v1/tasks",Outcome:"attempt",ResourcePath:"/api/v1/tasks",CreatedAt:time.Now().UTC()}
	if err:=repo.AppendAudit(ctx,first);err!=nil{t.Fatalf("append first audit event: %v",err)}
	second:=first;second.Outcome="success";second.HTTPStatus=200;second.CreatedAt=time.Now().UTC()
	if err:=repo.AppendAudit(ctx,second);err!=nil{t.Fatalf("append second audit event: %v",err)}
	verification,err:=repo.VerifyAuditChain(ctx,tenant)
	if err!=nil{t.Fatalf("verify audit chain: %v",err)}
	if !verification.Valid||!verification.ChainLinked||verification.EventCount!=2{t.Fatalf("audit verification failed: %#v",verification)}
	exported,err:=repo.ListAuditEvents(ctx,tenant,0,10)
	if err!=nil{t.Fatalf("list audit events: %v",err)}
	if len(exported)!=2||exported[0].CanonicalPayload==""{t.Fatalf("audit export omitted canonical payload: %#v",exported)}
	var previous,hash string
	if err:=repo.db.QueryRowContext(ctx,`SELECT previous_hash,event_hash FROM audit_events WHERE tenant_id=$1 ORDER BY id DESC LIMIT 1`,tenant).Scan(&previous,&hash);err!=nil{t.Fatal(err)}
	if previous=="" || hash=="" || previous==hash { t.Fatalf("invalid hash chain previous=%q current=%q",previous,hash) }
	if _,err:=repo.db.ExecContext(ctx,`UPDATE audit_events SET outcome='tampered' WHERE tenant_id=$1`,tenant);err==nil{t.Fatal("audit ledger accepted UPDATE; expected append-only trigger to reject it")}
}


func TestApprovalPersistenceEnforcesTenantAndTwoPersonDecision(t *testing.T) {
	dsn:=os.Getenv("DATABASE_URL")
	if dsn=="" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
	repo,err:=OpenPostgres(ctx,dsn);if err!=nil{t.Fatal(err)};defer repo.Close()
	now:=time.Now().UTC()
	tenant:="approval-tenant-"+fmt.Sprint(now.UnixNano())
	taskID:="approval-task-"+fmt.Sprint(now.UnixNano())
	in:=app.TaskInput{TenantID:tenant,CreatedBySubject:"requester",ID:taskID,Type:"change",Description:"controlled deployment change",CreatedAt:now}
	if err:=repo.CreateTask(ctx,in);err!=nil{t.Fatal(err)}
	if _,err:=repo.db.ExecContext(ctx,"UPDATE tasks SET description=$1 WHERE tenant_id=$2 AND id=$3","tampered",tenant,taskID);err==nil{t.Fatal("task plan mutation was accepted")}
	digest,err:=app.CanonicalTaskPlanDigest(in);if err!=nil{t.Fatal(err)}
	a:=app.Approval{ID:"approval-"+fmt.Sprint(now.UnixNano()),TenantID:tenant,TaskID:taskID,Requester:"requester",RiskLevel:"high",RiskTier:"L2",PlanDigest:digest,Rationale:"review change plan",Status:app.ApprovalPending,RequestedAt:now,ExpiresAt:now.Add(time.Minute)}
	if err:=repo.CreateApproval(ctx,a);err!=nil{t.Fatalf("create approval: %v",err)}
	if _,err:=repo.GetApproval(ctx,"other-tenant",a.ID);err!=app.ErrApprovalNotFound{t.Fatalf("cross-tenant read err=%v",err)}
	if err:=repo.RevokeApproval(ctx,tenant,a.ID,"admin","premature",time.Now().UTC());err!=app.ErrApprovalNotRevocable{t.Fatalf("pending approval revoke err=%v, want ErrApprovalNotRevocable",err)}
	if err:=repo.CreateApproval(ctx,app.Approval{ID:a.ID+"-duplicate",TenantID:tenant,TaskID:taskID,Requester:"requester",RiskLevel:"high",RiskTier:"L2",PlanDigest:digest,Rationale:"duplicate",Status:app.ApprovalPending,RequestedAt:now,ExpiresAt:now.Add(time.Minute)});err==nil{t.Fatal("second pending approval for same task was accepted")}
	if _,err:=repo.DecideApproval(ctx,tenant,a.ID,"independent-reviewer",app.ApprovalApproved,"reviewed rollback and evidence",digest+"tampered",time.Now().UTC());err!=app.ErrApprovalPlanChanged{t.Fatalf("changed plan digest err=%v, want ErrApprovalPlanChanged",err)}
	approved,err:=repo.DecideApproval(ctx,tenant,a.ID,"independent-reviewer",app.ApprovalApproved,"reviewed rollback and evidence",digest,time.Now().UTC())
	if err!=nil{t.Fatalf("independent decision: %v",err)}
	if approved.Status!=app.ApprovalApproved||approved.Approver!="independent-reviewer"{t.Fatalf("unexpected approval decision: %#v",approved)}
	if _,err:=repo.DecideApproval(ctx,tenant,a.ID,"another-reviewer",app.ApprovalRejected,"changed mind",digest,time.Now().UTC());err!=app.ErrApprovalConflict{t.Fatalf("second decision err=%v, want conflict",err)}
	var status string
	if err:=repo.db.QueryRowContext(ctx,`SELECT status FROM task_approvals WHERE tenant_id=$1 AND id=$2`,tenant,a.ID).Scan(&status);err!=nil{t.Fatal(err)}
	if status!=app.ApprovalApproved{t.Fatalf("persisted status=%q",status)}
	if err:=repo.RevokeApproval(ctx,tenant,a.ID,"security-admin","emergency revocation",time.Now().UTC());err!=nil{t.Fatalf("revoke approval: %v",err)}
	revoked,err:=repo.GetApproval(ctx,tenant,a.ID)
	if err!=nil{t.Fatal(err)}
	if revoked.Status!=app.ApprovalRevoked||revoked.RevokedBy!="security-admin"{t.Fatalf("revocation not projected: %#v",revoked)}
	if err:=repo.RevokeApproval(ctx,tenant,a.ID,"another-admin","duplicate revoke",time.Now().UTC());err!=app.ErrApprovalNotRevocable{t.Fatalf("duplicate revoke err=%v, want ErrApprovalNotRevocable",err)}
	revokedItems,revokedTotal,err:=repo.ListApprovals(ctx,tenant,app.ApprovalRevoked,10,0)
	if err!=nil{t.Fatal(err)}
	if revokedTotal!=1||len(revokedItems)!=1{t.Fatalf("revoked approval list total=%d items=%d",revokedTotal,len(revokedItems))}
	if _,err:=repo.db.ExecContext(ctx,"UPDATE approval_revocations SET reason=$1 WHERE approval_id=$2","tampered",a.ID);err==nil{t.Fatal("revocation ledger accepted UPDATE")}
	if _,err:=repo.db.ExecContext(ctx,"DELETE FROM approval_revocations WHERE approval_id=$1",a.ID);err==nil{t.Fatal("revocation ledger accepted DELETE")}
}


func TestPolicyPersistenceTenantScopeAndImmutableDisable(t *testing.T) {
	dsn:=os.Getenv("DATABASE_URL")
	if dsn=="" { t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped") }
	ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
	repo,err:=OpenPostgres(ctx,dsn);if err!=nil{t.Fatal(err)};defer repo.Close()
	id:=fmt.Sprintf("policy-%d",time.Now().UnixNano())
	tenant:="policy-tenant-"+fmt.Sprint(time.Now().UnixNano())
	rule:=policy.Rule{ID:id,TenantID:tenant,Name:"production deploy",Action:"k8s:deploy",Effect:policy.EffectAllow,Priority:100,SubjectRoles:[]string{"ops_operator"},Environment:"production",ResourceKind:"deployment",RequiredLabels:map[string]string{"team":"platform"},Enabled:true,CreatedBy:"policy-admin"}
	if err:=repo.CreatePolicy(ctx,rule);err!=nil{t.Fatalf("create policy: %v",err)}
	items,total,err:=repo.ListPolicies(ctx,tenant,false,10,0)
	if err!=nil{t.Fatal(err)}
	if total!=1||len(items)!=1{t.Fatalf("tenant policy list total=%d items=%d",total,len(items))}
	got:=items[0]
	if got.Environment!="production"||got.ResourceKind!="deployment"||got.RequiredLabels["team"]!="platform"||got.SubjectRoles[0]!="ops_operator"{t.Fatalf("policy selectors not persisted: %#v",got)}
	other,otherTotal,err:=repo.ListPolicies(ctx,"other-tenant",true,10,0)
	if err!=nil{t.Fatal(err)}
	if otherTotal!=0||len(other)!=0{t.Fatalf("cross-tenant policy visible: %#v",other)}
	if err:=repo.DisablePolicy(ctx,tenant,id,time.Now().UTC());err!=nil{t.Fatalf("disable policy: %v",err)}
	active,activeTotal,err:=repo.ListPolicies(ctx,tenant,false,10,0)
	if err!=nil{t.Fatal(err)}
	if activeTotal!=0||len(active)!=0{t.Fatalf("disabled policy remained active: %#v",active)}
	all,allTotal,err:=repo.ListPolicies(ctx,tenant,true,10,0)
	if err!=nil{t.Fatal(err)}
	if allTotal!=1||len(all)!=1||all[0].Enabled{t.Fatalf("disabled history not retained: %#v",all)}
	if _,err:=repo.db.ExecContext(ctx,`DELETE FROM policy_rules WHERE tenant_id=$1 AND id=$2`,tenant,id);err==nil{t.Fatal("policy ledger accepted DELETE")}
}


func TestKubernetesClusterRegistryTenantScopeAndImmutableDisable(t *testing.T) {
	dsn:=os.Getenv("DATABASE_URL")
	if dsn==""{t.Skip("DATABASE_URL is not set; PostgreSQL integration test skipped")}
	ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
	repo,err:=OpenPostgres(ctx,dsn);if err!=nil{t.Fatal(err)};defer repo.Close()
	tenant:="k8s-tenant-"+fmt.Sprint(time.Now().UnixNano())
	clusterID:="cluster-"+fmt.Sprint(time.Now().UnixNano())
	cluster:=app.KubernetesCluster{TenantID:tenant,ClusterID:clusterID,DisplayName:"Production cluster",CredentialRef:"prod-a",Enabled:true,CreatedBy:"admin",CreatedAt:time.Now().UTC()}
	if err:=repo.CreateKubernetesCluster(ctx,cluster);err!=nil{t.Fatalf("create cluster: %v",err)}
	items,total,err:=repo.ListKubernetesClusters(ctx,tenant,false,10,0)
	if err!=nil{t.Fatal(err)}
	if total!=1||len(items)!=1||items[0].CredentialRef!="prod-a"{t.Fatalf("unexpected cluster list: total=%d items=%#v",total,items)}
	other,otherTotal,err:=repo.ListKubernetesClusters(ctx,"different-tenant",true,10,0)
	if err!=nil{t.Fatal(err)}
	if otherTotal!=0||len(other)!=0{t.Fatalf("cross-tenant cluster visible: %#v",other)}
	if err:=repo.DisableKubernetesCluster(ctx,tenant,clusterID,time.Now().UTC());err!=nil{t.Fatalf("disable cluster: %v",err)}
	active,activeTotal,err:=repo.ListKubernetesClusters(ctx,tenant,false,10,0)
	if err!=nil{t.Fatal(err)}
	if activeTotal!=0||len(active)!=0{t.Fatalf("disabled cluster remains active: %#v",active)}
	all,allTotal,err:=repo.ListKubernetesClusters(ctx,tenant,true,10,0)
	if err!=nil{t.Fatal(err)}
	if allTotal!=1||len(all)!=1||all[0].Enabled{t.Fatalf("disabled cluster history missing: %#v",all)}
	if _,err:=repo.db.ExecContext(ctx,"UPDATE kubernetes_clusters SET display_name=$1 WHERE tenant_id=$2 AND cluster_id=$3","tampered",tenant,clusterID);err==nil{t.Fatal("cluster registry accepted UPDATE")}
	if _,err:=repo.db.ExecContext(ctx,"DELETE FROM kubernetes_clusters WHERE tenant_id=$1 AND cluster_id=$2",tenant,clusterID);err==nil{t.Fatal("cluster registry accepted DELETE")}
}
