package rabbitmq

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/its-a-feature/Mythic/authorization"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/jmoiron/sqlx"
)

var quotedLinkFilenamePattern = regexp.MustCompile(`(?i)@link:(?:[^=,\s"']+=[^,\s"']+,)*filename="(?:[^"\\]|\\.)*"`)

const (
	taskReferenceLinkKeyword = "link"

	taskReferenceLinkKindCallback = "callback"
	taskReferenceLinkKindFilename = "filename"
	taskReferenceLinkKindHost     = "host"
	taskReferenceLinkKindC2       = "c2"
)

type linkTaskReferenceProvider struct{}

type linkTaskReferenceC2Profile struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
}

type linkTaskReferenceC2Parameter struct {
	Name         string         `db:"name"`
	Value        string         `db:"value"`
	IsCryptoType bool           `db:"crypto_type"`
	EncKeyBase64 sql.NullString `db:"enc_key_base64"`
	DecKeyBase64 sql.NullString `db:"dec_key_base64"`
}

type linkTaskReferenceCallback struct {
	ID              int    `db:"id"`
	DisplayID       int    `db:"display_id"`
	Host            string `db:"host"`
	AgentCallbackID string `db:"agent_callback_id"`
	PayloadUUID     string `db:"payload_uuid"`
}

type linkTaskReferencePayload struct {
	ID   int    `db:"id"`
	UUID string `db:"uuid"`
}

func init() {
	registerTaskReferenceProvider(linkTaskReferenceProvider{})
}

func (linkTaskReferenceProvider) Keyword() string {
	return taskReferenceLinkKeyword
}

func (linkTaskReferenceProvider) StructuredParameterTypes() []string {
	return []string{COMMAND_PARAMETER_TYPE_CONNECTION_INFO, COMMAND_PARAMETER_TYPE_LINK_INFO}
}

func (linkTaskReferenceProvider) ParseReferenceBody(body string, _ string) (taskReference, error) {
	args, err := parseLinkTaskReferenceArguments(body)
	if err != nil {
		return taskReference{}, err
	}
	return taskReference{
		Selector: canonicalLinkTaskReferenceSelector(args),
	}, nil
}

func (linkTaskReferenceProvider) ValidateReference(reference taskReference, structured bool) error {
	if !structured {
		return fmt.Errorf("@link references are only supported as structured AgentConnect or LinkInfo parameter values")
	}
	if reference.Field != "" {
		return fmt.Errorf("@link references do not support .field")
	}
	args, err := parseLinkTaskReferenceArguments(reference.Selector)
	if err != nil {
		return err
	}
	referenceKind, err := linkTaskReferenceKind(args)
	if err != nil {
		return err
	}
	if reference.ParameterType != COMMAND_PARAMETER_TYPE_LINK_INFO && reference.ParameterType != COMMAND_PARAMETER_TYPE_CONNECTION_INFO {
		return fmt.Errorf("@link references must be used with AgentConnect or LinkInfo parameters")
	}
	if referenceKind == taskReferenceLinkKindCallback {
		_, err = linkTaskReferencePositiveInt(args[taskReferenceLinkKindCallback], "callback")
		return err
	}
	if reference.ParameterType == COMMAND_PARAMETER_TYPE_LINK_INFO {
		return fmt.Errorf("LinkInfo parameters require an @link:callback=<display_id> reference")
	}
	_, err = decodeLinkTaskReferenceFilename(args[taskReferenceLinkKindFilename])
	return err
}

func (provider linkTaskReferenceProvider) BatchResolveTaskReferences(context taskReferenceResolveContext, references []taskReference) (map[taskReference]taskReferenceResolvedValue, error) {
	if context.OperationID <= 0 || context.AuthContext.OperationID != context.OperationID {
		return nil, fmt.Errorf("link references require authorization for the task operation")
	}
	grants := context.AuthContext.ScopeSet()
	resolved := make(map[taskReference]taskReferenceResolvedValue, len(references))
	for _, reference := range references {
		args, err := parseLinkTaskReferenceArguments(reference.Selector)
		if err != nil {
			return nil, err
		}
		referenceKind, err := linkTaskReferenceKind(args)
		if err != nil {
			return nil, err
		}
		resolveReference := provider.resolvePayloadReference
		// Filename references can create a payload-on-host record after task creation.
		requiredScope := authorization.SCOPE_PAYLOAD_WRITE
		if referenceKind == taskReferenceLinkKindCallback {
			resolveReference = provider.resolveCallbackReference
			requiredScope = authorization.SCOPE_CALLBACK_READ
		}
		if !grants[authorization.SCOPE_ALL] && !grants[requiredScope] {
			return nil, fmt.Errorf("missing required scope: %s", requiredScope)
		}
		resolvedValue, err := resolveReference(context, reference, args)
		if err != nil {
			return nil, err
		}
		resolved[reference] = resolvedValue
	}
	return resolved, nil
}

