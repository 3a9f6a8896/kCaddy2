package workers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

var (
	riverClient *river.Client[pgx.Tx]
	riverMu     sync.Mutex
	seenOps     = map[string]time.Time{}
	seenOpsMu   sync.Mutex
)

const operationDedupeWindow = 5 * time.Minute

func migrateRiver(ctx context.Context, db *store.DB) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(db.Pool()), nil)
	if err != nil {
		return fmt.Errorf("workers: river migrate new: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("workers: river migrate up: %w", err)
	}
	return nil
}

func startRiverClient(ctx context.Context, db *store.DB) error {
	workers := river.NewWorkers()
	river.AddWorker(workers, &ConfigReloadWorker{})
	river.AddWorker(workers, &SecretRotateWorker{})
	river.AddWorker(workers, &WebhookDeliverWorker{})
	river.AddWorker(workers, &SignaturesTailWorker{})
	river.AddWorker(workers, &SignaturesRetainWorker{})

	client, err := river.NewClient(riverpgxv5.New(db.Pool()), &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 4},
		},
		Workers:      workers,
		PeriodicJobs: SignaturePeriodicJobs(),
	})
	if err != nil {
		return fmt.Errorf("workers: river client: %w", err)
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("workers: river start: %w", err)
	}

	riverMu.Lock()
	riverClient = client
	riverMu.Unlock()
	return nil
}

func stopRiverClient(ctx context.Context) error {
	riverMu.Lock()
	client := riverClient
	riverClient = nil
	riverMu.Unlock()
	if client == nil {
		return nil
	}
	return client.Stop(ctx)
}

func insertJob(ctx context.Context, args river.JobArgs) error {
	riverMu.Lock()
	client := riverClient
	riverMu.Unlock()
	if client == nil {
		return fmt.Errorf("river client unavailable")
	}
	_, err := client.Insert(ctx, args, nil)
	return err
}

func rememberOperation(operationID string) bool {
	if operationID == "" {
		return true
	}
	now := time.Now()
	seenOpsMu.Lock()
	defer seenOpsMu.Unlock()
	for id, at := range seenOps {
		if now.Sub(at) > operationDedupeWindow {
			delete(seenOps, id)
		}
	}
	if _, exists := seenOps[operationID]; exists {
		return false
	}
	seenOps[operationID] = now
	return true
}
