package webcontroller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/its-a-feature/Mythic/authentication"
	"github.com/its-a-feature/Mythic/authentication/mythicjwt"
	"github.com/its-a-feature/Mythic/authorization"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/eventing"
	"github.com/its-a-feature/Mythic/rabbitmq"
)

func TestManualTriggersPreserveSourceCredential(t *testing.T) {
	for _, tokenID := range []int{123, 0} {
		claims := &mythicjwt.CustomClaims{
			UserID: 10, OperationID: 7, APITokensID: tokenID,
			Scopes: []string{authorization.SCOPE_EVENTING_WRITE},
		}
		for _, test := range []struct {
			name    string
			handler gin.HandlerFunc
			body    string
			ids     []int
		}{
			{"single", EventingTriggerManualWebhook, `{"input":{"eventgroup_id":42,"env_data":{"payload_id":1}}}`, []int{1}},
			{"bulk", EventingTriggerManualBulkWebhook, `{"input":{"eventgroup_id":42,"trigger_context_type":"payload_id","trigger_context_ids":[1,2]}}`, []int{1, 2}},
		} {
			t.Run(test.name, func(t *testing.T) {
				router := gin.New()
				router.POST("/", func(c *gin.Context) {
					c.Set(authentication.ContextKeyClaims, claims)
					c.Set(authentication.ContextKeyOperatorOperationStruct, &databaseStructs.Operatoroperation{
						CurrentOperator:  databaseStructs.Operator{ID: claims.UserID},
						CurrentOperation: databaseStructs.Operation{ID: claims.OperationID},
					})
				}, test.handler)
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
				request.Header.Set("Content-Type", "application/json")
				router.ServeHTTP(recorder, request)
				if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"status":"success"`) {
					t.Fatalf("manual trigger request failed: %d %s", recorder.Code, recorder.Body)
				}
				for _, id := range test.ids {
					select {
					case event := <-rabbitmq.EventingChannel:
						if event.Trigger != eventing.TriggerManual || event.EventGroupID != 42 ||
							event.OperationID != claims.OperationID || event.OperatorID != claims.UserID ||
							event.APITokensID != claims.APITokensID {
							t.Fatalf("unexpected manual trigger authorization: %#v", event)
						}
						// Single-trigger IDs are decoded from JSON; bulk IDs come from the typed ID list.
						if value := event.KeywordEnvData["payload_id"]; value != id && value != float64(id) {
							t.Fatalf("unexpected context ID: %v", value)
						}
					case <-time.After(time.Second):
						t.Fatal("manual trigger did not queue an event")
					}
				}
			})
		}
	}
}
