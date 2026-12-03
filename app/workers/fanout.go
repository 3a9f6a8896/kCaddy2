package workers

import (
	"context"
	"log/slog"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/google/uuid"
)

// FanoutWebhooks enqueues delivery jobs for active webhooks matching category.
func FanoutWebhooks(ctx context.Context, db *store.DB, category string) {
	if db == nil || category == "" {
		return
	}
	rows, err := db.Q().ListWebhooksByCategory(ctx, category)
	if err != nil {
		return
	}
	for _, wh := range rows {
		opID := uuid.NewString()
		if err := EnqueueWebhookDelivery(ctx, opID, wh.TargetUrl); err != nil {
			slog.Warn("workers: webhook fanout", "err", err, "url", wh.TargetUrl)
		}
	}
}
