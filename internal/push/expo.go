// Package push sends generic updates only. A receipt means provider acceptance,
// not that the recipient saw a notification.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var address = regexp.MustCompile(`^(Expo|Exponent)PushToken\[[a-zA-Z0-9_-]{12,200}\]$`)
var unavailable = errors.New("push provider unavailable")

func key() (cipher.AEAD, error) {
	raw, e := base64.StdEncoding.DecodeString(os.Getenv("HART_PUSH_KEY"))
	if e != nil || len(raw) != 32 {
		return nil, unavailable
	}
	b, e := aes.NewCipher(raw)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func Seal(token, tenant, user string) ([]byte, error) {
	if !address.MatchString(token) {
		return nil, errors.New("invalid expo token")
	}
	k, e := key()
	if e != nil {
		return nil, e
	}
	nonce := make([]byte, k.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return nil, e
	}
	return k.Seal(nonce, nonce, []byte(token), []byte(tenant+":"+user)), nil
}

type client struct {
	http           *http.Client
	origin, access string
}
type receipt struct {
	Status, ID string
	Details    struct{ Error string }
}

func (c client) post(ctx context.Context, path string, input, out any) error {
	body, e := json.Marshal(input)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", c.origin+path, bytes.NewReader(body))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+c.access)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, e := c.http.Do(req)
	if e != nil {
		return unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(out) != nil {
		return unavailable
	}
	return nil
}
func (c client) deliver(ctx context.Context, token, ticket string) (receipt, error) {
	if ticket != "" {
		var res struct{ Data map[string]receipt }
		e := c.post(ctx, "getReceipts", map[string][]string{"ids": {ticket}}, &res)
		return res.Data[ticket], e
	}
	var res struct{ Data []receipt }
	e := c.post(ctx, "send", []map[string]any{{"to": token, "title": "HART", "body": "У кабінеті є оновлення.", "channelId": "updates", "ttl": 3600}}, &res)
	if e != nil || len(res.Data) != 1 {
		return receipt{}, unavailable
	}
	return res.Data[0], nil
}
func Run(ctx context.Context, pool *pgxpool.Pool, v authz.VerifiedContext) error {
	if os.Getenv("HART_PUSH_ENABLED") != "true" {
		return nil
	}
	token := os.Getenv("EXPO_ACCESS_TOKEN")
	if token == "" || os.Getenv("HART_PUSH_TENANT") != v.TenantID {
		return unavailable
	}
	c := client{&http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, "https://exp.host/--/api/v2/push/", token}
	return c.run(ctx, pool, v)
}
func (c client) run(ctx context.Context, pool *pgxpool.Pool, v authz.VerifiedContext) error {
	if v.Action != "check_deadlines" || v.Purpose != "case_management" {
		return authz.ErrInvalidVerifiedContext
	}
	k, e := key()
	if e != nil {
		return e
	}
	for i := 0; i < 20; i++ {
		ok, e := c.next(ctx, pool, v, k)
		if e != nil || !ok {
			return e
		}
	}
	return nil
}
func (c client) next(ctx context.Context, pool *pgxpool.Pool, v authz.VerifiedContext, k cipher.AEAD) (bool, error) {
	tx, e := authz.BeginScopedTx(ctx, pool, v)
	if e != nil {
		return false, e
	}
	defer tx.Rollback(context.Background())
	var id, phone, user, ticket string
	var sealed []byte
	var attempt int
	_, e = tx.Exec(ctx, `DELETE FROM authz.push_jobs WHERE created_at<now()-interval '24 hours' AND authz.deadline_worker()`)
	if e != nil {
		return false, e
	}
	e = tx.QueryRow(ctx, `WITH ready AS (
 SELECT j.id,p.id device,p.user_id,p.address FROM authz.push_jobs j
 JOIN authz.phones p ON p.id=j.phone AND p.tenant_id=j.tenant_id
 JOIN authz.identities i ON i.user_id=p.user_id AND i.tenant_id=p.tenant_id AND i.active
 JOIN authz.user_roles u ON u.user_id=i.user_id AND u.tenant_id=i.tenant_id
 JOIN authz.roles r ON r.id=u.role_id AND ((j.alert IS NULL AND r.code='veteran') OR (j.alert IS NOT NULL AND r.code='registration_operator'
 AND NOT EXISTS(SELECT FROM authz.user_roles extra WHERE extra.tenant_id=i.tenant_id AND extra.user_id=i.user_id AND extra.role_id<>r.id)))
 WHERE j.due<=now() AND j.result IS NULL AND j.attempts<6 AND authz.deadline_worker()
 AND j.tenant_id=authz.current_tenant_id()
 ORDER BY j.due,j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED)
 UPDATE authz.push_jobs j SET attempts=attempts+1,due=now()+interval '5 minutes'*(1<<attempts)
 FROM ready WHERE j.id=ready.id
 RETURNING j.id::text,device::text,user_id::text,address,coalesce(ticket,''),attempts`).Scan(&id, &phone, &user, &sealed, &ticket, &attempt)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, tx.Commit(ctx)
	}
	if e != nil {
		return false, e
	}
	if len(sealed) < k.NonceSize() {
		return false, unavailable
	}
	clear, e := k.Open(nil, sealed[:k.NonceSize()], sealed[k.NonceSize():], []byte(v.TenantID+":"+user))
	if e != nil {
		return false, unavailable
	}
	if e = tx.Commit(ctx); e != nil {
		return false, e
	}
	result, e := c.deliver(ctx, string(clear), ticket)
	ack, e2 := authz.BeginScopedTx(ctx, pool, v)
	if e2 != nil {
		return false, e2
	}
	defer ack.Rollback(context.Background())
	switch {
	case e == nil && result.Status == "error" && result.Details.Error == "DeviceNotRegistered":
		_, e2 = ack.Exec(ctx, "DELETE FROM authz.phones WHERE id=$1", phone)
	case e == nil && result.Status == "ok" && ticket != "":
		_, e2 = ack.Exec(ctx, "UPDATE authz.push_jobs SET result='accepted' WHERE id=$1 AND attempts=$2", id, attempt)
	case e == nil && result.Status == "ok" && result.ID != "" && ticket == "":
		_, e2 = ack.Exec(ctx, "UPDATE authz.push_jobs SET ticket=$3,attempts=0,due=now()+interval '15 minutes' WHERE id=$1 AND attempts=$2", id, attempt, result.ID)
	default:
		if attempt >= 6 || (result.Status == "error" && result.Details.Error != "MessageRateExceeded") {
			_, e2 = ack.Exec(ctx, "UPDATE authz.push_jobs SET result='failed' WHERE id=$1 AND attempts=$2", id, attempt)
		}
		e = unavailable
	}
	if e2 != nil {
		return false, e2
	}
	if e2 = ack.Commit(ctx); e2 != nil {
		return false, e2
	}
	return true, e
}
