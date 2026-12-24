package ai

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

var ErrUnsupportedServiceType = errors.New("unsupported service type")

var allowedServiceTypes = map[string]bool{
	"medical": true, "rehabilitation": true, "psychological": true, "social": true,
	"legal": true, "employment": true, "education": true, "housing": true, "benefits": true,
}

type VerifiedService struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	ServiceTypes []string `json:"service_types"`
}

func NormalizeServiceType(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "", nil
	}
	if !allowedServiceTypes[v] {
		return "", ErrUnsupportedServiceType
	}
	return v, nil
}

// FindVerifiedServices performs deterministic directory retrieval only. It does not
// rank providers, infer eligibility, make referrals, or process clinical information.
func FindVerifiedServices(ctx context.Context, tx pgx.Tx, serviceType string) ([]VerifiedService, error) {
	return Search(ctx, tx, serviceType, "")
}

func Search(ctx context.Context, tx pgx.Tx, serviceType, term string) ([]VerifiedService, error) {
	normalized, err := NormalizeServiceType(serviceType)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text,name,service_types
 FROM partners.organizations
 WHERE tenant_id=authz.current_tenant_id() AND verified_at<=now()
 AND (verified_until IS NULL OR verified_until>now())
 AND strpos(lower(name),lower($2::text))>0 AND ($1='' OR $1=ANY(service_types))
 ORDER BY name,id LIMIT 100`, normalized, strings.TrimSpace(term))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []VerifiedService{}
	for rows.Next() {
		var v VerifiedService
		if err := rows.Scan(&v.ID, &v.Name, &v.ServiceTypes); err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
