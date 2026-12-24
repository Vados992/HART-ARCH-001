package httpapi

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// FieldKeys is built once, before accepting requests. Keys never enter SQL.
// A nil keyring is supported for synthetic fixtures only.
type FieldKeys struct {
	current string
	keys    map[string]cipher.AEAD
	index   []byte
}

var errField = errors.New("protected field unavailable")

func LoadFieldKeys(root, active, previous string) (*FieldKeys, error) {
	if !filepath.IsAbs(root) || !keyName.MatchString(active) || active == "index" {
		return nil, errField
	}
	ring := &FieldKeys{current: active, keys: map[string]cipher.AEAD{}}
	ids := []string{active}
	if previous != "" {
		ids = append(ids, strings.Split(previous, ",")...)
	}
	seen := map[[32]byte]bool{}
	for _, id := range append(ids, "index") {
		if !keyName.MatchString(id) || ring.keys[id] != nil {
			return nil, errField
		}
		b, err := os.ReadFile(filepath.Join(root, id))
		if err != nil || len(b) != 32 || seen[[32]byte(b)] || [32]byte(b) == [32]byte{} {
			return nil, errField
		}
		seen[[32]byte(b)] = true
		if id == "index" {
			ring.index = b
			continue
		}
		block, err := aes.NewCipher(b)
		clear(b)
		if err != nil {
			return nil, errField
		}
		ring.keys[id], err = cipher.NewGCM(block)
		if err != nil {
			return nil, errField
		}
	}
	return ring, nil
}
func (f *FieldKeys) digest(tenant, subject, key string, payload []byte) []byte {
	if f == nil {
		h := sha256.Sum256(payload)
		return h[:]
	}
	m := hmac.New(sha256.New, f.index)
	for _, s := range []string{"case-v1", tenant, subject, key} {
		m.Write([]byte(s))
		m.Write([]byte{0})
	}
	m.Write(payload)
	return m.Sum(nil)
}
func fieldAAD(version, tenant, id, column string) []byte {
	return []byte("hart:1:" + version + "/" + tenant + "/" + id + "/" + column)
}
func (f *FieldKeys) seal(tenant, id, column, value string) (string, error) {
	if f == nil {
		return value, nil
	}
	a := f.keys[f.current]
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", errField
	}
	blob := a.Seal(nonce, nonce, []byte(value), fieldAAD(f.current, tenant, id, column))
	return "hart:1:" + f.current + ":" + base64.RawStdEncoding.EncodeToString(blob), nil
}
func (f *FieldKeys) open(tenant, id, column, value string) (string, error) {
	if f == nil {
		return value, nil
	}
	parts := strings.SplitN(value, ":", 4)
	if len(parts) != 4 || parts[0] != "hart" || parts[1] != "1" {
		return "", errField
	}
	a := f.keys[parts[2]]
	if a == nil {
		return "", errField
	}
	blob, e := base64.RawStdEncoding.Strict().DecodeString(parts[3])
	if e != nil || len(blob) < a.NonceSize()+a.Overhead() {
		return "", errField
	}
	n := a.NonceSize()
	plain, e := a.Open(nil, blob[:n], blob[n:], fieldAAD(parts[2], tenant, id, column))
	if e != nil {
		return "", errField
	}
	return string(plain), nil
}
func (f *FieldKeys) reveal(v *caseItem) error {
	for column, target := range map[string]*string{"title": &v.Title, "description": &v.Description, "result_note": v.ResultNote} {
		if target == nil {
			continue
		}
		plain, err := f.open(v.TenantID, v.ID, column, *target)
		if err != nil {
			return err
		}
		*target = plain
	}
	return nil
}
