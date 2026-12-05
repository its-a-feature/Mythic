package rabbitmq

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	mythicCrypto "github.com/its-a-feature/Mythic/crypto"
	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
)

func supportedCryptoSchemesForSync(payloadType PayloadType) (databaseStructs.MythicJSONArray, error) {
	if err := provider.ValidateSupportedSchemes(payloadType.SupportedCryptoSchemes); err != nil {
		return nil, err
	}
	schemes := payloadType.SupportedCryptoSchemes
	if schemes == nil {
		schemes = []string{}
	}
	encoded, err := json.Marshal(schemes)
	return databaseStructs.MythicJSONArray(encoded), err
}

func cryptoCapabilitiesForSync(definition ConsumingContainerDefinition) (databaseStructs.MythicJSONText, error) {
	if definition.Type != CONSUMING_SERVICES_TYPE_CRYPTO {
		if definition.CryptoCapabilities != nil {
			return nil, errors.New("only crypto services may advertise crypto capabilities")
		}
		return databaseStructs.MythicJSONText("{}"), nil
	}
	if definition.CryptoCapabilities == nil {
		return nil, errors.New("crypto services must advertise crypto capabilities")
	}
	if err := definition.CryptoCapabilities.Validate(); err != nil {
		return nil, fmt.Errorf("invalid crypto capabilities: %w", err)
	}
	encoded, err := json.Marshal(definition.CryptoCapabilities)
	return databaseStructs.MythicJSONText(encoded), err
}

func validatePayloadCryptoScheme(payloadType databaseStructs.Payloadtype, value string) error {
	_, scheme, external, err := provider.ParseSelection(value)
	if err != nil || !external {
		return err
	}
	var supported []string
	if len(payloadType.SupportedCryptoSchemes) > 0 {
		if err := json.Unmarshal(payloadType.SupportedCryptoSchemes, &supported); err != nil {
			return fmt.Errorf("invalid supported_crypto_schemes for payload type %q", payloadType.Name)
		}
	}
	if err := provider.ValidateSupportedSchemes(supported); err != nil {
		return fmt.Errorf("invalid supported_crypto_schemes for payload type %q: %w", payloadType.Name, err)
	}
	if !slices.Contains(supported, scheme) {
		return fmt.Errorf("crypto scheme %q is not supported by payload type %q", scheme, payloadType.Name)
	}
	return nil
}

// cryptoKeysForPayloadParameter replaces built-in key generation while payload
// parameters are associated. A provider selection is only checked for payload
// compatibility here; its profile is prepared by finalizeCryptoProviderSelections
// once the payload's complete crypto selection is known to be unambiguous, so a
// rejected build never creates provider state.
func cryptoKeysForPayloadParameter(payloadType databaseStructs.Payloadtype, value string) (mythicCrypto.CryptoKeys, error) {
	if err := validatePayloadCryptoScheme(payloadType, value); err != nil {
		return mythicCrypto.CryptoKeys{}, err
	}
	if _, _, external, err := provider.ParseSelection(value); err != nil {
		return mythicCrypto.CryptoKeys{}, err
	} else if external {
		return mythicCrypto.CryptoKeys{Value: value}, nil
	}
	return mythicCrypto.GenerateKeysForPayload(value)
}

// Provider builder material is opaque bytes. Builder JSON carries it as a
// base64 string, like the byte-valued key fields; builders decode it before
// passing it to the provider's agent API.
func encodeCryptoProviderAgentConfig(config []byte) json.RawMessage {
	if config == nil {
		return nil
	}
	encoded, _ := json.Marshal(config)
	return encoded
}

type pendingCryptoProviderSelection struct {
	Source        string `db:"source"`
	ID            int    `db:"id"`
	Value         string `db:"value"`
	Name          string `db:"name"`
	ParameterType string `db:"parameter_type"`
	C2Name        string `db:"c2_name"`
	Count         int    `db:"count"`
}

// finalizeCryptoProviderSelections runs after parameter association and before
// the build message is assembled. It rejects an ambiguous selection before any
// provider call, then prepares one profile per provider-selected parameter and
// attaches its binding and builder configuration to both the stored instance
// and the values sent to the builder.
func finalizeCryptoProviderSelections(payload databaseStructs.Payload, buildParameters map[string]interface{}, c2Profiles []PayloadBuildC2Profile, authContext RabbitMQAuthContext) error {
	selections := []pendingCryptoProviderSelection{}
	err := database.DB.Select(&selections, `SELECT 'build' source,i.id,i.value,p.name,p.parameter_type,'' c2_name,0 count
		FROM buildparameterinstance i JOIN buildparameter p ON p.id=i.build_parameter_id
		WHERE i.payload_id=$1 AND p.crypto_type AND i.value LIKE 'provider:%' AND i.crypto_provider_binding_id IS NULL
		UNION ALL
		SELECT 'c2',i.id,i.value,p.name,p.parameter_type,c.name,i.count
		FROM c2profileparametersinstance i JOIN c2profileparameters p ON p.id=i.c2_profile_parameters_id
		JOIN c2profile c ON c.id=i.c2_profile_id
		WHERE i.payload_id=$1 AND p.crypto_type AND i.value LIKE 'provider:%' AND i.crypto_provider_binding_id IS NULL
		ORDER BY source,id`, payload.ID)
	if err != nil || len(selections) == 0 {
		return err
	}
	if err = validatePayloadCryptoProviderSelections(payload.ID); err != nil {
		return err
	}
	for _, selection := range selections {
		bindingID, agentConfig, err := PrepareCryptoProviderProfile(selection.Value, payload.OperationID, authContext)
		if err != nil {
			return err
		}
		table := "buildparameterinstance"
		if selection.Source == "c2" {
			table = "c2profileparametersinstance"
		}
		if _, err = database.DB.Exec(`UPDATE `+table+` SET crypto_provider_binding_id=$2,enc_key=NULL,dec_key=NULL WHERE id=$1`,
			selection.ID, bindingID); err != nil {
			return err
		}
		// Builder JSON keeps upstream's enc_key and dec_key, as nulls; the
		// provider's builder material travels in provider_config.
		projected, err := GetInterfaceValueForContainer(selection.ParameterType, selection.Value, nil, nil, true)
		if err != nil {
			return err
		}
		value, ok := projected.(map[string]interface{})
		if !ok {
			return errors.New("crypto provider selection has no crypto parameter shape")
		}
		if config := encodeCryptoProviderAgentConfig(agentConfig); config != nil {
			value["provider_config"] = config
		}
		if selection.Source == "build" {
			if buildParameters == nil {
				return errors.New("crypto provider selection has no build parameters")
			}
			buildParameters[selection.Name] = value
			continue
		}
		if selection.Count < 0 || selection.Count >= len(c2Profiles) || c2Profiles[selection.Count].Name != selection.C2Name {
			return errors.New("crypto provider selection does not match its C2 profile")
		}
		c2Profiles[selection.Count].Parameters[selection.Name] = value
	}
	return nil
}
