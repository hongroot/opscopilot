package app

import "testing"

func TestCanonicalTaskPlanDigestIsDeterministicAndBindsIntent(t *testing.T) {
	first:=TaskInput{TenantID:"tenant-a",ID:"task-1",Type:"change",Description:"scale workload",Parameters:map[string]any{"replicas":int(3),"namespace":"production"}}
	second:=TaskInput{TenantID:"tenant-a",ID:"task-1",Type:"change",Description:"scale workload",Parameters:map[string]any{"namespace":"production","replicas":int(3)}}
	a,err:=CanonicalTaskPlanDigest(first);if err!=nil{t.Fatal(err)}
	b,err:=CanonicalTaskPlanDigest(second);if err!=nil{t.Fatal(err)}
	if a!=b||len(a)!=64{t.Fatalf("digest not deterministic: %q != %q",a,b)}
	second.Parameters["replicas"]=4
	c,err:=CanonicalTaskPlanDigest(second);if err!=nil{t.Fatal(err)}
	if c==a{t.Fatal("changed plan parameters retained the same digest")}
	second=first;second.TenantID="tenant-b"
	d,err:=CanonicalTaskPlanDigest(second);if err!=nil{t.Fatal(err)}
	if d==a{t.Fatal("cross-tenant plan retained the same digest")}
}
