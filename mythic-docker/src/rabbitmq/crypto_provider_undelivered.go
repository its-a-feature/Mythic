package rabbitmq

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/its-a-feature/Mythic/eventing"
	"github.com/its-a-feature/Mythic/logging"
	"github.com/lib/pq"
)

// cryptoProviderUndeliveredTaskStatus marks a task that was issued in a message
// a crypto provider refused to seal. The task never reached the agent.
const cryptoProviderUndeliveredTaskStatus = "Error: crypto provider could not send this task"

// failUndeliveredCryptoProviderTasks completes tasks that were marked as sent
// in a message no crypto provider can seal, typically because it exceeds the
// provider's size limit. Resending the same message cannot succeed, and without
// this the tasks would wait in "agent processing" forever. Each task gets an
// error response saying why, and finishes as any other failed task does. Only
// tasks still waiting for the agent are changed.
func failUndeliveredCryptoProviderTasks(agentTaskIDs []string, cause error) {
	if len(agentTaskIDs) == 0 {
		return
	}
	reason := "Mythic could not send this task to the agent: the crypto provider could not seal the message that carried it (" +
		cryptoProviderFailureSummary(cause) + "). Send smaller tasking, or fewer tasks at once."
	failed := []databaseStructs.Task{}
	if err := database.DB.Select(&failed, `UPDATE task SET status=$1, stderr=$2, completed=true, status_timestamp_processed=$3
		WHERE agent_task_id=ANY($4) AND status=$5 AND NOT completed
		RETURNING id, display_id, agent_task_id, callback_id, operation_id, operator_id, eventstepinstance_id, apitokens_id`,
		cryptoProviderUndeliveredTaskStatus, reason, time.Now().UTC(), pq.Array(agentTaskIDs), PT_TASK_FUNCTION_STATUS_PROCESSING); err != nil {
		logging.LogError(err, "Failed to mark tasks the crypto provider could not send")
		return
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i].DisplayID < failed[j].DisplayID })
	displayIDs := map[int][]int{}
	// The event log collapses unresolved warnings that share a source. Each
	// warning names different tasks, so its first task, which fails only
	// once, makes its source its own.
	sources := map[int]string{}
	for _, task := range failed {
		if _, err := database.DB.Exec(`INSERT INTO response (task_id, operation_id, response, is_error, eventstepinstance_id, apitokens_id)
			VALUES ($1, $2, $3, true, $4, $5)`, task.ID, task.OperationID, reason, task.EventStepInstanceID, task.APITokensID); err != nil {
			logging.LogError(err, "Failed to add the crypto provider error to a task's responses", "task_id", task.ID)
		}
		finishUndeliveredCryptoProviderTask(task)
		displayIDs[task.OperationID] = append(displayIDs[task.OperationID], task.DisplayID)
		if _, ok := sources[task.OperationID]; !ok {
			sources[task.OperationID] = "crypto_provider_undelivered_tasks:" + task.AgentTaskID
		}
	}
	for operationID, ids := range displayIDs {
		names := make([]string, len(ids))
		for i, id := range ids {
			names[i] = fmt.Sprintf("%d", id)
		}
		sendCryptoProviderWarning(fmt.Sprintf("Mythic marked task(s) %s as failed: the crypto provider could not seal the message that carried them (%s).",
			strings.Join(names, ", "), cryptoProviderFailureSummary(cause)), operationID, sources[operationID])
	}
}

// finishUndeliveredCryptoProviderTask runs what finishing any failed task
// runs: eventing, completion handlers and the task log. Package tests replace it.
var finishUndeliveredCryptoProviderTask = func(task databaseStructs.Task) {
	EventingChannel <- EventNotification{
		Trigger:             eventing.TriggerTaskFinish,
		OperationID:         task.OperationID,
		OperatorID:          task.OperatorID,
		EventStepInstanceID: int(task.EventStepInstanceID.Int64),
		TaskID:              task.ID,
		ActionSuccess:       false,
	}
	if authContext, err := GetRabbitMQAuthContextForTaskID(task.ID); err != nil {
		logging.LogError(err, "Failed to get the auth context of a task the crypto provider could not send", "task_id", task.ID)
	} else {
		go CheckAndProcessTaskCompletionHandlers(task.ID, authContext)
	}
	go emitTaskLog(task.ID)
}

// carriedTaskIDsInResponse lists the agent task IDs of every task a dispatch
// response carries: its own tasks, and the tasks inside its delegate messages,
// however deeply nested. A provider that refuses to seal the response loses
// all of them. A P2P callback's own provider reply passes none up: Mythic
// keeps that reply for the callback's identical retry, which can still
// deliver its tasks after the parent's reply was refused.
func carriedTaskIDsInResponse(response map[string]interface{}) []string {
	tasks, _ := response["tasks"].([]agentMessageGetTaskingTask)
	ids := agentTaskIDsOfTasks(tasks)
	delegates, _ := response["delegates"].([]delegateMessageResponse)
	for _, delegate := range delegates {
		ids = append(ids, delegate.agentTaskIDs...)
	}
	return ids
}

func agentTaskIDsOfTasks(tasks []agentMessageGetTaskingTask) []string {
	ids := make([]string, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	return ids
}

// failUndeliveredDelegateTasks fails delegate tasks whose wrapped message a
// crypto provider refused to seal for good, for example because each hop's
// encoding grew it past the provider's limit. Other failures leave the tasks
// as they are.
func failUndeliveredDelegateTasks(tasks []agentMessageGetTaskingTask, err error) {
	if !cryptoProviderSealIsFinal(err) {
		return
	}
	failUndeliveredCryptoProviderTasks(agentTaskIDsOfTasks(tasks), err)
}
