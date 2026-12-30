package webcontroller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/its-a-feature/Mythic/authentication"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/jmoiron/sqlx"
)

func TestPayloadUpdatePreservesCallbackBlockPostgres(t *testing.T) {
	dsn := os.Getenv("MYTHIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set MYTHIC_TEST_POSTGRES_DSN to run payload enrollment update checks")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	payloadUUID := uuid.NewString()
	db.MustExec(`CREATE TEMP TABLE payload (
		id integer PRIMARY KEY, operation_id integer, uuid text, description text DEFAULT '',
		callback_alert boolean DEFAULT true, callback_allowed boolean DEFAULT false,
		deleted boolean DEFAULT false, file_id integer)`)
	db.MustExec(`INSERT INTO payload (id, operation_id, uuid) VALUES (1, 7, $1)`, payloadUUID)
	previousDB := database.DB
	database.DB = db
	defer func() { database.DB = previousDB }()
	update := func(fields string) UpdatePayloadResponse {
		t.Helper()
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		body := strings.NewReader(`{"input":{"payload_uuid":"` + payloadUUID + `",` + fields + `}}`)
		c.Request = httptest.NewRequest(http.MethodPost, "/update_payload_webhook", body)
		c.Set(authentication.ContextKeyOperatorOperationStruct, &databaseStructs.Operatoroperation{
			CurrentOperation: databaseStructs.Operation{ID: 7},
		})
		UpdatePayloadWebhook(c)
		var result UpdatePayloadResponse
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Status != "success" {
			t.Fatalf("payload update failed: %s (%v)", response.Body, err)
		}
		return result
	}
	if result := update(`"description":"renamed"`); result.CallbackAllowed || !result.CallbackAlert || result.Description != "renamed" {
		t.Fatalf("description update changed callback flags: %+v", result)
	}
	if result := update(`"callback_allowed":true`); !result.CallbackAllowed || result.Description != "renamed" {
		t.Fatalf("re-enable did not preserve the description: %+v", result)
	}
}
