package httpapi

import (
 "context"
 "encoding/json"
 "io"
 "log/slog"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5/pgxpool"
 "github.com/Vados992/HART-ARCH-001/internal/auth"
 "github.com/Vados992/HART-ARCH-001/internal/authz"
 "github.com/Vados992/HART-ARCH-001/internal/config"
 "github.com/Vados992/HART-ARCH-001/internal/connectors"
 "github.com/Vados992/HART-ARCH-001/internal/store"
)

func TestRecoveryPlanWorkflowIsTenantScoped(t *testing.T){
 migrationDSN,runtimeDSN:=os.Getenv("HART_TEST_DATABASE_URL"),os.Getenv("HART_RUNTIME_DATABASE_URL")
 if migrationDSN==""||runtimeDSN==""{t.Skip("PostgreSQL test roles are not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 migrator,err:=pgxpool.New(ctx,migrationDSN);if err!=nil{t.Fatal(err)};defer migrator.Close()
 if err:=store.Migrate(ctx,migrator);err!=nil{t.Fatal(err)}
 runtime,err:=pgxpool.New(ctx,runtimeDSN);if err!=nil{t.Fatal(err)};defer runtime.Close()

 type identity struct{subject,user,tenant,profile string}
 a:=identity{"recovery-veteran-"+uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()}
 b:=identity{"recovery-outsider-"+uuid.NewString(),uuid.NewString(),uuid.NewString(),uuid.NewString()}
 advisorSubject,advisorUser:="legal-advisor-"+uuid.NewString(),uuid.NewString()
 for _,v:=range []identity{a,b}{
  if _,err:=migrator.Exec(ctx,`INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`,v.subject,v.user,v.tenant);err!=nil{t.Fatal(err)}
  profileTx,err:=authz.BeginScopedTx(ctx,runtime,authz.VerifiedContext{SubjectID:v.user,TenantID:v.tenant,ExternalSubject:v.subject,Purpose:"self_access",RequestID:uuid.NewString()})
  if err!=nil{t.Fatal(err)}
  if _,err:=profileTx.Exec(ctx,`INSERT INTO veteran.profiles(id,user_id,tenant_id,display_name,preferred_language) VALUES($1::uuid,$2::uuid,$3::uuid,'Test Veteran','en')`,v.profile,v.user,v.tenant);err!=nil{_ = profileTx.Rollback(ctx);t.Fatal(err)}
  if err:=profileTx.Commit(ctx);err!=nil{t.Fatal(err)}
  if _,err:=migrator.Exec(ctx,`INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='veteran'`,v.user,v.tenant);err!=nil{t.Fatal(err)}
 }
 if _,err:=migrator.Exec(ctx,`INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`,advisorSubject,advisorUser,a.tenant);err!=nil{t.Fatal(err)}
 if _,err:=migrator.Exec(ctx,`INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='legal_advisor'`,advisorUser,a.tenant);err!=nil{t.Fatal(err)}
 if _,err:=migrator.Exec(ctx,`INSERT INTO authz.veteran_assignments(veteran_id,user_id,tenant_id,relationship,active) VALUES($1::uuid,$2::uuid,$3::uuid,'legal_assistance',true)`,a.profile,advisorUser,a.tenant);err!=nil{t.Fatal(err)}
 provider:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if err:=r.ParseForm();err!=nil{t.Errorf("parse introspection form: %v",err)}
  token:=r.Form.Get("token")
  subject:=""
  switch token{case "recovery-token-a":subject=a.subject;case "recovery-token-b":subject=b.subject;case "legal-advisor-token":subject=advisorSubject}
  if subject==""{w.WriteHeader(http.StatusUnauthorized);return}
  _=json.NewEncoder(w).Encode(map[string]any{"active":true,"sub":subject,"exp":time.Now().Add(time.Minute).Unix()})
 }))
 defer provider.Close()
 verifier:=auth.NewIntrospector(config.Config{IntrospectionURL:provider.URL,OAuthClientID:"test",OAuthClientSecret:"secret"},provider.Client())
 handler:=New(runtime,verifier,connectors.Registry{},slog.New(slog.NewTextHandler(io.Discard,nil)),"")

 call:=func(method,path,token,body string)*httptest.ResponseRecorder{
  req:=httptest.NewRequest(method,path,strings.NewReader(body));req.Header.Set("Authorization","Bearer "+token)
  if body!=""{req.Header.Set("Content-Type","application/json")}
  rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req);return rec
 }
 created:=call(http.MethodPost,"/v1/recovery/plans","recovery-token-a",`{"goals":["mobility","employment","housing"]}`)
 if created.Code!=http.StatusCreated{t.Fatalf("create failed: %d %s",created.Code,created.Body.String())}
 var plan recoveryPlan
 if err:=json.Unmarshal(created.Body.Bytes(),&plan);err!=nil{t.Fatal(err)}
 if plan.ID==""||plan.Status!="draft"||len(plan.Goals)!=3{t.Fatalf("unexpected plan response: %+v",plan)}

 listed:=call(http.MethodGet,"/v1/recovery/plans","recovery-token-a","")
 if listed.Code!=http.StatusOK||!strings.Contains(listed.Body.String(),plan.ID){t.Fatalf("owner cannot list own plan: %d %s",listed.Code,listed.Body.String())}

 activated:=call(http.MethodPatch,"/v1/recovery/plans/"+plan.ID,"recovery-token-a",`{"status":"active"}`)
 if activated.Code!=http.StatusOK{t.Fatalf("valid transition failed: %d %s",activated.Code,activated.Body.String())}
 invalid:=call(http.MethodPatch,"/v1/recovery/plans/"+plan.ID,"recovery-token-a",`{"status":"draft"}`)
 if invalid.Code!=http.StatusConflict{t.Fatalf("invalid transition should be rejected: %d %s",invalid.Code,invalid.Body.String())}

 outsider:=call(http.MethodPatch,"/v1/recovery/plans/"+plan.ID,"recovery-token-b",`{"status":"completed"}`)
 if outsider.Code!=http.StatusNotFound{t.Fatalf("cross-tenant plan should be hidden: %d %s",outsider.Code,outsider.Body.String())}
 outsiderList:=call(http.MethodGet,"/v1/recovery/plans","recovery-token-b","")
 if outsiderList.Code!=http.StatusOK||strings.Contains(outsiderList.Body.String(),plan.ID){t.Fatalf("cross-tenant plan leaked: %d %s",outsiderList.Code,outsiderList.Body.String())}

 socialCreated:=call(http.MethodPost,"/v1/social/applications","recovery-token-a",`{"service_code":"benefits_navigation"}`)
 if socialCreated.Code!=http.StatusCreated{t.Fatalf("social application create failed: %d %s",socialCreated.Code,socialCreated.Body.String())}
 var application socialApplication
 if err:=json.Unmarshal(socialCreated.Body.Bytes(),&application);err!=nil{t.Fatal(err)}
 if application.Status!="submitted"||application.ServiceCode!="benefits_navigation"{t.Fatalf("unexpected social application: %+v",application)}
 socialList:=call(http.MethodGet,"/v1/social/applications","recovery-token-a","")
 if socialList.Code!=http.StatusOK||!strings.Contains(socialList.Body.String(),application.ID){t.Fatalf("social application list failed: %d %s",socialList.Code,socialList.Body.String())}
 withdrawn:=call(http.MethodPatch,"/v1/social/applications/"+application.ID,"recovery-token-a",`{"status":"withdrawn"}`)
 if withdrawn.Code!=http.StatusOK{t.Fatalf("social application withdrawal failed: %d %s",withdrawn.Code,withdrawn.Body.String())}
 repeatedWithdrawal:=call(http.MethodPatch,"/v1/social/applications/"+application.ID,"recovery-token-a",`{"status":"withdrawn"}`)
 if repeatedWithdrawal.Code!=http.StatusConflict{t.Fatalf("repeated withdrawal should be rejected: %d %s",repeatedWithdrawal.Code,repeatedWithdrawal.Body.String())}

 opportunities:=call(http.MethodGet,"/v1/employment/opportunities","recovery-token-a","")
 if opportunities.Code!=http.StatusOK||!strings.Contains(opportunities.Body.String(),"Read-only opportunity discovery"){t.Fatalf("employment directory access failed: %d %s",opportunities.Code,opportunities.Body.String())}

 legalCreated:=call(http.MethodPost,"/v1/legal/matters","recovery-token-a",`{"matter_code":"benefits_appeal"}`)
 if legalCreated.Code!=http.StatusCreated{t.Fatalf("legal matter create failed: %d %s",legalCreated.Code,legalCreated.Body.String())}
 var matter legalMatter
 if err:=json.Unmarshal(legalCreated.Body.Bytes(),&matter);err!=nil{t.Fatal(err)}
 if matter.MatterCode!="benefits_appeal"||matter.Status!="submitted"{t.Fatalf("unexpected legal matter: %+v",matter)}
 ownerAssignmentTx,err:=authz.BeginScopedTx(ctx,runtime,authz.VerifiedContext{SubjectID:a.user,TenantID:a.tenant,ExternalSubject:a.subject,Purpose:"legal_assistance",RequestID:uuid.NewString()})
 if err!=nil{t.Fatal(err)}
 if _,err:=ownerAssignmentTx.Exec(ctx,`UPDATE legal.matters SET assigned_to=$2::uuid WHERE id=$1::uuid`,matter.ID,advisorUser);err!=nil{_ = ownerAssignmentTx.Rollback(ctx);t.Fatal(err)}
 if err:=ownerAssignmentTx.Commit(ctx);err!=nil{t.Fatal(err)}
 advisorQueue:=call(http.MethodGet,"/v1/legal/assigned","legal-advisor-token","")
 if advisorQueue.Code!=http.StatusOK||!strings.Contains(advisorQueue.Body.String(),matter.ID){t.Fatalf("assigned legal advisor queue failed: %d %s",advisorQueue.Code,advisorQueue.Body.String())}
 advisorReview:=call(http.MethodPatch,"/v1/legal/matters/"+matter.ID,"legal-advisor-token",`{"status":"awaiting_information"}`)
 if advisorReview.Code!=http.StatusOK{t.Fatalf("assigned advisor status transition failed: %d %s",advisorReview.Code,advisorReview.Body.String())}
 ownerWithdraw:=call(http.MethodPatch,"/v1/legal/matters/"+matter.ID,"recovery-token-a",`{"status":"withdrawn"}`)
 if ownerWithdraw.Code!=http.StatusOK{t.Fatalf("veteran withdrawal failed: %d %s",ownerWithdraw.Code,ownerWithdraw.Body.String())}
}
