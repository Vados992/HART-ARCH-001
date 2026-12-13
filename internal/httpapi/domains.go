package httpapi

import(
 "encoding/json";"net/http";"strings";"time"
 "github.com/google/uuid"
 "github.com/jackc/pgx/v5"
 "github.com/Vados992/HART-ARCH-001/internal/security"
)
var moduleNames=map[string]bool{"profile":true,"recovery":true,"social":true,"legal":true,"work":true,"partners":true,"ai":true,"analytics":true}
type domainInput struct{OwnerSubject string `json:"owner_subject"`;Type string `json:"record_type"`;Payload json.RawMessage `json:"payload"`}
type domainItem struct{ID string `json:"id"`;Module string `json:"module"`;Owner string `json:"owner_subject"`;Type string `json:"record_type"`;Payload json.RawMessage `json:"payload"`;CreatedAt time.Time `json:"created_at"`}
func(s *Server)registerDomainRoutes(m *http.ServeMux){
 m.Handle("GET /v1/{domain}",s.protect(http.HandlerFunc(s.domainList)))
 m.Handle("POST /v1/{domain}",s.protect(http.HandlerFunc(s.domainCreate)))
 m.Handle("GET /v1/medical",s.protect(http.HandlerFunc(s.medicalList)));m.Handle("POST /v1/medical",s.protect(http.HandlerFunc(s.medicalCreate)))
 m.Handle("GET /v1/psychological",s.protect(http.HandlerFunc(s.psychList)));m.Handle("POST /v1/psychological",s.protect(http.HandlerFunc(s.psychCreate)))
 m.Handle("POST /v1/ai/triage",s.protect(http.HandlerFunc(s.aiTriage)))
 m.Handle("GET /v1/analytics/summary",s.protect(http.HandlerFunc(s.analyticsSummary)))
}
func(s *Server)beginScoped(r *http.Request,purpose string)(pgx.Tx,[]string,error){
 p:=getP(r);tx,e:=s.db.Begin(r.Context());if e!=nil{return nil,nil,e}
 rows,e:=tx.Query(r.Context(),`SELECT role FROM hart_user_roles WHERE subject=$1 ORDER BY role`,p.Subject);if e!=nil{_ = tx.Rollback(r.Context());return nil,nil,e}
 roles:=[]string{};for rows.Next(){var role string;if e:=rows.Scan(&role);e!=nil{rows.Close();_ = tx.Rollback(r.Context());return nil,nil,e};roles=append(roles,role)}
 e=rows.Err();rows.Close();if e!=nil{_ = tx.Rollback(r.Context());return nil,nil,e}
 roleText:=","+strings.Join(roles,",")+","
 _,e=tx.Exec(r.Context(),`SELECT set_config('app.subject',$1,true),set_config('app.roles',$2,true),set_config('app.purpose',$3,true)`,p.Subject,roleText,purpose)
 if e!=nil{_ = tx.Rollback(r.Context());return nil,nil,e};return tx,roles,nil
}
func(s *Server)domainList(w http.ResponseWriter,r *http.Request){
 module:=r.PathValue("domain");if !moduleNames[module]{writeError(w,404,"unknown_module");return}
 tx,_,e:=s.beginScoped(r,"support");if e!=nil{writeError(w,500,"authorization_context_failed");return};defer tx.Rollback(r.Context())
 rows,e:=tx.Query(r.Context(),`SELECT id::text,module,owner_subject,record_type,payload,created_at FROM module_records WHERE module=$1 ORDER BY created_at DESC LIMIT 200`,module);if e!=nil{writeError(w,500,"module_query_failed");return};defer rows.Close()
 items:=[]domainItem{};for rows.Next(){var v domainItem;if e:=rows.Scan(&v.ID,&v.Module,&v.Owner,&v.Type,&v.Payload,&v.CreatedAt);e!=nil{writeError(w,500,"module_scan_failed");return};items=append(items,v)}
 if e=rows.Err();e!=nil{writeError(w,500,"module_query_failed");return};if e=tx.Commit(r.Context());e!=nil{writeError(w,500,"transaction_failed");return};writeJSON(w,200,map[string]any{"items":items})
}
func(s *Server)domainCreate(w http.ResponseWriter,r *http.Request){
 module:=r.PathValue("domain");if !moduleNames[module]{writeError(w,404,"unknown_module");return}
 p:=getP(r);r.Body=http.MaxBytesReader(w,r.Body,40<<10);var in domainInput;d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if e:=d.Decode(&in);e!=nil{writeError(w,400,"invalid_json");return};if len(in.Payload)==0||!json.Valid(in.Payload)||len(in.Payload)>32768||len(in.Type)<2||len(in.Type)>80{writeError(w,400,"validation_failed");return}
 owner:=strings.TrimSpace(in.OwnerSubject);if owner==""{owner=p.Subject}
 tx,roles,e:=s.beginScoped(r,"support");if e!=nil{writeError(w,500,"authorization_context_failed");return};defer tx.Rollback(r.Context())
 if owner!=p.Subject&&!hasRole(roles,"admin"){writeError(w,403,"cannot_create_for_other_veteran");return}
 if _,e=tx.Exec(r.Context(),`INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT DO NOTHING`,owner);e!=nil{writeError(w,500,"owner_initialization_failed");return}
 id:=uuid.New();var out domainItem
 e=tx.QueryRow(r.Context(),`INSERT INTO module_records(id,module,owner_subject,record_type,payload,created_by) VALUES($1,$2,$3,$4,$5,$6) RETURNING id::text,module,owner_subject,record_type,payload,created_at`,id,module,owner,in.Type,in.Payload,p.Subject).Scan(&out.ID,&out.Module,&out.Owner,&out.Type,&out.Payload,&out.CreatedAt)
 if e!=nil{writeError(w,403,"module_write_denied");return};if e=tx.Commit(r.Context());e!=nil{writeError(w,500,"transaction_failed");return};writeJSON(w,201,out)
}
type sensitiveInput struct{VeteranSubject string `json:"veteran_subject"`;RecordType string `json:"record_type"`;Content string `json:"content"`}
type sensitiveItem struct{ID string `json:"id"`;Veteran string `json:"veteran_subject"`;RecordType string `json:"record_type"`;Content string `json:"content"`;CreatedAt time.Time `json:"created_at"`}
func(s *Server)sensitiveCreate(w http.ResponseWriter,r *http.Request,kind,role string){
 p:=getP(r);tx,roles,e:=s.beginScoped(r,"treatment");if e!=nil{writeError(w,500,"authorization_context_failed");return};defer tx.Rollback(r.Context())
 if !hasRole(roles,role){writeError(w,403,"clinical_role_required");return}
 r.Body=http.MaxBytesReader(w,r.Body,64<<10);var in sensitiveInput;d:=json.NewDecoder(r.Body);d.DisallowUnknownFields();if e=d.Decode(&in);e!=nil{writeError(w,400,"invalid_json");return}
 in.VeteranSubject=strings.TrimSpace(in.VeteranSubject);in.RecordType=strings.TrimSpace(in.RecordType)
 if in.VeteranSubject==""||len(in.RecordType)<2||len(in.RecordType)>80||strings.TrimSpace(in.Content)==""||len(in.Content)>48000{writeError(w,400,"validation_failed");return}
 if _,e=tx.Exec(r.Context(),`INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT DO NOTHING`,in.VeteranSubject);e!=nil{writeError(w,500,"veteran_initialization_failed");return}
 domain:=kind;var exists bool;e=tx.QueryRow(r.Context(),`SELECT EXISTS(SELECT 1 FROM care_assignments WHERE veteran_subject=$1 AND staff_subject=$2 AND domain=$3 AND active=true)`,in.VeteranSubject,p.Subject,domain).Scan(&exists)
 if e!=nil||!exists{writeError(w,403,"active_care_assignment_required");return}
 box,e:=security.NewFromEnv();if e!=nil{writeError(w,503,"data_encryption_not_configured");return};cipherText,nonce,e:=box.Encrypt([]byte(in.Content));if e!=nil{writeError(w,500,"encryption_failed");return}
 id:=uuid.New();table:="medical_records";if kind=="psychological"{table="psychological_records"}
 q:="INSERT INTO "+table+"(id,veteran_subject,clinician_subject,record_type,ciphertext,nonce,key_version) VALUES($1,$2,$3,$4,$5,$6,'v1')"
 if _,e=tx.Exec(r.Context(),q,id,in.VeteranSubject,p.Subject,in.RecordType,cipherText,nonce);e!=nil{writeError(w,403,"sensitive_record_write_denied");return}
 _,e=tx.Exec(r.Context(),`INSERT INTO audit_events(actor_subject,action,resource_type,resource_id,request_id) VALUES($1,'create',$2,$3,$4)`,p.Subject,kind,id,r.Header.Get("X-Request-ID"));if e!=nil{writeError(w,500,"audit_write_failed");return}
 _,e=tx.Exec(r.Context(),`INSERT INTO audit_outbox(event_id,actor_subject,action,resource_type,resource_id,purpose,request_id) VALUES($1,$2,'create',$3,$4,'treatment',$5)`,uuid.New(),p.Subject,kind,id,r.Header.Get("X-Request-ID"));if e!=nil{writeError(w,500,"audit_outbox_failed");return}
 if e=tx.Commit(r.Context());e!=nil{writeError(w,500,"transaction_failed");return};writeJSON(w,201,map[string]string{"id":id.String(),"status":"encrypted_and_stored","domain":kind})
}
func(s *Server)medicalCreate(w http.ResponseWriter,r *http.Request){s.sensitiveCreate(w,r,"medical","medical_worker")}
func(s *Server)psychCreate(w http.ResponseWriter,r *http.Request){s.sensitiveCreate(w,r,"psychological","psychologist")}
func(s *Server)sensitiveList(w http.ResponseWriter,r *http.Request,kind string){
 p:=getP(r);tx,_,e:=s.beginScoped(r,"treatment");if e!=nil{writeError(w,500,"authorization_context_failed");return};defer tx.Rollback(r.Context())
 table:="medical_records";if kind=="psychological"{table="psychological_records"}
 q:="SELECT id::text,veteran_subject,record_type,ciphertext,nonce,created_at FROM "+table+" ORDER BY created_at DESC LIMIT 100"
 rows,e:=tx.Query(r.Context(),q);if e!=nil{writeError(w,403,"sensitive_record_access_denied");return}
 box,e:=security.NewFromEnv();if e!=nil{rows.Close();writeError(w,503,"data_encryption_not_configured");return}
 items:=[]sensitiveItem{};for rows.Next(){var v sensitiveItem;var ciphertext,nonce []byte;if e:=rows.Scan(&v.ID,&v.Veteran,&v.RecordType,&ciphertext,&nonce,&v.CreatedAt);e!=nil{rows.Close();writeError(w,500,"sensitive_record_scan_failed");return};plain,e:=box.Decrypt(ciphertext,nonce);if e!=nil{rows.Close();writeError(w,500,"decryption_failed");return};v.Content=string(plain);items=append(items,v)}
 e=rows.Err();rows.Close();if e!=nil{writeError(w,500,"sensitive_record_query_failed");return}
 _,e=tx.Exec(r.Context(),`INSERT INTO audit_events(actor_subject,action,resource_type,request_id) VALUES($1,'read',$2,$3)`,p.Subject,kind,r.Header.Get("X-Request-ID"));if e!=nil{writeError(w,500,"audit_write_failed");return}
 _,e=tx.Exec(r.Context(),`INSERT INTO audit_outbox(event_id,actor_subject,action,resource_type,purpose,request_id) VALUES($1,$2,'read',$3,'treatment',$4)`,uuid.New(),p.Subject,kind,r.Header.Get("X-Request-ID"));if e!=nil{writeError(w,500,"audit_outbox_failed");return}
 if e=tx.Commit(r.Context());e!=nil{writeError(w,500,"transaction_failed");return};writeJSON(w,200,map[string]any{"items":items})
}
func(s *Server)medicalList(w http.ResponseWriter,r *http.Request){s.sensitiveList(w,r,"medical")}
func(s *Server)psychList(w http.ResponseWriter,r *http.Request){s.sensitiveList(w,r,"psychological")}
type triageInput struct{Text string `json:"text"`}
func(s *Server)aiTriage(w http.ResponseWriter,r *http.Request){
 r.Body=http.MaxBytesReader(w,r.Body,8<<10);var in triageInput;if e:=json.NewDecoder(r.Body).Decode(&in);e!=nil{writeError(w,400,"invalid_json");return};v:=strings.ToLower(strings.TrimSpace(in.Text));if v==""||len(v)>6000{writeError(w,400,"validation_failed");return}
 category:="navigation";if strings.Contains(v,"робот")||strings.Contains(v,"працев")||strings.Contains(v,"робота"){category="work"}else if strings.Contains(v,"юрист")||strings.Contains(v,"суд")||strings.Contains(v,"документ"){category="legal"}else if strings.Contains(v,"житл")||strings.Contains(v,"виплат")||strings.Contains(v,"соціал"){category="social"}else if strings.Contains(v,"реабіл")||strings.Contains(v,"віднов"){category="recovery"}
 writeJSON(w,200,map[string]any{"suggested_module":category,"method":"deterministic_rules_v1","disclaimer":"Це навігаційна підказка, не медична, психологічна чи юридична оцінка. Рішення приймає відповідний фахівець."})
}
func(s *Server)analyticsSummary(w http.ResponseWriter,r *http.Request){
 tx,roles,e:=s.beginScoped(r,"analytics");if e!=nil{writeError(w,500,"authorization_context_failed");return};defer tx.Rollback(r.Context());if !hasRole(roles,"admin","auditor"){writeError(w,403,"analytics_role_required");return}
 var cases,profiles int64;if e=tx.QueryRow(r.Context(),`SELECT count(*) FROM support_cases`).Scan(&cases);e!=nil{writeError(w,500,"analytics_query_failed");return};if e=tx.QueryRow(r.Context(),`SELECT count(*) FROM veteran_profiles`).Scan(&profiles);e!=nil{writeError(w,500,"analytics_query_failed");return}
 if e=tx.Commit(r.Context());e!=nil{writeError(w,500,"transaction_failed");return};writeJSON(w,200,map[string]int64{"cases":cases,"veteran_profiles":profiles})
}
