package app

import (
	"testing"
	"time"
)

func TestVerifyAuditChainDetectsTamperingAndLegacyGaps(t *testing.T) {
	now:=time.Date(2026,12,9,12,0,0,123456789,time.UTC)
	first:=AuditEvent{ID:1,TenantID:"tenant-a",ActorSubject:"subject-a",Action:"GET /api/v1/tasks",Outcome:"attempt",ResourcePath:"/api/v1/tasks",CreatedAt:now}
	first.CanonicalPayload,_=CanonicalAuditPayload(first)
	first.EventHash,_=ComputeAuditEventHash(first)
	second:=AuditEvent{ID:2,TenantID:"tenant-a",ActorSubject:"subject-a",Action:"GET /api/v1/tasks",Outcome:"success",HTTPStatus:200,ResourcePath:"/api/v1/tasks",PreviousHash:first.EventHash,CreatedAt:now.Add(time.Second)}
	second.CanonicalPayload,_=CanonicalAuditPayload(second)
	second.EventHash,_=ComputeAuditEventHash(second)
	result:=VerifyAuditChain([]AuditEvent{first,second})
	if !result.Valid||!result.ChainLinked||result.EventCount!=2{t.Fatalf("valid chain rejected: %#v",result)}
	tampered:=second;tampered.Outcome="denied"
	result=VerifyAuditChain([]AuditEvent{first,tampered})
	if result.Valid||result.ChainLinked||result.FirstInvalidID!=2{t.Fatalf("tampering was not detected: %#v",result)}
	legacy:=first;legacy.ID=3;legacy.PreviousHash=second.EventHash;legacy.EventHash="legacy-hash";legacy.CanonicalPayload=""
	result=VerifyAuditChain([]AuditEvent{first,second,legacy})
	if result.Valid||!result.ChainLinked||result.LegacyUnverifiableCount!=1||result.FirstUnverifiableID!=3||result.FirstInvalidID!=0{t.Fatalf("legacy gap was not reported accurately: %#v",result)}
}
