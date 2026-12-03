package workers

import (
	"context"
	"fmt"

	"github.com/riverqueue/river"
)

const (
	KindConfigReload   = "config.reload"
	KindSecretRotate   = "secret.rotate"
	KindWebhookDeliver = "webhook.deliver"
)

type ConfigReloadArgs struct {
	OperationID string `json:"operation_id"`
}

func (ConfigReloadArgs) Kind() string { return KindConfigReload }

type ConfigReloadWorker struct {
	river.WorkerDefaults[ConfigReloadArgs]
}

func (w *ConfigReloadWorker) Work(ctx context.Context, job *river.Job[ConfigReloadArgs]) error {
	opID := job.Args.OperationID
	publishProgress("settings", opID, "validating", nil)
	if configReloadFn == nil {
		return fmt.Errorf("config reload handler not configured")
	}
	if err := configReloadFn(ctx); err != nil {
		publishProgress("settings", opID, "failed", map[string]any{"error": err.Error()})
		return err
	}
	publishProgress("settings", opID, "reloading", map[string]any{"phase": "reload"})
	publishProgress("settings", opID, "completed", map[string]any{"phase": "reload", "session_invalidate": true})
	return nil
}

type SecretRotateArgs struct {
	OperationID string `json:"operation_id"`
	SecretKey   string `json:"secret_key"`
}

func (SecretRotateArgs) Kind() string { return KindSecretRotate }

type SecretRotateWorker struct {
	river.WorkerDefaults[SecretRotateArgs]
}

func (w *SecretRotateWorker) Work(ctx context.Context, job *river.Job[SecretRotateArgs]) error {
	opID := job.Args.OperationID
	secretKey := job.Args.SecretKey
	publishProgress("secrets", opID, "started", map[string]any{"secret_key": secretKey})
	if secretRotateFn == nil {
		return fmt.Errorf("secret rotate handler not configured")
	}
	if err := secretRotateFn(ctx, secretKey); err != nil {
		publishProgress("secrets", opID, "failed", map[string]any{"error": err.Error()})
		return err
	}
	publishProgress("secrets", opID, "completed", map[string]any{"secret_key": secretKey})
	return nil
}

type WebhookDeliverArgs struct {
	OperationID string `json:"operation_id"`
	TargetURL   string `json:"target_url"`
}

func (WebhookDeliverArgs) Kind() string { return KindWebhookDeliver }

type WebhookDeliverWorker struct {
	river.WorkerDefaults[WebhookDeliverArgs]
}

func (w *WebhookDeliverWorker) Work(ctx context.Context, job *river.Job[WebhookDeliverArgs]) error {
	opID := job.Args.OperationID
	targetURL := job.Args.TargetURL
	publishProgress("webhooks", opID, "sending", map[string]any{"url": targetURL})
	if err := DeliverWebhook(ctx, targetURL); err != nil {
		publishProgress("webhooks", opID, "failed", map[string]any{"error": err.Error()})
		return err
	}
	publishProgress("webhooks", opID, "completed", nil)
	return nil
}
