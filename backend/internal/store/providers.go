package store

import (
	"context"
	"fmt"
	"time"
)

// ProviderCapability is one operation-level capability row.
type ProviderCapability struct {
	Service                  string    `json:"service"`
	Operation                string    `json:"operation"`
	Implementation           string    `json:"implementation"`
	Fidelity                 string    `json:"fidelity"`
	Supported                bool      `json:"supported"`
	Limitations              []string  `json:"limitations"`
	ConfigurationRequirements []string `json:"configuration_requirements"`
	Health                   string    `json:"health"`
	UpdatedAt                time.Time `json:"updated_at"`
}

// ListProviders returns the capability registry ordered for display.
func (s *Store) ListProviders(ctx context.Context) ([]ProviderCapability, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT service, operation, implementation, fidelity, supported,
		       limitations, configuration_requirements, health, updated_at
		FROM provider_capabilities
		ORDER BY service, operation, implementation`)
	if err != nil {
		return nil, fmt.Errorf("query providers: %w", err)
	}
	defer rows.Close()

	capabilities := []ProviderCapability{}
	for rows.Next() {
		var capability ProviderCapability
		if err := rows.Scan(&capability.Service, &capability.Operation, &capability.Implementation,
			&capability.Fidelity, &capability.Supported, &capability.Limitations,
			&capability.ConfigurationRequirements, &capability.Health,
			&capability.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan provider: %w", err)
		}
		capabilities = append(capabilities, capability)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate providers: %w", err)
	}
	return capabilities, nil
}
