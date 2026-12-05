package rabbitmq

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/its-a-feature/Mythic/crypto/provider"
	"github.com/its-a-feature/Mythic/database"
	databaseStructs "github.com/its-a-feature/Mythic/database/structs"
	"github.com/jmoiron/sqlx"
	"github.com/mitchellh/mapstructure"
)

func TestCarriedTaskIDsIncludeDelegateTasks(t *testing.T) {
	response := map[string]interface{}{"action": "get_tasking",
		"tasks": []agentMessageGetTaskingTask{{ID: "own"}, {ID: "own-too"}},
		"delegates": []delegateMessageResponse{
			{Message: "wrapped tasks", SuppliedUuid: "child", agentTaskIDs: []string{"child-task"}},
			{Message: "proxy data only"},
			{Message: "a child's reply", agentTaskIDs: []string{"grandchild-task", "child-own"}},
		}}
	want := []string{"own", "own-too", "child-task", "grandchild-task", "child-own"}
	if got := carriedTaskIDsInResponse(response); !reflect.DeepEqual(got, want) {
		t.Fatalf("listed %v, want %v", got, want)
	}
	// Keys the agent sent are reflected back as they came; they are not tasks.
	reflected := map[string]interface{}{"tasks": []interface{}{map[string]interface{}{"id": "agent-data"}}}
	if got := carriedTaskIDsInResponse(reflected); len(got) != 0 {
		t.Fatalf("listed reflected agent data %v", got)
	}
	if got := carriedTaskIDsInResponse(nil); len(got) != 0 {
		t.Fatalf("an empty response listed %v", got)
	}
}

func TestCarriedTaskIDsStayOffTheWire(t *testing.T) {
	plain := delegateMessageResponse{Message: "message", SuppliedUuid: "child", C2ProfileName: "tcp", MythicUuid: "new", NewUuid: "new"}
	carrying := plain
	carrying.agentTaskIDs = []string{"task"}
	for name, encode := range map[string]func(interface{}) ([]byte, error){"json": json.Marshal, "xml": xml.Marshal} {
		want, wantErr := encode(plain)
		got, gotErr := encode(carrying)
		if wantErr != nil || gotErr != nil || !bytes.Equal(got, want) {
			t.Errorf("%s encodes %s, want %s (%v, %v)", name, got, want, gotErr, wantErr)
		}
	}
	var want, got map[string]interface{}
	if err := mapstructure.Decode(plain, &want); err != nil {
		t.Fatal(err)
	}
	if err := mapstructure.Decode(carrying, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("mapstructure decodes %v, want %v (%v)", got, want, err)
	}
}

// undeliveredTaskTestTables adds the task tables failing a task touches, and
// records the warnings and finished tasks instead of sending them.
func undeliveredTaskTestTables(t *testing.T, db *sqlx.DB, tasks string) (warnings, sources *[]string, finished *[]int) {
	t.Helper()
	previousWarn, previousFinish := sendCryptoProviderWarning, finishUndeliveredCryptoProviderTask
	warnings, sources, finished = &[]string{}, &[]string{}, &[]int{}
	sendCryptoProviderWarning = func(message string, operationID int, source string) {
		*warnings, *sources = append(*warnings, message), append(*sources, source)
	}
	finishUndeliveredCryptoProviderTask = func(task databaseStructs.Task) { *finished = append(*finished, task.ID) }
	t.Cleanup(func() { sendCryptoProviderWarning, finishUndeliveredCryptoProviderTask = previousWarn, previousFinish })
	if _, err := db.Exec(`
	CREATE TABLE task (id integer PRIMARY KEY, display_id integer, agent_task_id text, status text, stderr text NOT NULL DEFAULT '',
		completed boolean NOT NULL DEFAULT false, status_timestamp_processed timestamp, callback_id integer, operation_id integer,
		operator_id integer, eventstepinstance_id integer, apitokens_id integer);
	CREATE TABLE response (task_id integer, operation_id integer, response bytea, is_error boolean, eventstepinstance_id integer, apitokens_id integer);
	INSERT INTO task (id,display_id,agent_task_id,status,callback_id,operation_id,operator_id) VALUES ` + tasks); err != nil {
		t.Fatal(err)
	}
	return warnings, sources, finished
}

