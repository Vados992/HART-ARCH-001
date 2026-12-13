package httpapi

import (
 "encoding/json"
 "errors"
 "net/http"
 "strings"
 "time"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
 "github.com/Vados992/HART-ARCH-001/internal/authz"
)

type socialApplication struct {
 ID string `json:"id"`
 ServiceCode string `json:"service_code"`
 Status string `json:"status"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}
type socialApplicationInput struct { ServiceCode string `json:"service_code"` }
type socialApplicationStatusInput struct { Status string `json:"status"` }

var socialServiceCodes=map[string]bool{
 "benefits_navigation":true,"housing_support":true,"employment_referral":true,
 "education_referral":true,"transport_assistance":true,"family_support":true,
}

func(s *Server)listSocialApplications(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 if !s.authorize(p,"read",authz.Resource{Type:"social_application",TenantID:p.TenantID,OwnerID:p.UserID,Sensitivity:"standard"},"self_access",false){writeError(w,403,"abac_denied");return}
 rows,err:=tx.Query(r.Context(),`SELECT id::text,service_code,status,created_at,updated_at
 FROM social.applications
 WHERE veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid)
 ORDER BY created_at DESC LIMIT 50`,p.UserID,p.TenantID)
 if err!=nil{writeError(w,500,"social_application_query_failed");return}
 defer rows.Close()
 items:=[]socialApplication{}
 for rows.Next(){var v socialApplication;if err:=rows.Scan(&v.ID,&v.ServiceCode,&v.Status,&v.CreatedAt,&v.UpdatedAt);err!=nil{writeError(w,500,"social_application_scan_failed");return};items=append(items,v)}
 if err:=rows.Err();err!=nil{writeError(w,500,"social_application_query_failed");return}
 if err:=s.audit(r.Context(),tx,p,"list","social_application","",p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,200,map[string]any{"items":items})
}

func(s *Server)createSocialApplication(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 if !s.authorize(p,"create",authz.Resource{Type:"social_application",TenantID:p.TenantID,OwnerID:p.UserID,Sensitivity:"standard"},"self_access",false){writeError(w,403,"abac_denied");return}
 r.Body=http.MaxBytesReader(w,r.Body,2<<10)
 var in socialApplicationInput
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if err:=d.Decode(&in);err!=nil{writeError(w,400,"invalid_json");return}
 in.ServiceCode=strings.TrimSpace(in.ServiceCode)
 if !socialServiceCodes[in.ServiceCode]{writeError(w,400,"social_service_code_invalid");return}
 var veteranID string
 err:=tx.QueryRow(r.Context(),`SELECT id::text FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid`,p.UserID,p.TenantID).Scan(&veteranID)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,409,"veteran_profile_required");return}
 if err!=nil{writeError(w,500,"profile_query_failed");return}
 var v socialApplication
 err=tx.QueryRow(r.Context(),`INSERT INTO social.applications(veteran_id,tenant_id,service_code,payload)
 VALUES($1::uuid,$2::uuid,$3,'{}'::jsonb)
 RETURNING id::text,service_code,status,created_at,updated_at`,veteranID,p.TenantID,in.ServiceCode).Scan(&v.ID,&v.ServiceCode,&v.Status,&v.CreatedAt,&v.UpdatedAt)
 if err!=nil{writeError(w,403,"social_application_create_denied");return}
 if err=s.audit(r.Context(),tx,p,"create","social_application",v.ID,p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,201,v)
}

func(s *Server)withdrawSocialApplication(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 id:=r.PathValue("id")
 if _,err:=uuid.Parse(id);err!=nil{writeError(w,400,"social_application_id_invalid");return}
 if !s.authorize(p,"update",authz.Resource{Type:"social_application",ID:id,TenantID:p.TenantID,OwnerID:p.UserID,Sensitivity:"standard"},"self_access",false){writeError(w,403,"abac_denied");return}
 r.Body=http.MaxBytesReader(w,r.Body,2<<10)
 var in socialApplicationStatusInput
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if err:=d.Decode(&in);err!=nil{writeError(w,400,"invalid_json");return}
 if strings.TrimSpace(in.Status)!="withdrawn"{writeError(w,400,"only_withdrawal_is_available_to_self_service");return}
 var current string
 err:=tx.QueryRow(r.Context(),`SELECT status FROM social.applications
 WHERE id=$1::uuid AND veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$2::uuid AND tenant_id=$3::uuid)
 FOR UPDATE`,id,p.UserID,p.TenantID).Scan(&current)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"social_application_not_found");return}
 if err!=nil{writeError(w,500,"social_application_query_failed");return}
 if current!="submitted"&&current!="under_review"&&current!="awaiting_information"{writeError(w,409,"social_application_transition_not_allowed");return}
 var v socialApplication
 err=tx.QueryRow(r.Context(),`UPDATE social.applications SET status='withdrawn',updated_at=now()
 WHERE id=$1::uuid RETURNING id::text,service_code,status,created_at,updated_at`,id).Scan(&v.ID,&v.ServiceCode,&v.Status,&v.CreatedAt,&v.UpdatedAt)
 if err!=nil{writeError(w,500,"social_application_update_failed");return}
 if err=s.audit(r.Context(),tx,p,"withdraw","social_application",v.ID,p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,200,v)
}