func (linkTaskReferenceProvider) resolveCallbackReference(context taskReferenceResolveContext, reference taskReference, args map[string]string) (taskReferenceResolvedValue, error) {
	callbackDisplayID, err := linkTaskReferencePositiveInt(args[taskReferenceLinkKindCallback], "callback")
	if err != nil {
		return taskReferenceResolvedValue{}, err
	}
	callback := linkTaskReferenceCallback{}
	err = database.DB.Get(&callback, `SELECT
		callback.id,
		callback.display_id,
		callback.host,
		callback.agent_callback_id,
		payload.uuid payload_uuid
		FROM callback
		JOIN payload ON callback.registered_payload_id = payload.id
		WHERE callback.display_id=$1 AND callback.operation_id=$2`,
		callbackDisplayID, context.OperationID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return taskReferenceResolvedValue{}, fmt.Errorf("callback reference %s was not found in this operation", reference.Raw)
		}
		return taskReferenceResolvedValue{}, fmt.Errorf("failed to resolve callback reference %s: %w", reference.Raw, err)
	}
	c2Profile, err := getLinkTaskReferenceCallbackC2Profile(callback.ID, args[taskReferenceLinkKindC2])
	if err != nil {
		return taskReferenceResolvedValue{}, err
	}
	parameters, err := getLinkTaskReferenceC2ParametersForCallback(callback.ID, c2Profile.ID)
	if err != nil {
		return taskReferenceResolvedValue{}, err
	}
	return taskReferenceResolvedValue{
		Structured: linkTaskReferenceAgentConnectValue(callback.Host, callback.PayloadUUID, callback.AgentCallbackID, c2Profile.Name, parameters),
	}, nil
}

func (linkTaskReferenceProvider) resolvePayloadReference(context taskReferenceResolveContext, reference taskReference, args map[string]string) (taskReferenceResolvedValue, error) {
	filename, err := decodeLinkTaskReferenceFilename(args[taskReferenceLinkKindFilename])
	if err != nil {
		return taskReferenceResolvedValue{}, err
	}
	var build linkTaskReferencePayload
	err = database.DB.Get(&build, `SELECT payload.id, payload.uuid
		FROM payload
		JOIN filemeta ON payload.file_id=filemeta.id
		WHERE filemeta.filename=convert_to($1, 'UTF8')
			AND payload.operation_id=$2 AND NOT payload.deleted AND payload.build_phase=$3
			AND ($4='' OR EXISTS (
				SELECT 1 FROM payloadc2profiles
				JOIN c2profile ON payloadc2profiles.c2_profile_id=c2profile.id
				WHERE payloadc2profiles.payload_id=payload.id
					AND NOT c2profile.deleted AND c2profile.is_p2p AND lower(c2profile.name)=lower($4)
			))
		ORDER BY payload.id DESC
		LIMIT 1`, filename, context.OperationID, PAYLOAD_BUILD_STATUS_SUCCESS, args[taskReferenceLinkKindC2])
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if args[taskReferenceLinkKindC2] != "" {
				return taskReferenceResolvedValue{}, fmt.Errorf("no successful payload named %q with P2P c2 profile %q was found in this operation", filename, args["c2"])
			}
			return taskReferenceResolvedValue{}, fmt.Errorf("no successful payload named %q was found in this operation", filename)
		}
		return taskReferenceResolvedValue{}, fmt.Errorf("failed to resolve payload reference %s: %w", reference.Raw, err)
	}
	c2Profile, err := getLinkTaskReferencePayloadC2Profile(build.ID, args[taskReferenceLinkKindC2])
	if err != nil {
		return taskReferenceResolvedValue{}, err
	}
	parameters, err := getLinkTaskReferenceC2ParametersForPayload(build.ID, c2Profile.ID)
	if err != nil {
		return taskReferenceResolvedValue{}, err
	}
	host := strings.ToUpper(strings.TrimSpace(args[taskReferenceLinkKindHost]))
	return taskReferenceResolvedValue{
		Structured: linkTaskReferenceAgentConnectValue(host, build.UUID, "", c2Profile.Name, parameters),
		PostCreateActions: []taskReferencePostCreateAction{
			{
				Description: fmt.Sprintf("ensure payload %d is tracked on host %s", build.ID, host),
				Execute: func(tx *sqlx.Tx, task databaseStructs.Task) error {
					return ensurePayloadOnHostForTaskReference(tx, context.OperationID, build.ID, host, task.ID)
				},
			},
		},
	}, nil
}

