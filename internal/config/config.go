package config

import (
 "fmt"
 "os"
 "strings"
)

type Config struct {
 Environment,Port,DatabaseURL,MigrationDatabaseURL,CORSOrigin string
 IntrospectionURL,OAuthClientID,OAuthClientSecret,ExpectedIssuer,ExpectedAudience string
}

func Load()(Config,error){
 c:=Config{
  Environment:get("APP_ENV","development"),Port:get("PORT","8080"),
  DatabaseURL:strings.TrimSpace(os.Getenv("DATABASE_URL")),MigrationDatabaseURL:strings.TrimSpace(os.Getenv("MIGRATIONS_DATABASE_URL")),CORSOrigin:get("CORS_ORIGIN","http://localhost:3000"),
  IntrospectionURL:strings.TrimSpace(os.Getenv("OAUTH2_INTROSPECTION_URL")),
  OAuthClientID:strings.TrimSpace(os.Getenv("OAUTH2_CLIENT_ID")),
  OAuthClientSecret:strings.TrimSpace(os.Getenv("OAUTH2_CLIENT_SECRET")),
  ExpectedIssuer:strings.TrimSpace(os.Getenv("OAUTH2_EXPECTED_ISSUER")),
  ExpectedAudience:strings.TrimSpace(os.Getenv("OAUTH2_EXPECTED_AUDIENCE")),
 }
 if c.DatabaseURL==""{return Config{},fmt.Errorf("DATABASE_URL is required")}\n if c.Environment=="production"&&c.MigrationDatabaseURL==""{return Config{},fmt.Errorf("MIGRATIONS_DATABASE_URL is required in production")}
 if c.IntrospectionURL!=""&&(c.OAuthClientID==""||c.OAuthClientSecret==""){return Config{},fmt.Errorf("introspection URL requires client ID and secret")}
 return c,nil
}
func get(k,d string)string{if v:=strings.TrimSpace(os.Getenv(k));v!=""{return v};return d}
