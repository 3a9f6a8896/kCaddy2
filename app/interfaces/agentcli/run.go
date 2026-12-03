package agentcli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/agentcli/transport"
	"github.com/3a9f6a8896/kcaddy2/app/services/agentstore"
	"go.uber.org/zap"
)

// startTransport launches the outbound agent WebSocket client
// when KCADDY_MGT_URL and KCADDY_AGENT_TOKEN are set in the environment. ok is
// false when phone-home is not configured — callers should treat that as a no-op,
// not an error. The returned wait func blocks until the transport's Run loop
// returns; it maps a clean context-cancellation shutdown to a nil error.
//
// localStore holds the kcaddyd SQLite agentstore opened for every `run`.
// When phone-home is configured it backs the durable event_outbox flush loop.
func startTransport(ctx context.Context, zlog *zap.Logger, localStore *agentstore.Store) (wait func() error, ok bool) {
	cfg, configured := transport.ConfigFromEnv()
	if !configured {
		return nil, false
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	opts := []transport.Option{transport.WithLogger(logger)}
	if localStore != nil {
		opts = append(opts, transport.WithEventOutbox(localStore))
	}
	client := transport.New(cfg, opts...)
	zlog.Info("kcaddyd: connecting to management", zap.String("mgt_url", cfg.MgtURL))

	errCh := make(chan error, 1)
	go func() { errCh <- client.Run(ctx) }()

	return func() error {
		err := <-errCh
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}, true
}

// openLocalStore migrates and opens the agent daemon SQLite database.
func openLocalStore(ctx context.Context) (*agentstore.Store, error) {
	path, err := agentstore.ResolveDefaultPath()
	if err != nil {
		return nil, fmt.Errorf("resolve agent db path: %w", err)
	}
	if err := agentstore.Migrate(ctx, path); err != nil {
		return nil, fmt.Errorf("agent db migrate: %w", err)
	}
	store, err := agentstore.Open(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("agent db open: %w", err)
	}
	return store, nil
}
