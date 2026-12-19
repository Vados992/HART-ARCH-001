package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Synthetic INSTREAM peer verifies framing. It does not evaluate detection quality.
func scanFixture(t *testing.T, data []byte, response string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HART_CLAMD_ADDR", l.Addr().String())
	t.Cleanup(func() { l.Close() })
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		prefix := make([]byte, 10)
		if _, err = io.ReadFull(c, prefix); err != nil || string(prefix) != "zINSTREAM\x00" {
			return
		}
		var body bytes.Buffer
		for {
			var n uint32
			if binary.Read(c, binary.BigEndian, &n) != nil || n > 32768 {
				return
			}
			if n == 0 {
				break
			}
			if _, err := io.CopyN(&body, c, int64(n)); err != nil {
				return
			}
		}
		if bytes.Equal(body.Bytes(), data) {
			io.WriteString(c, response+"\x00")
		}
	}()
}

func verifyDocuments(t *testing.T, h http.Handler, caseID string) {
	data := []byte("%PDF-1.4\n% synthetic test fixture\n%%EOF")
	root := t.TempDir()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "k1"), key, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HART_DOCUMENT_KEYS", root)
	t.Setenv("HART_DOCUMENT_KEY_ID", "k1")
	t.Setenv("HART_CLAMD_ADDR", "")
	call := func(method, path, token string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/pdf")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	path := "/v1/cases/" + caseID + "/documents"
	call("POST", path, "fixture-no-mfa", 403)
	call("POST", path, "fixture-a", 503)
	scanFixture(t, data, "stream: TEST FOUND")
	call("POST", path, "fixture-a", 422)
	scanFixture(t, data, "stream: OK")
	var v struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(call("POST", path, "fixture-a", 201), &v); err != nil || v.ID == "" {
		t.Fatal("missing id")
	}
	if !bytes.Contains(call("GET", path, "fixture-a", 200), []byte(v.ID)) {
		t.Fatal("missing attachment")
	}
	doc := "/v1/documents/" + v.ID
	call("GET", doc, "fixture-no-mfa", 403)
	call("GET", doc, "fixture-b", 404)
	call("GET", doc, "fixture-coord", 404)
	if !bytes.Equal(call("GET", doc, "fixture-a", 200), data) {
		t.Fatal("content mismatch")
	}
	t.Setenv("HART_DOCUMENT_KEY_ID", "k2")
	if !bytes.Equal(call("GET", doc, "fixture-a", 200), data) {
		t.Fatal("old version inaccessible")
	}
}
