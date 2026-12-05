package webcontroller

import (
	"strings"
	"unicode"

	"github.com/its-a-feature/Mythic/rabbitmq"
	"github.com/jmoiron/sqlx"
)

const callbackConfigProviderImportError = "configurations containing provider-managed cryptography require a new authenticated session; configuration import cannot restore provider state"

// callbackConfigUsesCryptoProvider finds a provider selection in an exported
// callback configuration. A provider callback copies its payload's selection,
// and a callback that uses built-in crypto can still come from a payload with
// provider-backed routes or build parameters, so every section is inspected.
// The importer stores a plain string, or a dictionary's value, as the
// parameter's value whatever its shape, so every top-level value is checked.
func callbackConfigUsesCryptoProvider(config ExportCallbackConfiguration) bool {
	for _, profiles := range [][]rabbitmq.PayloadConfigurationC2Profile{config.CallbackC2, config.PayloadC2} {
		for _, profile := range profiles {
			for _, parameter := range profile.Parameters {
				if looksLikeProviderSelection(parameter) {
					return true
				}
			}
		}
	}
	for _, parameter := range config.PayloadBuild {
		if looksLikeProviderSelection(parameter.Value) {
			return true
		}
	}
	return false
}

// looksLikeProviderSelection reports whether a parameter value, or a
// dictionary's "value", names a provider selection. Case, whitespace and
// invisible format characters are ignored, so a hand-edited configuration
// cannot disguise one.
func looksLikeProviderSelection(value interface{}) bool {
	if parameter, ok := value.(map[string]interface{}); ok {
		value = parameter["value"]
	}
	text, ok := value.(string)
	if !ok {
		return false
	}
	normalized := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
	return strings.HasPrefix(normalized, "provider:")
}

// payloadUsesCryptoProvider reports whether the payload an imported
// configuration names already exists with a provider route or provider build
// parameter. The importer attaches the imported callback to that payload by
// UUID alone, so its own parameters decide, not the configuration's.
func payloadUsesCryptoProvider(db *sqlx.DB, payloadUUID string) (bool, error) {
	var uses bool
	err := db.Get(&uses, `SELECT EXISTS (SELECT 1 FROM payload p WHERE p.uuid=$1 AND (
		EXISTS (SELECT 1 FROM c2profileparametersinstance i
			LEFT JOIN c2profileparameters d ON d.id=i.c2_profile_parameters_id
			WHERE i.payload_id=p.id AND (i.crypto_provider_binding_id IS NOT NULL OR (d.crypto_type AND i.value LIKE 'provider:%')))
		OR EXISTS (SELECT 1 FROM buildparameterinstance i
			LEFT JOIN buildparameter d ON d.id=i.build_parameter_id
			WHERE i.payload_id=p.id AND (i.crypto_provider_binding_id IS NOT NULL OR (d.crypto_type AND i.value LIKE 'provider:%')))))`,
		payloadUUID)
	return uses, err
}