func undeliveredTaskStates(t *testing.T, db *sqlx.DB) map[string]bool {
	t.Helper()
	rows := []struct {
		AgentTaskID string `db:"agent_task_id"`
		Failed      bool   `db:"failed"`
	}{}
	if err := db.Select(&rows, `SELECT t.agent_task_id, t.status=$1 AND t.completed AND
		(SELECT count(*) FROM response r WHERE r.task_id=t.id AND r.is_error)=1 failed FROM task t`, cryptoProviderUndeliveredTaskStatus); err != nil {
		t.Fatal(err)
	}
	states := map[string]bool{}
	for _, row := range rows {
		states[row.AgentTaskID] = row.Failed
	}
	return states
}

// A reply the provider refuses fails every task it carried, those in its
// delegate messages included, whether the refusal comes at once or on a later
// retry of the packet, and whether or not the reply was translated.
func TestRejectedReplyFailsTheTasksItCarried(t *testing.T) {
	for _, test := range []struct {
		name       string
		rejected   int32
		translated bool
	}{{"at once", 1, false}, {"on the retry", 2, false}, {"translated", 1, true}} {
		t.Run(test.name, func(t *testing.T) {
			info, auth := admissionTestCallback(t)
			warnings, _, _ := undeliveredTaskTestTables(t, database.DB, `
				(1,11,'own','agent processing',4,17,3), (2,12,'wrapped','agent processing',5,17,3),
				(3,13,'in-child-reply','agent processing',6,17,3), (4,14,'unrelated','agent processing',4,17,3)`)
			translations := 0
			translateCryptoProviderResponse = func(TrMythicC2ToCustomMessageFormatMessage, RabbitMQAuthContext) (*TrMythicC2ToCustomMessageFormatMessageResponse, error) {
				translations++
				return &TrMythicC2ToCustomMessageFormatMessageResponse{Success: true, Message: []byte("custom format")}, nil
			}
			_, seals := admissionTestProvider(t, func(attempt int32) (*provider.Failure, error) {
				switch {
				case attempt < test.rejected:
					return nil, errors.New("simulated lost seal acknowledgement")
				case attempt == test.rejected:
					return &provider.Failure{Code: "invalid_input", Message: "provider message exceeds frame limit", Outcome: provider.OutcomeRejected}, nil
				}
				return nil, nil
			})
			dispatches := 0
			dispatch := func(_ *AgentMessageRawInput, local *cachedUUIDInfo, _ map[string]interface{}, _ *recursiveProcessAgentMessageResponse) map[string]interface{} {
				dispatches++
				if test.translated {
					// Translate only the reply, as the recovery test does.
					local.TranslationContainerName = "translator"
				}
				return map[string]interface{}{"action": "get_tasking", "tasks": []agentMessageGetTaskingTask{{ID: "own"}},
					"delegates": []delegateMessageResponse{
						{Message: "wrapped for a child", agentTaskIDs: []string{"wrapped"}},
						{Message: "a child's reply", agentTaskIDs: []string{"in-child-reply"}},
					}}
			}
			result := processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("packet"), 36, auth, dispatch)
			for retries := int32(1); retries < test.rejected; retries++ {
				if result.Err == nil {
					t.Fatalf("lost acknowledgement produced a reply: %+v", result)
				}
				if states := undeliveredTaskStates(t, database.DB); states["own"] {
					t.Fatal("a reply that may still be sealed failed its tasks")
				}
				result = processCryptoProviderCallbackWithHandler(&AgentMessageRawInput{}, info, []byte("packet"), 36, auth, dispatch)
			}
			if result.Err != nil || len(result.Message) == 0 || dispatches != 1 || seals.Load() != test.rejected+1 || (translations > 0) != test.translated {
				t.Fatalf("no replacement reply: %+v dispatches=%d seals=%d translations=%d", result, dispatches, seals.Load(), translations)
			}
			want := map[string]bool{"own": true, "wrapped": true, "in-child-reply": true, "unrelated": false}
			if states := undeliveredTaskStates(t, database.DB); !reflect.DeepEqual(states, want) {
				t.Fatalf("task states %v, want %v", states, want)
			}
			named := 0
			for _, warning := range *warnings {
				if strings.Contains(warning, "marked task(s)") {
					named++
					if !strings.Contains(warning, "task(s) 11, 12, 13 ") {
						t.Fatalf("warning %q", warning)
					}
				}
			}
			if named != 1 {
				t.Fatalf("warnings %q", *warnings)
			}
			var carried sql.NullString
			if err := database.DB.Get(&carried, `SELECT carried_task_ids FROM crypto_provider_exchange WHERE route_uuid=$1`, info.UUID); err != nil || carried.Valid {
				t.Fatalf("answered exchange kept its task IDs: %v %v", carried, err)
			}
		})
	}
}

