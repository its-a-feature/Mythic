package databaseStructs

import (
	"database/sql"

	authz "github.com/its-a-feature/Mythic/authorization"
)

type C2profileparametersinstance struct {
	ID                    int                 `db:"id"`
	C2ProfileParametersID int                 `db:"c2_profile_parameters_id"`
	C2ProfileParameter    C2profileparameters `db:"c2profileparameters"`
	C2ProfileID           int                 `db:"c2_profile_id"`
	C2Profile             C2profile           `db:"c2profile"`
	Value                 string              `db:"value"`
	EncKey                *[]byte             `db:"enc_key"`
	DecKey                *[]byte             `db:"dec_key"`
	Count                 int                 `db:"count"`
	PayloadID             sql.NullInt64       `db:"payload_id"`
	InstanceName          sql.NullString      `db:"instance_name"`
	OperationID           sql.NullInt64       `db:"operation_id"`
	CallbackID            sql.NullInt64       `db:"callback_id"`

	CryptoProviderBindingID sql.NullString `db:"crypto_provider_binding_id"`
}

// AuthorizationPolicy keeps c2profileparametersinstance permissions beside its database model.
func (C2profileparametersinstance) AuthorizationPolicy() authz.ResourcePolicy {
	return authz.ResourcePolicy{
		Table: authz.TableRef{Schema: "public", Name: "c2profileparametersinstance"},
		OperationPaths: [][]string{
			{"operation_id"},
			{"payload", "operation_id"},
			{"callback", "operation_id"},
		},
		Read:  authz.Rule{Permission: authz.SCOPE_PAYLOAD_READ},
		Write: authz.Rule{Permission: authz.SCOPE_PAYLOAD_WRITE},
		Relationships: []authz.RelationshipBinding{
			{Name: "c2profileparameter", Target: C2profileparameters{}},
			{Name: "callback", Target: Callback{}},
			{Name: "operation", Target: Operation{}},
			{Name: "payload", Target: Payload{}},
		},
	}
}
