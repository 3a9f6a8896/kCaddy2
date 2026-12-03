package workers

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/ws"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/google/uuid"
)

// Runner manages background async jobs via River when DATABASE_URL is set.
type Runner struct {
	db *store.DB
}

var (
	runnerMu sync.Mutex
	active   *Runner
)

// Start prepares River workers when DATABASE_URL is set.
func Start(ctx context.Context, db *store.DB) (*Runner, error) {
	if err := migrateRiver(ctx, db); err != nil {
		return nil, err
	}
	if err := startRiverClient(ctx, db); err != nil {
		return nil, err
	}
	r := &Runner{db: db}
	runnerMu.Lock()
	active = r
	runnerMu.Unlock()
	return r, nil
}

// Stop shuts down River workers.
func (r *Runner) Stop(ctx context.Context) error {
	runnerMu.Lock()
	active = nil
	runnerMu.Unlock()
	return stopRiverClient(ctx)
}

func publishProgress(topic, operationID, status string, extra map[string]any) {
	payload := map[string]any{
		"operation_id": operationID,
		"status":       status,
	}
	for k, v := range extra {
		payload[k] = v
	}
	ws.Default().Publish(topic, ws.NewEnvelope(ws.TypeOperationProgress, topic, payload))
}

// EnqueueConfigReload runs config reload asynchronously with WS progress phases.
func EnqueueConfigReload(ctx context.Context, operationID string) error {
	if operationID == "" {
		operationID = uuid.NewString()
	}
	if !rememberOperation("config.reload:" + operationID) {
		return nil
	}
	return insertJob(ctx, ConfigReloadArgs{OperationID: operationID})
}

// EnqueueSecretRotate runs secret rotation asynchronously with WS progress.
func EnqueueSecretRotate(ctx context.Context, operationID, secretKey string) error {
	if operationID == "" {
		operationID = uuid.NewString()
	}
	if !rememberOperation("secret.rotate:" + operationID) {
		return nil
	}
	return insertJob(ctx, SecretRotateArgs{
		OperationID: operationID,
		SecretKey:   secretKey,
	})
}

// EnqueueWebhookDelivery POSTs to target asynchronously with SSRF guards.
func EnqueueWebhookDelivery(ctx context.Context, operationID, targetURL string) error {
	if operationID == "" {
		operationID = uuid.NewString()
	}
	if err := assertSafeWebhookTarget(mustParseURL(targetURL)); err != nil {
		return err
	}
	if !rememberOperation("webhook.deliver:" + operationID) {
		return nil
	}
	return insertJob(ctx, WebhookDeliverArgs{
		OperationID: operationID,
		TargetURL:   targetURL,
	})
}

func mustParseURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		return &url.URL{}
	}
	return u
}

// DeliverWebhook POSTs to target with resolve-then-block SSRF guard.
func DeliverWebhook(ctx context.Context, targetURL string) error {
	u, err := url.Parse(targetURL)
	if err != nil {
		return err
	}
	if err := assertSafeWebhookTarget(u); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, strings.NewReader(`{"test":true}`))
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if err := assertSafeWebhookTarget(req.URL); err != nil {
				return err
			}
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook status %d", resp.StatusCode)
	}
	return nil
}

func assertSafeWebhookTarget(u *url.URL) error {
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("webhook target blocked")
	}
	if ip := net.ParseIP(host); ip != nil {
		if blockedIP(ip) {
			return fmt.Errorf("webhook target blocked")
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(context.Background(), host)
	if err != nil {
		return fmt.Errorf("webhook resolve failed")
	}
	for _, addr := range ips {
		if blockedIP(addr.IP) {
			return fmt.Errorf("webhook target blocked")
		}
	}
	return nil
}

func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

// LogSkip logs when workers are unavailable.
func LogSkip() {
	slog.Warn("background workers unavailable without DATABASE_URL")
}

// Available reports whether async jobs can run.
func Available() bool {
	runnerMu.Lock()
	defer runnerMu.Unlock()
	return active != nil
}
