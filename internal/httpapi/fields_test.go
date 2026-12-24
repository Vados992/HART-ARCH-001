package httpapi

import (
	"crypto/rand"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func keyDirectory(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, id := range []string{"v1", "v2", "index"} {
		b := make([]byte, 32)
		if _, e := rand.Read(b); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(root, id), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	return root
}
func testKeys(t *testing.T) *FieldKeys {
	t.Helper()
	k, e := LoadFieldKeys(keyDirectory(t), "v1", "")
	if e != nil {
		t.Fatal(e)
	}
	return k
}
func TestFieldBindingAndRotation(t *testing.T) {
	dir := keyDirectory(t)
	old, e := LoadFieldKeys(dir, "v1", "")
	if e != nil {
		t.Fatal(e)
	}
	ring, e := LoadFieldKeys(dir, "v2", "v1")
	if e != nil {
		t.Fatal(e)
	}
	value := "Синтетичний запис"
	msg, e := old.seal("org", "row", "title", value)
	if e != nil || strings.Contains(msg, value) {
		t.Fatal("seal")
	}
	again, e := old.seal("org", "row", "title", value)
	if e != nil || msg == again {
		t.Fatal("nonce reuse")
	}
	if got, e := ring.open("org", "row", "title", msg); e != nil || got != value {
		t.Fatal("rotation")
	}
	for _, arg := range [][4]string{{"other", "row", "title", msg}, {"org", "other", "title", msg}, {"org", "row", "note", msg}, {"org", "row", "title", value}, {"org", "row", "title", msg[:len(msg)-3]}, {"org", "row", "title", strings.Replace(msg, "v1", "v2", 1)}} {
		if got, e := ring.open(arg[0], arg[1], arg[2], arg[3]); e == nil || got != "" {
			t.Fatal("unbound plaintext")
		}
	}
	if _, e := testKeys(t).open("org", "row", "title", msg); e == nil {
		t.Fatal("wrong key")
	}
	for _, id := range []string{"index", "../v1", "missing", ""} {
		if _, e := LoadFieldKeys(dir, id, ""); e == nil {
			t.Fatal("invalid key selection")
		}
	}
}
func TestRejectAmbiguousCredentialsAndOrigin(t *testing.T) {
	h := New(nil, nil, connectors.Registry{}, nil, "https://portal.example")
	for _, test := range []struct {
		origin string
		code   int
	}{{"https://other.invalid", 403}, {"https://portal.example", 401}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		r.Header.Set("Origin", test.origin)
		r.Header.Add("Authorization", "Bearer first")
		r.Header.Add("Authorization", "Bearer second")
		h.ServeHTTP(w, r)
		if w.Code != test.code || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || w.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal(w.Code)
		}
	}
}
