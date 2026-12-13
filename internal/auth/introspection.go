package auth

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "net/url"
 "strings"
 "time"

 "github.com/Vados992/HART-ARCH-001/internal/config"
)

var ErrUnavailable=errors.New("OAuth 2.0 introspection is not configured")
var ErrUnauthorized=errors.New("invalid or inactive access token")

type Principal struct{Subject string;Scopes []string}
type Introspector struct{endpoint,clientID,clientSecret,issuer,audience string;client *http.Client}
func NewIntrospector(c config.Config,client *http.Client)*Introspector{return &Introspector{c.IntrospectionURL,c.OAuthClientID,c.OAuthClientSecret,c.ExpectedIssuer,c.ExpectedAudience,client}}

type response struct{
 Active bool `json:"active"`
 Sub string `json:"sub"`
 Iss string `json:"iss"`
 Aud any `json:"aud"`
 Scope string `json:"scope"`
 Exp int64 `json:"exp"`
}

func(i *Introspector)Verify(ctx context.Context,token string)(Principal,error){
 if i.endpoint==""{return Principal{},ErrUnavailable}
 form:=url.Values{"token":{token},"token_type_hint":{"access_token"}}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,i.endpoint,strings.NewReader(form.Encode()));if err!=nil{return Principal{},err}
 req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.SetBasicAuth(i.clientID,i.clientSecret)
 resp,err:=i.client.Do(req);if err!=nil{return Principal{},err};defer resp.Body.Close()
 if resp.StatusCode==http.StatusTooManyRequests||resp.StatusCode>=500{return Principal{},ErrUnavailable}\n if resp.StatusCode!=http.StatusOK{return Principal{},ErrUnauthorized}
 var body response
 if err:=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&body);err!=nil{return Principal{},ErrUnauthorized}
 if !body.Active||strings.TrimSpace(body.Sub)==""||(body.Exp>0&&time.Now().Unix()>=body.Exp){return Principal{},ErrUnauthorized}
 if i.issuer!=""&&body.Iss!=i.issuer{return Principal{},ErrUnauthorized}
 if i.audience!=""&&!containsAudience(body.Aud,i.audience){return Principal{},ErrUnauthorized}
 return Principal{Subject:body.Sub,Scopes:strings.Fields(body.Scope)},nil
}
func containsAudience(v any,want string)bool{
 switch a:=v.(type){case string:return a==want;case []any:for _,x:=range a{if s,ok:=x.(string);ok&&s==want{return true}}}
 return false
}
