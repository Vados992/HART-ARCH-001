package store

import (
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresMigrationsAndTransactionLocalContext(t *testing.T) {
 dsn:=os.Getenv("HART_TEST_DATABASE_URL")
 if dsn=="" { t.Skip("HART_TEST_DATABASE_URL is not configured") }
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 pool,err:=pgxpool.New(ctx,dsn);if err!=nil{t.Fatal(err)};defer pool.Close()
 if err:=pool.Ping(ctx);err!=nil{t.Fatal(err)}
 if err:=Migrate(ctx,pool);err!=nil{t.Fatalf("first migration pass: %v",err)}
 if err:=Migrate(ctx,pool);err!=nil{t.Fatalf("second migration pass must be idempotent: %v",err)}
 var count int
 if err:=pool.QueryRow(ctx,`SELECT count(*) FROM public.hart_schema_migrations`).Scan(&count);err!=nil{t.Fatal(err)}
 if count<4{t.Fatalf("expected at least four recorded migrations, got %d",count)}

 conn,err:=pool.Acquire(ctx);if err!=nil{t.Fatal(err)};defer conn.Release()
 tx,err:=conn.Begin(ctx);if err!=nil{t.Fatal(err)}
 if _,err=tx.Exec(ctx,`SELECT set_config('app.user_id',$1,true),set_config('app.tenant_id',$2,true),set_config('app.purpose',$3,true)`,
  "00000000-0000-4000-8000-000000000001","00000000-0000-4000-8000-000000000002","self_access");err!=nil{t.Fatal(err)}
 var user,tenant,purpose string
 if err=tx.QueryRow(ctx,`SELECT current_setting('app.user_id'),current_setting('app.tenant_id'),current_setting('app.purpose')`).Scan(&user,&tenant,&purpose);err!=nil{t.Fatal(err)}
 if user!="00000000-0000-4000-8000-000000000001"||tenant!="00000000-0000-4000-8000-000000000002"||purpose!="self_access"{t.Fatalf("unexpected scoped settings: %q %q %q",user,tenant,purpose)}
 if err=tx.Commit(ctx);err!=nil{t.Fatal(err)}
 var reset string
 if err=conn.QueryRow(ctx,`SELECT coalesce(current_setting('app.user_id',true),'')`).Scan(&reset);err!=nil{t.Fatal(err)}
 if reset!=""{t.Fatalf("transaction-local identity leaked across pooled connection: %q",reset)}
}
