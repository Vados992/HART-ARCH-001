package store

import(
 "context"
 "embed"
 "fmt"
 "strings"
 "time"

 "github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context,dsn string)(*pgxpool.Pool,error){
 cfg,err:=pgxpool.ParseConfig(dsn);if err!=nil{return nil,fmt.Errorf("parse DATABASE_URL: %w",err)}
 cfg.MaxConns=15;cfg.MinConns=1;cfg.MaxConnLifetime=30*time.Minute
 pool,err:=pgxpool.NewWithConfig(ctx,cfg);if err!=nil{return nil,err}
 ping,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 if err:=pool.Ping(ping);err!=nil{pool.Close();return nil,err}
 return pool,nil
}
func Migrate(ctx context.Context,db *pgxpool.Pool)error{
 entries,err:=migrations.ReadDir("migrations");if err!=nil{return err}
 for _,e:=range entries{
  if e.IsDir()||!strings.HasSuffix(e.Name(),".sql"){continue}
  b,err:=migrations.ReadFile("migrations/"+e.Name());if err!=nil{return err}
  tx,err:=db.Begin(ctx);if err!=nil{return err}
  if _,err=tx.Exec(ctx,string(b));err!=nil{_ = tx.Rollback(ctx);return fmt.Errorf("migration %s: %w",e.Name(),err)}
  if err=tx.Commit(ctx);err!=nil{return fmt.Errorf("commit migration %s: %w",e.Name(),err)}
 }
 return nil
}
