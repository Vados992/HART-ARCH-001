package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const documentLimit = 5 << 20

var keyName = regexp.MustCompile("^[A-Za-z0-9_-]{1,48}$")
var errBlocked = errors.New("scanner rejected attachment")

// Keys are read from a read-only secret mount. The database stores a key
// version, not the key itself. Old key versions remain necessary for restores.
func documentCipher(id string) (cipher.AEAD, error) {
	root := os.Getenv("HART_DOCUMENT_KEYS")
	if !filepath.IsAbs(root) || !keyName.MatchString(id) {
		return nil, errors.New("missing key mount or invalid version")
	}
	key, err := os.ReadFile(filepath.Join(root, id))
	if err != nil || len(key) != 32 {
		return nil, errors.New("document key unavailable")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// ClamAV INSTREAM. Only a local sidecar is permitted. No remote file transfer.
// A transport error or an unknown verdict never authorizes a write.
func scanDocument(ctx context.Context, data []byte) error {
	address := os.Getenv("HART_CLAMD_ADDR")
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("scanner not configured")
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(6 * time.Second)); err != nil {
		return err
	}
	w := bufio.NewWriter(conn)
	if _, err = w.WriteString("zINSTREAM\x00"); err != nil {
		return err
	}
	for len(data) > 0 {
		n := min(len(data), 32768)
		if err = binary.Write(w, binary.BigEndian, uint32(n)); err != nil {
			return err
		}
		if _, err = w.Write(data[:n]); err != nil {
			return err
		}
		data = data[n:]
	}
	if err = binary.Write(w, binary.BigEndian, uint32(0)); err != nil {
		return err
	}
	if err = w.Flush(); err != nil {
		return err
	}
	verdict, err := bufio.NewReader(io.LimitReader(conn, 4096)).ReadSlice(0)
	if err != nil {
		return err
	}
	if string(verdict) == "stream: OK\x00" {
		return nil
	}
	if bytes.HasSuffix(verdict, []byte(" FOUND\x00")) {
		return errBlocked
	}
	return errors.New("unexpected scanner verdict")
}

func validFile(data []byte, media string) bool {
	if http.DetectContentType(data) != media {
		return false
	}
	switch media {
	case "application/pdf":
		return bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF"))
	case "image/png":
		return bytes.HasSuffix(data, []byte("IEND\xae\x42\x60\x82"))
	case "image/jpeg":
		return bytes.HasSuffix(data, []byte{0xff, 0xd9})
	}
	return false
}

func documentAAD(tenant, caseID, id, media, key string) []byte {
	return []byte(fmt.Sprintf("hart-case-v1/%s/%s/%s/%s/%s", tenant, caseID, id, media, key))
}

func (s *Server) attach(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !p.MFA || !hasRole(p.Roles, "veteran") {
		writeError(w, 403, "verified_mfa_and_owner_required")
		return
	}
	caseID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "case_id_invalid")
		return
	}
	var exists bool
	if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT FROM public.support_cases WHERE id=$1 AND created_by=$2 AND tenant_id=$3 AND status NOT IN ('resolved','closed'))`, caseID, p.Subject, p.TenantID).Scan(&exists); err != nil {
		writeError(w, 500, "case_query_failed")
		return
	}
	if !exists {
		writeError(w, 404, "active_case_not_found")
		return
	}
	key := os.Getenv("HART_DOCUMENT_KEY_ID")
	aead, err := documentCipher(key)
	if err != nil {
		writeError(w, 503, "document_storage_unavailable")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, documentLimit))
	if err != nil {
		writeError(w, 413, "document_too_large_or_incomplete")
		return
	}
	media := r.Header.Get("Content-Type")
	if !validFile(data, media) {
		writeError(w, 415, "unsupported_document")
		return
	}
	if err = scanDocument(r.Context(), data); err != nil {
		if errors.Is(err, errBlocked) {
			writeError(w, 422, "document_blocked")
		} else {
			writeError(w, 503, "scanner_unavailable")
		}
		return
	}
	id := uuid.NewString()
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		writeError(w, 503, "encryption_unavailable")
		return
	}
	encrypted := aead.Seal(nonce, nonce, data, documentAAD(p.TenantID, caseID.String(), id, media, key))
	_, err = tx.Exec(r.Context(), `INSERT INTO public.case_documents(id,tenant_id,case_id,owner_id,media_type,size_bytes,key_id,ciphertext) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, p.TenantID, caseID, p.UserID, media, len(data), key, encrypted)
	if err != nil || s.audit(r.Context(), tx, p, "attach", "case_document", id, p.RequestID) != nil {
		writeError(w, 500, "attachment_failed")
		return
	}
	writeJSON(w, 201, map[string]string{"id": id})
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !p.MFA {
		writeError(w, 403, "verified_mfa_required")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "document_id_invalid")
		return
	}
	var caseID, media, key string
	var encrypted []byte
	err = tx.QueryRow(r.Context(), `SELECT case_id::text,media_type,key_id,ciphertext FROM public.case_documents WHERE tenant_id=$1 AND id=$2`, p.TenantID, id).Scan(&caseID, &media, &key, &encrypted)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "document_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "document_query_failed")
		return
	}
	aead, err := documentCipher(key)
	if err != nil || len(encrypted) <= aead.NonceSize() {
		writeError(w, 503, "document_storage_unavailable")
		return
	}
	n := aead.NonceSize()
	data, err := aead.Open(nil, encrypted[:n], encrypted[n:], documentAAD(p.TenantID, caseID, id.String(), media, key))
	if err != nil || s.audit(r.Context(), tx, p, "download", "case_document", id.String(), p.RequestID) != nil {
		writeError(w, 500, "download_failed")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "attachment; filename="+id.String())
	_, _ = w.Write(data)
}

func (s *Server) documents(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !p.MFA {
		writeError(w, 403, "verified_mfa_required")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "case_id_invalid")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT id::text,media_type,size_bytes,created_at FROM public.case_documents WHERE tenant_id=$1 AND case_id=$2 ORDER BY created_at DESC LIMIT 100`, p.TenantID, id)
	if err != nil {
		writeError(w, 500, "document_query_failed")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var docID, media string
		var size int
		var at time.Time
		if rows.Scan(&docID, &media, &size, &at) != nil {
			writeError(w, 500, "document_query_failed")
			return
		}
		items = append(items, map[string]any{"id": docID, "media_type": media, "size_bytes": size, "created_at": at})
	}
	if rows.Err() != nil || s.audit(r.Context(), tx, p, "list", "case_documents", id.String(), p.RequestID) != nil {
		writeError(w, 500, "document_list_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