// A provider reply is kept for its packet's identical retry, which may still
// deliver it after the parent's reply that carried it was refused. Its tasks
// are therefore not passed up to the parent to fail with it.
func TestProviderChildReplyPassesNoTaskIDsUp(t *testing.T) {
	info, auth := admissionTestCallback(t)
	admissionTestProvider(t, func(int32) (*provider.Failure, error) { return nil, nil })
	dispatch := func(*AgentMessageRawInput, *cachedUUIDInfo, map[string]interface{}, *recursiveProcessAgentMessageResponse) map[string]interface{} {
		return map[string]interface{}{"action": "get_tasking", "tasks": []agentMessageGetTaskingTask{{ID: "child-task"}}}
	}
	input := &AgentMessageRawInput{IsDelegate: true}
	for _, attempt := range []string{"first", "identical retry"} {
		result := processCryptoProviderCallbackWithHandler(input, info, []byte("child packet"), 36, auth, dispatch)
		if result.Err != nil || len(result.Message) == 0 || len(result.carriedTaskIDs) != 0 {
			t.Fatalf("%s: %+v", attempt, result)
		}
	}
}

func TestUndeliveredCryptoProviderTasksFailVisibly(t *testing.T) {
	db := callbackProviderTestDB(t)
	previousDB := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = previousDB })
	warnings, sources, finished := undeliveredTaskTestTables(t, db, `
		(1,11,'sent-in-the-lost-reply','agent processing',4,17,3),
		(2,12,'already-answered','success',4,17,3),
		(3,13,'still-queued','submitted',4,17,3),
		(4,9,'also-sent','agent processing',4,17,3),
		(5,15,'sent-later','agent processing',4,17,3)`)
	cause := &provider.Failure{Code: "invalid_input", Message: "provider message exceeds Beaconcrypt frame limit", Outcome: provider.OutcomeRejected}
	failUndeliveredCryptoProviderTasks([]string{"sent-in-the-lost-reply", "already-answered", "still-queued", "also-sent", "unknown"}, cause)

	rows := []struct {
		ID        int    `db:"id"`
		Status    string `db:"status"`
		Completed bool   `db:"completed"`
		Responses int    `db:"responses"`
	}{}
	if err := db.Select(&rows, `SELECT t.id, t.status, t.completed, (SELECT count(*) FROM response r WHERE r.task_id=t.id AND r.is_error) responses
		FROM task t ORDER BY t.id`); err != nil {
		t.Fatal(err)
	}
	want := map[int]bool{1: true, 4: true}
	for _, row := range rows {
		if failed := row.Status == cryptoProviderUndeliveredTaskStatus && row.Completed && row.Responses == 1; failed != want[row.ID] {
			t.Errorf("task %d: status %q completed %v responses %d", row.ID, row.Status, row.Completed, row.Responses)
		}
	}
	if !reflect.DeepEqual(*finished, []int{1, 4}) && !reflect.DeepEqual(*finished, []int{4, 1}) {
		t.Fatalf("finished tasks %v", *finished)
	}
	if len(*warnings) != 1 || !strings.Contains((*warnings)[0], "task(s) 9, 11 ") {
		t.Fatalf("warnings %q", *warnings)
	}
	// A repeat finds nothing still waiting and changes nothing.
	failUndeliveredCryptoProviderTasks([]string{"sent-in-the-lost-reply"}, cause)
	if len(*finished) != 2 || len(*warnings) != 1 {
		t.Fatal("a repeated failure finished tasks again")
	}
	// The event log collapses unresolved warnings with one source, so a later
	// failure needs its own to name its tasks.
	failUndeliveredCryptoProviderTasks([]string{"sent-later"}, cause)
	if len(*warnings) != 2 || !strings.Contains((*warnings)[1], "task(s) 15 ") {
		t.Fatalf("warnings %q", *warnings)
	}
	if (*sources)[0] != "crypto_provider_undelivered_tasks:also-sent" || (*sources)[1] != "crypto_provider_undelivered_tasks:sent-later" {
		t.Fatalf("sources %q", *sources)
	}
}

func TestUndeliveredDelegateTasksFailOnlyForFinalSeals(t *testing.T) {
	previousDB := database.DB
	// Any query would panic against the deliberately nil DB.
	database.DB = nil
	t.Cleanup(func() { database.DB = previousDB })
	tasks := []agentMessageGetTaskingTask{{ID: "delegate-task"}}
	for _, err := range []error{
		errCryptoProviderUnavailable,
		&provider.Failure{Code: "internal_error", Outcome: provider.OutcomeUnresolved},
	} {
		failUndeliveredDelegateTasks(tasks, err)
	}
}
