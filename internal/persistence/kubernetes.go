package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/hongroot/opscopilot/internal/app"
)

func (p *Postgres) CreateKubernetesCluster(ctx context.Context,cluster app.KubernetesCluster)error{
	if cluster.TenantID==""||cluster.ClusterID==""||cluster.DisplayName==""||cluster.CredentialRef==""||cluster.CreatedBy==""{return errors.New("tenant, cluster id, display name, credential reference and creator are required")}
	_,err:=p.db.ExecContext(ctx,`INSERT INTO kubernetes_clusters(tenant_id,cluster_id,display_name,credential_ref,enabled,created_by,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7)`,cluster.TenantID,cluster.ClusterID,cluster.DisplayName,cluster.CredentialRef,cluster.Enabled,cluster.CreatedBy,cluster.CreatedAt)
	return err
}

func (p *Postgres) ListKubernetesClusters(ctx context.Context,tenantID string,includeDisabled bool,limit,offset int)([]app.KubernetesCluster,int,error){
	var total int
	if err:=p.db.QueryRowContext(ctx,`SELECT count(*) FROM kubernetes_clusters WHERE tenant_id=$1 AND ($2 OR enabled=TRUE)`,tenantID,includeDisabled).Scan(&total);err!=nil{return nil,0,err}
	rows,err:=p.db.QueryContext(ctx,`SELECT tenant_id,cluster_id,display_name,credential_ref,enabled,created_by,created_at,disabled_at
		FROM kubernetes_clusters WHERE tenant_id=$1 AND ($2 OR enabled=TRUE)
		ORDER BY created_at DESC LIMIT $3 OFFSET $4`,tenantID,includeDisabled,limit,offset)
	if err!=nil{return nil,0,err};defer rows.Close()
	items:=make([]app.KubernetesCluster,0)
	for rows.Next(){
		var cluster app.KubernetesCluster;var disabled sql.NullTime
		if err:=rows.Scan(&cluster.TenantID,&cluster.ClusterID,&cluster.DisplayName,&cluster.CredentialRef,&cluster.Enabled,&cluster.CreatedBy,&cluster.CreatedAt,&disabled);err!=nil{return nil,0,err}
		if disabled.Valid{cluster.DisabledAt=&disabled.Time};items=append(items,cluster)
	}
	return items,total,rows.Err()
}

func (p *Postgres) GetKubernetesCluster(ctx context.Context,tenantID,clusterID string)(app.KubernetesCluster,error){
	var cluster app.KubernetesCluster;var disabled sql.NullTime
	err:=p.db.QueryRowContext(ctx,`SELECT tenant_id,cluster_id,display_name,credential_ref,enabled,created_by,created_at,disabled_at
		FROM kubernetes_clusters WHERE tenant_id=$1 AND cluster_id=$2`,tenantID,clusterID).Scan(
		&cluster.TenantID,&cluster.ClusterID,&cluster.DisplayName,&cluster.CredentialRef,&cluster.Enabled,&cluster.CreatedBy,&cluster.CreatedAt,&disabled)
	if errors.Is(err,sql.ErrNoRows){return cluster,app.ErrKubernetesClusterNotFound};if err!=nil{return cluster,err}
	if disabled.Valid{cluster.DisabledAt=&disabled.Time};return cluster,nil
}

func (p *Postgres) DisableKubernetesCluster(ctx context.Context,tenantID,clusterID string,at time.Time)error{
	res,err:=p.db.ExecContext(ctx,`UPDATE kubernetes_clusters SET enabled=FALSE,disabled_at=$3 WHERE tenant_id=$1 AND cluster_id=$2 AND enabled=TRUE`,tenantID,clusterID,at)
	if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err};if n==0{return app.ErrKubernetesClusterNotFound};return nil
}
