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

type legalMatter struct {
 ID string `json:"id"`
 Status string `json:"status"`
 MatterCode string `json:"matter_code"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}
type legalMatterInput struct { MatterCode string `json:"matter_code"` }
type legalMatterStatusInput struct { Status string `json:"status"` }

var legalMatterCodes=map[string]bool{
 "benefits_appeal":true,"housing_dispute":true,"employment_rights":true,
 "compensation_claim":true,"document_assistance":true,"family_law_referral":true,"other":true,
}

func(s *Server)listLegalMatters(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 if !s.authorize(p,"read",authz.Resource{Type:"legal_matter",TenantID:p.TenantID,OwnerID:p.UserID,Sensitivity:"standard"},"legal_assistance",false){writeError(w,403,"abac_denied");return}
 rows,err:=tx.Query(r.Context(),`SELECT id::text,status,summary,created_at,updated_at
 FROM legal.matters
 WHERE veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid)
 ORDER BY created_at DESC LIMIT 50`,p.UserID,p.TenantID)
 if err!=nil{writeError(w,500,"legal_matter_query_failed");return}
 defer rows.Close()
 items:=[]legalMatter{}
 for rows.Next(){var v legalMatter;var storedCode string
  if err:=rows.Scan(&v.ID,&v.Status,&storedCode,&v.CreatedAt,&v.UpdatedAt);err!=nil{writeError(w,500,"legal_matter_scan_failed");return}
  v.MatterCode=strings.TrimPrefix(storedCode,"matter_code:")
  items=append(items,v)
 }
 if err:=rows.Err();err!=nil{writeError(w,500,"legal_matter_query_failed");return}
 if err:=s.audit(r.Context(),tx,p,"list","legal_matter","",p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,200,map[string]any{"items":items})
}

func(s *Server)createLegalMatter(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 if !s.authorize(p,"create",authz.Resource{Type:"legal_matter",TenantID:p.TenantID,OwnerID:p.UserID,Sensitivity:"standard"},"legal_assistance",false){writeError(w,403,"abac_denied");return}
 r.Body=http.MaxBytesReader(w,r.Body,2<<10)
 var in legalMatterInput
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if err:=d.Decode(&in);err!=nil{writeError(w,400,"invalid_json");return}
 in.MatterCode=strings.TrimSpace(in.MatterCode)
 if !legalMatterCodes[in.MatterCode]{writeError(w,400,"legal_matter_code_invalid");return}
 var veteranID string
 err:=tx.QueryRow(r.Context(),`SELECT id::text FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid`,p.UserID,p.TenantID).Scan(&veteranID)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,409,"veteran_profile_required");return}
 if err!=nil{writeError(w,500,"profile_query_failed");return}
 var v legalMatter;var storedCode string
 err=tx.QueryRow(r.Context(),`INSERT INTO legal.matters(veteran_id,tenant_id,status,summary)
 VALUES($1::uuid,$2::uuid,'submitted',$3)
 RETURNING id::text,status,summary,created_at,updated_at`,veteranID,p.TenantID,"matter_code:"+in.MatterCode).Scan(&v.ID,&v.Status,&storedCode,&v.CreatedAt,&v.UpdatedAt)
 if err!=nil{writeError(w,403,"legal_matter_create_denied");return}
 v.MatterCode=strings.TrimPrefix(storedCode,"matter_code:")
 if err=s.audit(r.Context(),tx,p,"create","legal_matter",v.ID,p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,201,v)
}

func(s *Server)listAssignedLegalMatters(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 if !s.authorize(p,"read",authz.Resource{Type:"legal_matter",TenantID:p.TenantID,AssignedUserID:p.UserID,Sensitivity:"standard"},"legal_assistance",false){writeError(w,403,"legal_advisor_role_required");return}
 rows,err:=tx.Query(r.Context(),`SELECT m.id::text,m.status,m.summary,m.created_at,m.updated_at
 FROM legal.matters m
 WHERE m.tenant_id=$1::uuid AND m.assigned_to=$2::uuid
   AND authz.has_veteran_assignment(m.veteran_id,'legal_assistance')
 ORDER BY m.created_at LIMIT 100`,p.TenantID,p.UserID)
 if err!=nil{writeError(w,500,"legal_queue_query_failed");return}
 defer rows.Close()
 items:=[]legalMatter{}
 for rows.Next(){var v legalMatter;var storedCode string
  if err:=rows.Scan(&v.ID,&v.Status,&storedCode,&v.CreatedAt,&v.UpdatedAt);err!=nil{writeError(w,500,"legal_queue_scan_failed");return}
  v.MatterCode=strings.TrimPrefix(storedCode,"matter_code:")
  items=append(items,v)
 }
 if err:=rows.Err();err!=nil{writeError(w,500,"legal_queue_query_failed");return}
 if err:=s.audit(r.Context(),tx,p,"list_assigned","legal_matter","",p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,200,map[string]any{"items":items})
}

func(s *Server)updateLegalMatterStatus(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 id:=r.PathValue("id")
 if _,err:=uuid.Parse(id);err!=nil{writeError(w,400,"legal_matter_id_invalid");return}
 r.Body=http.MaxBytesReader(w,r.Body,2<<10)
 var in legalMatterStatusInput
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if err:=d.Decode(&in);err!=nil{writeError(w,400,"invalid_json");return}
 in.Status=strings.TrimSpace(in.Status)
 var owner bool
 var assignedTo string
 err:=tx.QueryRow(r.Context(),`SELECT EXISTS(SELECT 1 FROM veteran.profiles v WHERE v.id=m.veteran_id AND v.user_id=authz.current_user_id()),COALESCE(m.assigned_to::text,'')
 FROM legal.matters m WHERE m.id=$1::uuid AND m.tenant_id=$2::uuid FOR UPDATE`,id,p.TenantID).Scan(&owner,&assignedTo)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"legal_matter_not_found");return}
 if err!=nil{writeError(w,500,"legal_matter_query_failed");return}
 assigned:=assignedTo!=""&&assignedTo==p.UserID
 if owner {
  if !s.authorize(p,"update",authz.Resource{Type:"legal_matter",ID:id,TenantID:p.TenantID,OwnerID:p.UserID,Sensitivity:"standard"},"legal_assistance",false){writeError(w,403,"abac_denied");return}
 } else if assigned {
  if !s.authorize(p,"update",authz.Resource{Type:"legal_matter",ID:id,TenantID:p.TenantID,AssignedUserID:p.UserID,Sensitivity:"standard"},"legal_assistance",false){writeError(w,403,"abac_denied");return}
  if !hasRole(p.Roles,"legal_advisor"){writeError(w,403,"legal_advisor_role_required");return}
 } else {writeError(w,404,"legal_matter_not_found");return}
 var current string
 err=tx.QueryRow(r.Context(),`SELECT status FROM legal.matters WHERE id=$1::uuid`,id).Scan(&current)
 if err!=nil{writeError(w,500,"legal_matter_query_failed");return}
 allowed:=false
 if owner {allowed=validVeteranLegalTransition(current,in.Status)} else {allowed=validAdvisorLegalTransition(current,in.Status)}
 if !allowed{writeError(w,409,"legal_matter_transition_not_allowed");return}
 var v legalMatter;var storedCode string
 err=tx.QueryRow(r.Context(),`UPDATE legal.matters SET status=$2,updated_at=now()
 WHERE id=$1::uuid
 RETURNING id::text,status,summary,created_at,updated_at`,id,in.Status).Scan(&v.ID,&v.Status,&storedCode,&v.CreatedAt,&v.UpdatedAt)
 if err!=nil{writeError(w,500,"legal_matter_update_failed");return}
 v.MatterCode=strings.TrimPrefix(storedCode,"matter_code:")
 if err=s.audit(r.Context(),tx,p,"update_status","legal_matter",v.ID,p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,200,v)
}

func validVeteranLegalTransition(current,next string)bool{
 return next=="withdrawn"&&(current=="submitted"||current=="awaiting_information")
}
func validAdvisorLegalTransition(current,next string)bool{
 switch current{
 case "submitted":return next=="under_review"||next=="awaiting_information"
 case "under_review":return next=="awaiting_information"||next=="resolved"||next=="closed"
 case "awaiting_information":return next=="under_review"||next=="resolved"||next=="closed"
 default:return false
 }
}