func parseLinkTaskReferenceArguments(body string) (map[string]string, error) {
	args := make(map[string]string)
	for {
		key, remainder, ok := strings.Cut(body, "=")
		if !ok {
			return nil, fmt.Errorf("@link references require comma-separated key=value arguments")
		}
		key = strings.ToLower(strings.TrimSpace(key))
		remainder = strings.TrimLeft(remainder, " \t\r\n")
		start := 0
		if key == taskReferenceLinkKindFilename && strings.HasPrefix(remainder, `"`) {
			for start = 1; start < len(remainder); start++ {
				if remainder[start] == '\\' {
					start++
				} else if remainder[start] == '"' {
					break
				}
			}
			if start >= len(remainder) {
				return nil, fmt.Errorf("@link filename has an unterminated quote")
			}
			start++
		}
		valueEnd := len(remainder)
		if comma := strings.IndexByte(remainder[start:], ','); comma != -1 {
			valueEnd = start + comma
		}
		value := strings.TrimSpace(remainder[:valueEnd])
		if key == "" || strings.ContainsAny(key, ",\"'") || value == "" {
			return nil, fmt.Errorf("@link reference arguments require non-empty keys and values")
		}
		if _, exists := args[key]; exists {
			return nil, fmt.Errorf("@link reference argument %q was supplied more than once", key)
		}
		args[key] = value
		if valueEnd == len(remainder) {
			return args, nil
		}
		body = remainder[valueEnd+1:]
	}
}

func canonicalLinkTaskReferenceSelector(args map[string]string) string {
	keys := make([]string, 0, len(args))
	for key := range args {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+args[key])
	}
	return strings.Join(parts, ",")
}

func linkTaskReferenceKind(args map[string]string) (string, error) {
	for key := range args {
		switch key {
		case taskReferenceLinkKindCallback, taskReferenceLinkKindFilename, taskReferenceLinkKindHost, taskReferenceLinkKindC2:
		default:
			return "", fmt.Errorf("@link reference has unexpected argument %q", key)
		}
	}
	if args[taskReferenceLinkKindCallback] != "" {
		if args[taskReferenceLinkKindFilename] != "" || args[taskReferenceLinkKindHost] != "" {
			return "", fmt.Errorf("@link callback references accept only callback and optional c2 name")
		}
		return taskReferenceLinkKindCallback, nil
	}
	if args[taskReferenceLinkKindFilename] == "" || args[taskReferenceLinkKindHost] == "" {
		return "", fmt.Errorf("@link references require callback or both filename and host and optional c2 name")
	}
	return taskReferenceLinkKindFilename, nil
}

func decodeLinkTaskReferenceFilename(value string) (string, error) {
	filename := value
	if strings.HasPrefix(value, `"`) {
		if err := json.Unmarshal([]byte(value), &filename); err != nil {
			return "", fmt.Errorf("@link filename %q has invalid quoting", value)
		}
	} else if strings.ContainsAny(value, " \t\r\n\"'") {
		return "", fmt.Errorf("@link filenames containing spaces or quotes must be double-quoted")
	}
	if filename == "" || !utf8.ValidString(filename) || strings.ContainsRune(filename, 0) {
		return "", fmt.Errorf("@link filename %q is invalid", value)
	}
	return filename, nil
}

func linkTaskReferencePositiveInt(value string, label string) (int, error) {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("@link %s references require a positive integer", label)
	}
	return parsed, nil
}

func getLinkTaskReferenceCallbackC2Profile(callbackID int, profileName string) (linkTaskReferenceC2Profile, error) {
	var profiles []linkTaskReferenceC2Profile
	err := database.DB.Select(&profiles, `SELECT DISTINCT c2profile.id, c2profile.name
		FROM callbackc2profiles
		JOIN c2profile ON callbackc2profiles.c2_profile_id=c2profile.id
		WHERE callbackc2profiles.callback_id=$1 AND NOT c2profile.deleted AND c2profile.is_p2p
			AND ($2='' OR lower(c2profile.name)=lower($2))
		LIMIT 2`, callbackID, profileName)
	if err != nil {
		return linkTaskReferenceC2Profile{}, fmt.Errorf("failed to fetch callback P2P c2 profiles: %w", err)
	}
	return selectLinkTaskReferenceC2Profile(profiles, profileName, "callback")
}

