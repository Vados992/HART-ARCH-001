package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only institution names are public data. All approvals, identities, UUIDs
// and referrals exist solely in the disposable integration-test tenants.
func checkPublicDirectory(t *testing.T, ctx context.Context, runtime *pgxpool.Pool, verifier authz.VerifiedContext, call func(string, string, string, string) *httptest.ResponseRecorder) {
	f, err := os.Open("testdata/ua_institutions.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '\t'
	r.FieldsPerRecord = 4
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	tx, err := authz.BeginScopedTx(ctx, runtime, verifier)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	expected := map[string]map[string]string{"education": {}, "legal": {}}
	seen := map[string]bool{}
	for _, row := range rows {
		origin, ref, service, name := row[0], row[1], row[2], row[3]
		if ref == "" || name == "" || seen[name] || expected[service] == nil || map[string]string{"mva": "education", "bpd": "legal"}[origin] != service || strings.ContainsAny(name, "@+\r\n") {
			t.Fatalf("invalid public fixture %s/%s", origin, ref)
		}
		seen[name] = true
		var id string
		err = tx.QueryRow(ctx, `INSERT INTO partners.organizations(tenant_id,name,service_types) VALUES($1::uuid,$2,ARRAY[$3::text]) RETURNING id::text`, verifier.TenantID, name, service).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		expected[service][id] = name
	}
	if len(expected["education"]) != 20 || len(expected["legal"]) != 5 {
		t.Fatal("unexpected public directory sample")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T, path, token string, want map[string]string, service string) {
		t.Helper()
		res := call("GET", path+"?service_type="+service, token, "")
		var list struct {
			Items []partnerOrganization `json:"items"`
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &list) != nil || list.Items == nil || len(list.Items) != len(want) {
			t.Fatalf("%s %s: got HTTP %d, %d items, want %d", path, service, res.Code, len(list.Items), len(want))
		}
		returned := map[string]bool{}
		for _, o := range list.Items {
			if returned[o.ID] || want[o.ID] == "" || want[o.ID] != o.Name || len(o.ServiceTypes) != 1 || o.ServiceTypes[0] != service {
				t.Fatalf("%s: wrong institution or service %q", path, o.Name)
			}
			returned[o.ID] = true
		}
	}
	paths := []string{"/v1/partners/organizations", "/v1/ai/navigation"}
	for service := range expected {
		for _, path := range paths {
			check(t, path, "fixture-a", nil, service)
		}
	}
	approve, err := authz.BeginScopedTx(ctx, runtime, verifier)
	if err != nil {
		t.Fatal(err)
	}
	defer approve.Rollback(ctx)
	for _, orgs := range expected {
		for id := range orgs {
			tag, err := approve.Exec(ctx, `UPDATE partners.organizations SET verified_at=now() WHERE id=$1::uuid AND verified_at IS NULL`, id)
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("test approval failed: %v", err)
			}
		}
	}
	if err := approve.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	for id := range expected["legal"] {
		expired, err := authz.BeginScopedTx(ctx, runtime, verifier)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = expired.Exec(ctx, "UPDATE partners.organizations SET verified_until=now()-interval '1 hour' WHERE id=$1", id); err != nil {
			t.Fatal(err)
		}
		if err = expired.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			res := call("GET", path+"?service_type=legal", "fixture-a", "")
			if res.Code != 200 || strings.Contains(res.Body.String(), id) {
				t.Fatal("expired listing", path)
			}
		}
		renewed, err := authz.BeginScopedTx(ctx, runtime, verifier)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = renewed.Exec(ctx, "UPDATE partners.organizations SET verified_until=now()+interval '1 day' WHERE id=$1", id); err != nil {
			t.Fatal(err)
		}
		if err = renewed.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		break
	}
	const referrals = "/v1/partners/referrals"
	for service, orgs := range expected {
		for _, path := range paths {
			check(t, path, "fixture-a", orgs, service)
			check(t, path, "fixture-b", nil, service)
		}
		for id, name := range orgs {
			payload, err := json.Marshal(partnerReferralInput{OrganizationID: id, ServiceType: service, ConsentVersion: partnerReferralConsentVersion, Accepted: true})
			if err != nil {
				t.Fatal(err)
			}
			if other := call("POST", referrals, "fixture-b", string(payload)); other.Code != 404 {
				t.Fatalf("foreign reference: %d", other.Code)
			}
			res := call("POST", referrals, "fixture-a", string(payload))
			var record struct {
				Referral partnerReferral `json:"referral"`
				Delivery *bool           `json:"external_delivery"`
			}
			if res.Code != 201 || json.Unmarshal(res.Body.Bytes(), &record) != nil || record.Delivery == nil || *record.Delivery || record.Referral.OrganizationName != name || record.Referral.OrganizationID != id || record.Referral.ServiceType != service || record.Referral.Status != "submitted" {
				t.Fatalf("internal referral mismatch for %s: %d", name, res.Code)
			}
			withdraw := call("PATCH", referrals+"/"+record.Referral.ID, "fixture-a", `{"status":"withdrawn"}`)
			if withdraw.Code != 200 || !strings.Contains(withdraw.Body.String(), `"status":"withdrawn"`) {
				t.Fatalf("withdrawal: %d", withdraw.Code)
			}
		}
		t.Logf("%s: %d names matched in both directories, internal referrals created and withdrawn, cross-tenant references refused", service, len(orgs))
	}

	// Opt in on a disposable database. Mix both tenants over the same pool.
	if os.Getenv("HART_TEST_DIRECTORY_LOAD") == "1" {
		start := time.Now()
		t.Run("MixedReads", func(t *testing.T) {
			for worker := 0; worker < 8; worker++ {
				t.Run(fmt.Sprintf("reader-%d", worker), func(t *testing.T) {
					t.Parallel()
					for i := 0; i < 125; i++ {
						combination := (worker + i) % 8
						service := []string{"education", "legal"}[combination/4]
						token, want := "fixture-a", expected[service]
						if combination%2 == 1 {
							token, want = "fixture-b", nil
						}
						check(t, paths[(combination/2)%2], token, want, service)
					}
				})
			}
		})
		t.Logf("mixed directory reads: 8 workers x 125 requests, elapsed %s", time.Since(start))
	}
}
