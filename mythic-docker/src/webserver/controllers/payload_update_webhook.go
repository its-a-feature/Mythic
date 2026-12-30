package webcontroller

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/its-a-feature/Mythic/authentication"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/its-a-feature/Mythic/rabbitmq"
)

type UpdatePayloadInput struct {
	Input UpdatePayload `json:"input" binding:"required"`
}

type UpdatePayload struct {
	PayloadUUID     string  `json:"payload_uuid" binding:"required"`
	CallbackAlert   *bool   `json:"callback_alert"`
	CallbackAllowed *bool   `json:"callback_allowed"`
	Deleted         *bool   `json:"deleted"`
	Description     *string `json:"description,omitempty"`
}

type UpdatePayloadResponse struct {
	Status          string `json:"status"`
	Error           string `json:"error"`
	CallbackAlert   bool   `json:"callback_alert"`
	CallbackAllowed bool   `json:"callback_allowed"`
	Description     string `json:"description"`
	Deleted         bool   `json:"deleted"`
	Id              int    `json:"id"`
	PayloadUUID     string `json:"payload_uuid"`
}

func UpdatePayloadWebhook(c *gin.Context) {
	// get variables from the POST request
	var input UpdatePayloadInput // we'll fix this after the new stuff comes out to not have the double input
	if err := c.ShouldBindJSON(&input); err != nil {
		logging.LogError(err, "Failed to get required parameters")
		c.JSON(http.StatusOK, UpdatePayloadResponse{
			Status: "error",
			Error:  err.Error(),
		})
		return
	}
	ginOperatorOperation, ok := c.Get(authentication.ContextKeyOperatorOperationStruct)
	if !ok {
		c.JSON(http.StatusOK, UpdatePayloadResponse{
			Status: "error",
			Error:  "Failed to get current operation. Is it set?",
		})
		return
	}
	operatorOperation := ginOperatorOperation.(*databaseStructs.Operatoroperation)
	var payload struct {
		databaseStructs.Payload
		CallbackResetAt sql.NullTime `db:"callback_reset_at"`
	}
	update := func() (time.Time, error) {
		err := database.DB.Get(&payload, `WITH previous AS (
			SELECT id, callback_allowed FROM payload
			WHERE uuid=$1 AND operation_id=$2 FOR NO KEY UPDATE
		)
		UPDATE payload AS p SET
			description=COALESCE($3, p.description),
			callback_alert=COALESCE($4, p.callback_alert),
			callback_allowed=COALESCE($5, p.callback_allowed),
			deleted=COALESCE($6, p.deleted)
		FROM previous WHERE p.id=previous.id
		RETURNING p.id, p.uuid, p.description, p.callback_alert, p.callback_allowed, p.deleted, p.file_id,
			CASE WHEN p.callback_allowed AND NOT previous.callback_allowed
				THEN clock_timestamp()::timestamp END AS callback_reset_at`,
			input.Input.PayloadUUID, operatorOperation.CurrentOperation.ID, input.Input.Description,
			input.Input.CallbackAlert, input.Input.CallbackAllowed, input.Input.Deleted)
		return payload.CallbackResetAt.Time, err
	}
	var err error
	if input.Input.CallbackAllowed != nil && *input.Input.CallbackAllowed {
		// Verify the payload before allocating a process-lifetime enrollment entry.
		var payloadUUID string
		err = database.DB.Get(&payloadUUID, `SELECT uuid FROM payload WHERE uuid=$1 AND operation_id=$2`,
			input.Input.PayloadUUID, operatorOperation.CurrentOperation.ID)
		if err == nil {
			err = rabbitmq.UpdatePayloadCallbackEnrollment(payloadUUID, update)
		}
	} else {
		_, err = update()
	}
	if err != nil {
		logging.LogError(err, "Failed to update payload information")
		errorMessage := err.Error()
		if errors.Is(err, sql.ErrNoRows) {
			errorMessage = "Failed to get Payload"
		}
		c.JSON(http.StatusOK, UpdatePayloadResponse{
			Status: "error",
			Error:  errorMessage,
		})
		return
	}
	if input.Input.Deleted != nil && *input.Input.Deleted {
		DeleteFilesHelper([]int{int(payload.FileID.Int64)}, operatorOperation)
	}

	c.JSON(http.StatusOK, UpdatePayloadResponse{
		Status:          "success",
		Id:              payload.ID,
		PayloadUUID:     payload.UuID,
		CallbackAlert:   payload.CallbackAlert,
		CallbackAllowed: payload.CallbackAllowed,
		Deleted:         payload.Deleted,
		Description:     payload.Description,
	})
	return
}