func getLinkTaskReferencePayloadC2Profile(payloadID int, profileName string) (linkTaskReferenceC2Profile, error) {
	var profiles []linkTaskReferenceC2Profile
	err := database.DB.Select(&profiles, `SELECT DISTINCT c2profile.id, c2profile.name
		FROM payloadc2profiles
		JOIN c2profile ON payloadc2profiles.c2_profile_id=c2profile.id
		WHERE payloadc2profiles.payload_id=$1 AND NOT c2profile.deleted AND c2profile.is_p2p
			AND ($2='' OR lower(c2profile.name)=lower($2))
		LIMIT 2`, payloadID, profileName)
	if err != nil {
		return linkTaskReferenceC2Profile{}, fmt.Errorf("failed to fetch payload P2P c2 profiles: %w", err)
	}
	return selectLinkTaskReferenceC2Profile(profiles, profileName, "payload")
}

func selectLinkTaskReferenceC2Profile(profiles []linkTaskReferenceC2Profile, name, subject string) (linkTaskReferenceC2Profile, error) {
	switch len(profiles) {
	case 0:
		if name == "" {
			return linkTaskReferenceC2Profile{}, fmt.Errorf("%s has no eligible P2P c2 profiles", subject)
		}
		return linkTaskReferenceC2Profile{}, fmt.Errorf("%s does not use eligible P2P c2 profile %q", subject, name)
	case 1:
		return profiles[0], nil
	default:
		if name != "" {
			return linkTaskReferenceC2Profile{}, fmt.Errorf("multiple P2P c2 profiles on the %s match %q", subject, name)
		}
		return linkTaskReferenceC2Profile{}, fmt.Errorf("%s has multiple P2P c2 profiles; specify c2=<profile>", subject)
	}
}

func getLinkTaskReferenceC2ParametersForCallback(callbackID int, c2ProfileID int) (map[string]interface{}, error) {
	return getLinkTaskReferenceC2Parameters(`callback_id=$1`, callbackID, c2ProfileID)
}

func getLinkTaskReferenceC2ParametersForPayload(payloadID int, c2ProfileID int) (map[string]interface{}, error) {
	return getLinkTaskReferenceC2Parameters(`payload_id=$1`, payloadID, c2ProfileID)
}

func getLinkTaskReferenceC2Parameters(ownerWhere string, ownerID int, c2ProfileID int) (map[string]interface{}, error) {
	parameters := []linkTaskReferenceC2Parameter{}
	err := database.DB.Select(&parameters, fmt.Sprintf(`SELECT
		c2profileparameters.name,
		c2profileparameters.crypto_type,
		c2profileparametersinstance.value,
		encode(c2profileparametersinstance.enc_key, 'base64') enc_key_base64,
		encode(c2profileparametersinstance.dec_key, 'base64') dec_key_base64
		FROM c2profileparametersinstance
		JOIN c2profileparameters ON c2profileparametersinstance.c2_profile_parameters_id = c2profileparameters.id
		WHERE c2profileparametersinstance.%s AND c2profileparametersinstance.c2_profile_id=$2
		ORDER BY c2profileparameters.name ASC`, ownerWhere), ownerID, c2ProfileID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch c2 profile parameter instances: %w", err)
	}
	values := make(map[string]interface{}, len(parameters))
	for _, parameter := range parameters {
		if parameter.IsCryptoType {
			values[parameter.Name] = map[string]interface{}{
				"crypto_type": parameter.Value,
				"enc_key":     nullableStringValue(parameter.EncKeyBase64),
				"dec_key":     nullableStringValue(parameter.DecKeyBase64),
			}
			continue
		}
		values[parameter.Name] = parameter.Value
	}
	return values, nil
}

func nullableStringValue(value sql.NullString) interface{} {
	if value.Valid {
		return value.String
	}
	return nil
}

func linkTaskReferenceAgentConnectValue(host string, agentUUID string, callbackUUID string, c2ProfileName string, parameters map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"host":          host,
		"agent_uuid":    agentUUID,
		"callback_uuid": callbackUUID,
		"c2_profile": map[string]interface{}{
			"name":       c2ProfileName,
			"parameters": parameters,
		},
	}
}

func ensurePayloadOnHostForTaskReference(tx *sqlx.Tx, operationID int, payloadID int, host string, taskID int) error {
	payloadOnHost := databaseStructs.Payloadonhost{}
	err := tx.Get(&payloadOnHost, `SELECT id, task_id
		FROM payloadonhost
		WHERE operation_id=$1 AND host=$2 AND payload_id=$3
		ORDER BY id ASC
		LIMIT 1`, operationID, host, payloadID)
	if err == nil {
		// if it's deleted, mark it as not deleted as update it
		if payloadOnHost.Deleted {
			_, err = tx.Exec(`UPDATE payloadonhost
			SET deleted=false, task_id=$1, timestamp=now()
			WHERE id=$2`, taskID, payloadOnHost.ID)
			return err
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(`INSERT INTO payloadonhost
		(host, payload_id, operation_id, task_id)
		VALUES ($1, $2, $3, $4)`, host, payloadID, operationID, taskID)
	return err
}
