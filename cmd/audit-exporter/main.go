package main

import(
 "bytes";"context";"crypto/hmac";"crypto/sha256";"encoding/hex";"encoding/json";"fmt";"log";"net/http";"os";"strings";"time"
 "github.com/jackc/pgx/v5/pgxpool"
)
type event struct{ID int64 `json:"id"`;EventID string `json:"event_id"`;Actor string `json:"actor_subject"`;Action string `json:"action"`;Resource string `json:"resource_type"`;ResourceID string `json:"resource_id"`;Purpose string `json:"purpose"`;RequestID string `json:"request_id"`;OccurredAt time.Time `json:"occurred_at"`}
func main(){
 dsn:=strings.TrimSpace(os.Getenv("DATABASE_URL"));sink:=strings.TrimSpace(os.Getenv("AUDIT_SINK_URL"));secret:=os.Getenv("AUDIT_SINK_HMAC_SECRET")
 if dsn==""||sink==""||secret==""{log.Fatal("DATABASE_URL, AUDIT_SINK_URL and AUDIT_SINK_HMAC_SECRET are required")}
 client:=&http.Client{Timeout:10*time.Second};pool,err:=pgxpool.New(context.Background(),dsn);if err!=nil{log.Fatal(err)};defer pool.Close()
 ticker:=time.NewTicker(15*time.Second);defer ticker.Stop()
 for{if err:=exportBatch(pool,client,sink,secret);err!=nil{log.Printf("audit export failed: %v",err)};<-ticker.C}
}
func exportBatch(db *pgxpool.Pool,client *http.Client,sink,secret string)error{
 ctx,cancel:=context.WithTimeout(context.Background(),12*time.Second);defer cancel()
 rows,err:=db.Query(ctx,`SELECT id,event_id::text,actor_subject,action,resource_type,resource_id,purpose,request_id,occurred_at FROM audit_outbox WHERE exported_at IS NULL ORDER BY id LIMIT 100`);if err!=nil{return err}
 events:=[]event{};for rows.Next(){var e event;if err:=rows.Scan(&e.ID,&e.EventID,&e.Actor,&e.Action,&e.Resource,&e.ResourceID,&e.Purpose,&e.RequestID,&e.OccurredAt);err!=nil{rows.Close();return err};events=append(events,e)};err=rows.Err();rows.Close();if err!=nil{return err};if len(events)==0{return nil}
 body,err:=json.Marshal(events);if err!=nil{return err};mac:=hmac.New(sha256.New,[]byte(secret));_,_=mac.Write(body)
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,sink,bytes.NewReader(body));if err!=nil{return err};req.Header.Set("Content-Type","application/json");req.Header.Set("X-HART-Signature","sha256="+hex.EncodeToString(mac.Sum(nil)))
 resp,err:=client.Do(req);if err!=nil{return err};defer resp.Body.Close();if resp.StatusCode<200||resp.StatusCode>=300{return fmt.Errorf("audit sink returned HTTP %d",resp.StatusCode)}
 tx,err:=db.Begin(ctx);if err!=nil{return err};defer tx.Rollback(ctx)
 for _,e:=range events{if _,err=tx.Exec(ctx,`UPDATE audit_outbox SET exported_at=now() WHERE id=$1 AND exported_at IS NULL`,e.ID);err!=nil{return err}}
 return tx.Commit(ctx)
}
