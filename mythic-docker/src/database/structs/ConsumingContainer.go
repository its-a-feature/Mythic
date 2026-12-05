package databaseStructs

import (
	"time"

	authz "github.com/its-a-feature/Mythic/authorization"
)

type ConsumingContainer struct {
	ID               int             `db:"id" json:"id" toml:"id" yaml:"id"`
	Name             string          `db:"name" json:"name" toml:"name" yaml:"name"`
	Description      string          `db:"description" json:"description" toml:"description" yaml:"description"`
	Type             string          `db:"type" json:"type" toml:"type" yaml:"type"`
	Subscriptions    MythicJSONArray `db:"subscriptions" json:"subscriptions" toml:"subscriptions" yaml:"subscriptions"`
	Deleted          bool            `db:"deleted" json:"deleted" toml:"deleted" yaml:"deleted"`
	ContainerRunning bool            `db:"container_running" json:"container_running" toml:"container_running" yaml:"container_running"`
	UpdatedAt        time.Time       `db:"updated_at" json:"updated_at"`
	CreatedAt        time.Time       `db:"created_at" json:"created_at"`
	SemVer           string          `json:"semver" toml:"semver" yaml:"semver"`

	CryptoCapabilities MythicJSONText `db:"crypto_capabilities" json:"crypto_capabilities" toml:"crypto_capabilities" yaml:"crypto_capabilities"`
}

// AuthorizationPolicy keeps consuming_container permissions beside its database model.
func (ConsumingContainer) AuthorizationPolicy() authz.ResourcePolicy {
	return authz.ResourcePolicy{
		Table: authz.TableRef{Schema: "public", Name: "consuming_container"},
		Read:  authz.Rule{Public: true},
		Write: authz.Rule{Permission: authz.SCOPE_MYTHIC_WRITE},
	}
}
