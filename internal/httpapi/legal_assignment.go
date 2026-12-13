package httpapi

import (
 "encoding/json"
 "errors"
 "net/http"
 "time"

 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
 "github.com/Vados992/HART-ARCH-001/internal/authz"
)

type legalAssignmentInput struct { UserID string `json:"user_id"` }
type legalAssignmentResult struct {
 MatterID string `json:"matter_id"`
 UserID string `json:"user_id"`
 Relationship string `json:"relationship"`
 AssignedAt time.Time `json:"assigned_at"`
}

func(s *Server)assignLegalMatter(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 id:=r.PathValue("id")
 if _,err:=uuid.Parse(id);err!=nil{writeError(w,400,"legal_matter_id_invalid");return}
 if !s.authorize(p,"assign",authz.Resource{Type:"legal_matter",ID:id,TenantID:p.TenantID,Sensitivity:"standard"},"legal_assistance",false){writeError(w,403,"legal_assignment_denied");return}
 r.Body=http.MaxBytesReader(w,r.Body,2<<10)
 var in legalAssignmentInput
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if err:=d.Decode(&in);err!=nil{writeError(w,400,"invalid_json");return}
 if _,err:=uuid.Parse(in.UserID);err!=nil{writeError(w,400,"assignee_id_invalid");return}
 var veteranID string
 err:=tx.QueryRow(r.Context(),`SELECT veteran_id::text FROM legal.matters WHERE id=$1::uuid AND tenant_id=$2::uuid FOR UPDATE`,id,p.TenantID).Scan(&veteranID)
 if errors.Is(err,pgx.ErrNoRows){writeError(w,404,"legal_matter_not_found");return}
 if err!=nil{writeError(w,500,"legal_matter_query_failed");return}
 var active bool
 err=tx.QueryRow(r.Context(),`SELECT EXISTS(
 SELECT 1 FROM authz.identities i
 JOIN authz.user_roles ur ON ur.user_id=i.user_id AND (ur.tenant_id IS NULL OR ur.tenant_id=i.tenant_id)
 JOIN authz.roles role ON role.id=ur.role_id
 WHERE i.user_id=$1::uuid AND i.tenant_id=$2::uuid AND i.active=true AND role.code='legal_advisor'
 )`,in.UserID,p.TenantID).Scan(&active)
 if err!=nil{writeError(w,500,"assignee_lookup_failed");return}
 if !active{writeError(w,409,"legal_advisor_not_provisioned");return}
 if _,err:=tx.Exec(r.Context(),`UPDATE authz.veteran_assignments SET active=false,valid_until=now()
 WHERE veteran_id=$1::uuid AND tenant_id=$2::uuid AND relationship='legal_assistance' AND active=true AND user_id<>$3::uuid`,veteranID,p.TenantID,in.UserID);err!=nil{writeError(w,500,"legal_assignment_revoke_failed");return}
 if _,err:=tx.Exec(r.Context(),`INSERT INTO authz.veteran_assignments(veteran_id,user_id,tenant_id,relationship,active,valid_from,valid_until)
 VALUES($1::uuid,$2::uuid,$3::uuid,'legal_assistance',true,now(),NULL)
 ON CONFLICT(veteran_id,user_id,relationship) DO UPDATE SET active=true,valid_from=now(),valid_until=NULL`,veteranID,in.UserID,p.TenantID);err!=nil{writeError(w,500,"legal_assignment_write_failed");return}
 if _,err:=tx.Exec(r.Context(),`UPDATE legal.matters SET assigned_to=$2::uuid,updated_at=now() WHERE id=$1::uuid`,id,in.UserID);err!=nil{writeError(w,500,"legal_matter_assignment_update_failed");return}
 if err:=s.audit(r.Context(),tx,p,"assign","legal_matter",id,p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,200,legalAssignmentResult{MatterID:id,UserID:in.UserID,Relationship:"legal_assistance",AssignedAt:time.Now().UTC()})
}

type legalAssignmentQueueItem struct {
 ID string `json:"id"`
 MatterCode string `json:"matter_code"`
 Status string `json:"status"`
 CreatedAt time.Time `json:"created_at"`
}

func(s *Server)listLegalAssignmentQueue(w http.ResponseWriter,r *http.Request){
 p,tx:=getP(r),getTx(r)
 if !s.authorize(p,"assign",authz.Resource{Type:"legal_matter",TenantID:p.TenantID,Sensitivity:"standard"},"legal_assistance",false){writeError(w,403,"legal_assignment_denied");return}
 rows,err:=tx.Query(r.Context(),`SELECT id::text,matter_code,status,created_at
 FROM legal.matters
 WHERE tenant_id=$1::uuid AND assigned_to IS NULL
 ORDER BY created_at ASC LIMIT 100`,p.TenantID)
 if err!=nil{writeError(w,500,"legal_assignment_queue_failed");return}
 defer rows.Close()
 items:=[]legalAssignmentQueueItem{}
 for rows.Next(){var v legalAssignmentQueueItem;if err:=rows.Scan(&v.ID,&v.MatterCode,&v.Status,&v.CreatedAt);err!=nil{writeError(w,500,"legal_assignment_queue_failed");return};items=append(items,v)}
 if err:=rows.Err();err!=nil{writeError(w,500,"legal_assignment_queue_failed");return}
 if err:=s.audit(r.Context(),tx,p,"list_assignment_queue","legal_matter","",p.RequestID);err!=nil{writeError(w,500,"audit_write_failed");return}
 writeJSON(w,200,map[string]any{"items":items})
}
