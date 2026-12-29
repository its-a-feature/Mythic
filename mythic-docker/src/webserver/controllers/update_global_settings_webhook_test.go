package webcontroller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/its-a-feature/Mythic/authentication"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
)

func TestUpdateGlobalSettingsRejectsOperationAdmin(t *testing.T) {
	body := strings.NewReader(`{"input":{"settings":{"notifications":{"alert_on_container_down":false}}}}`)
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPost, "/update_global_settings_webhook", body)
	c.Set(authentication.ContextKeyOperatorOperationStruct, &databaseStructs.Operatoroperation{ViewMode: "lead"})
	UpdateGlobalSettingsWebhook(c)
	if !strings.Contains(response.Body.String(), "Must be an admin to update this setting") {
		t.Fatalf("operation admin update was not rejected: %s", response.Body)
	}
}
