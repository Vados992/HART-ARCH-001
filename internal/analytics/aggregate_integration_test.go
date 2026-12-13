package analytics

import (
 "context"
 "os"
 "testing"
 "time"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5/pgxpool"
 "github.com/Vados992/HART-ARCH-001/internal/authz"
 "github.com/Vados992/HART-ARCH-001/internal/store"
)

func TestAggregateSupportCasesEnforcesServiceRoleAndMinimumCohort(t *testing.T){
 migrationDSN:=os.Getenv("HART_TEST_DATABASE_URL")
 runtimeDSN:=os.Getenv("HART_RUNTIME_DATABASE_URL")
 if migrationDSN==""||runtimeDSN==""{t.Skip("PostgreSQL test roles are not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 migrator,err:=pgxpool.New(ctx,migrationDSN);if err!=nil{t.Fatal(err)};defer migrator.Close()
 if err:=store.Migrate(ctx,migrator);err!=nil{t.Fatal(err)}
 runtime,err:=pgxpool.New(ctx,runtimeDSN);if err!=nil{t.Fatal(err)};defer runtime.Close()

 tenant,user,service:=uuid.NewString(),uuid.NewString(),uuid.NewString()
 veteranSubject:="analytics-veteran-"+uuid.NewString()
 serviceSubject:="analytics-service-"+uuid.NewString()
 for _,v:=range []struct{id,subject string}{{user,veteranSubject},{service,serviceSubject}}{
  if _,err:=migrator.Exec(ctx,`INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`,v.subject,v.id,tenant);err!=nil{t.Fatal(err)}
 }
 if _,err:=migrator.Exec(ctx,`INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT(subject) DO NOTHING`,veteranSubject);err!=nil{t.Fatal(err)}
 if _,err:=migrator.Exec(ctx,`INSERT INTO authz.roles(code,description) VALUES('analytics_service','Analytics aggregation workload') ON CONFLICT(code) DO NOTHING`);err!=nil{t.Fatal(err)}
 if _,err:=migrator.Exec(ctx,`INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='analytics_service'`,service,tenant);err!=nil{t.Fatal(err)}

 ownerTx,err:=authz.BeginScopedTx(ctx,runtime,authz.VerifiedContext{SubjectID:user,TenantID:tenant,ExternalSubject:veteranSubject,Purpose:"case_management",RequestID:uuid.NewString()})
 if err!=nil{t.Fatal(err)}
 for i:=0;i<5;i++{
  if _,err:=ownerTx.Exec(ctx,`INSERT INTO support_cases(id,title,description,category,created_by,tenant_id) VALUES($1::uuid,$2,'','social',$3,$4::uuid)`,uuid.NewString(),"Social request "+uuid.NewString(),veteranSubject,tenant);err!=nil{_ = ownerTx.Rollback(ctx);t.Fatal(err)}
 }
 for i:=0;i<4;i++{
  if _,err:=ownerTx.Exec(ctx,`INSERT INTO support_cases(id,title,description,category,created_by,tenant_id) VALUES($1::uuid,$2,'','legal',$3,$4::uuid)`,uuid.NewString(),"Legal request "+uuid.NewString(),veteranSubject,tenant);err!=nil{_ = ownerTx.Rollback(ctx);t.Fatal(err)}
 }
 if err:=ownerTx.Commit(ctx);err!=nil{t.Fatal(err)}

 verified:=authz.VerifiedContext{SubjectID:service,TenantID:tenant,ExternalSubject:serviceSubject,Purpose:"administration",RequestID:uuid.NewString()}
 n,err:=AggregateSupportCases(ctx,runtime,verified);if err!=nil{t.Fatal(err)}
 if n!=1{t.Fatalf("expected one cohort-qualified metric, got %d",n)}
 readTx,err:=authz.BeginScopedTx(ctx,runtime,verified);if err!=nil{t.Fatal(err)}
 var count,cohort int
 if err:=readTx.QueryRow(ctx,`SELECT metric_value,cohort_size FROM analytics.tenant_aggregate_metrics WHERE tenant_id=$1::uuid AND metric_code='support_case_count'`,tenant).Scan(&count,&cohort);err!=nil{t.Fatal(err)}
 if count!=5||cohort!=5{t.Fatalf("expected thresholded count=5/cohort=5, got %d/%d",count,cohort)}
 if err:=readTx.Commit(ctx);err!=nil{t.Fatal(err)}

 // A normal veteran identity cannot invoke the aggregation service.
 denied:=authz.VerifiedContext{SubjectID:user,TenantID:tenant,ExternalSubject:veteranSubject,Purpose:"administration",RequestID:uuid.NewString()}
 if _,err:=AggregateSupportCases(ctx,runtime,denied);err!=ErrNotAnalyticsService{t.Fatalf("expected service role denial, got %v",err)}
}
