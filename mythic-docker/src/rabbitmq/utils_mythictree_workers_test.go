package rabbitmq

import "testing"

func TestMythicTreeWorkerContinuesAfterHandlerPanic(t *testing.T) {
	input := make(chan mythicTreeIngestMessage, 2)
	input <- mythicTreeIngestMessage{Kind: mythicTreeIngestCustomBrowser}
	input <- mythicTreeIngestMessage{Kind: mythicTreeIngestProcess}
	close(input)

	listenForMythicTreeWorker(0, input)
	if remaining := len(input); remaining != 0 {
		t.Fatalf("worker left %d messages unprocessed", remaining)
	}
}

func TestGetMythicTreeWorkerID(t *testing.T) {
	if workerID := getMythicTreeWorkerID(10, 8); workerID != 2 {
		t.Fatalf("expected task 10 to shard to worker 2, got %d", workerID)
	}
	if workerID := getMythicTreeWorkerID(-1, 8); workerID != 0 {
		t.Fatalf("expected negative task id to shard to worker 0, got %d", workerID)
	}
	if workerID := getMythicTreeWorkerID(10, 0); workerID != 0 {
		t.Fatalf("expected zero workers to safely shard to worker 0, got %d", workerID)
	}
}
