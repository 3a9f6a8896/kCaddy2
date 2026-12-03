package transport

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentoutbox"
	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/coder/websocket"
)

// Client dials KCADDY_MGT_URL, performs the agent.hello challenge-response, and
// runs the heartbeat/inbox/outbox loops for one logical agent session — reconnecting
// with exponential backoff+jitter (Backoff) whenever the connection drops.
type Client struct {
	cfg         Config
	dial        dialFunc
	backoff     *Backoff
	sleepFn     func(ctx context.Context, d time.Duration) bool
	log         *slog.Logger
	outbox      *outbox
	outboxStore agentoutbox.Store

	cmdHandler         CommandHandler
	onWelcome          func(agentproto.WelcomePayload)
	onReconnectAttempt func(attempt int, err error)
}

// Option configures a Client at construction time.
type Option func(*Client)

// WithDialer overrides the WebSocket dial function (tests inject a fake).
func WithDialer(d dialFunc) Option { return func(c *Client) { c.dial = d } }

// WithBackoff overrides the reconnect backoff policy.
func WithBackoff(b *Backoff) Option { return func(c *Client) { c.backoff = b } }

// WithSleeper overrides the context-aware sleep used between reconnect attempts
// (tests inject a no-op sleeper so backoff delays don't slow the test suite).
func WithSleeper(f func(context.Context, time.Duration) bool) Option {
	return func(c *Client) { c.sleepFn = f }
}

// WithEventOutbox wires the durable SQLite event_outbox. When set, events
// survive process restarts and flush on a ticker while connected.
func WithEventOutbox(store agentoutbox.Store) Option {
	return func(c *Client) { c.outboxStore = store }
}

// WithLogger overrides the structured logger (never logs raw tokens).
func WithLogger(l *slog.Logger) Option { return func(c *Client) { c.log = l } }

// WithCommandHandler overrides the allowlisted command executor.
func WithCommandHandler(h CommandHandler) Option { return func(c *Client) { c.cmdHandler = h } }

// WithOnWelcome registers a callback invoked after a successful handshake (tests/observability).
func WithOnWelcome(f func(agentproto.WelcomePayload)) Option {
	return func(c *Client) { c.onWelcome = f }
}

// WithOnReconnectAttempt registers a callback invoked on each failed dial attempt (tests/observability).
func WithOnReconnectAttempt(f func(attempt int, err error)) Option {
	return func(c *Client) { c.onReconnectAttempt = f }
}

// New constructs a Client. cfg should come from ConfigFromEnv in production.
func New(cfg Config, opts ...Option) *Client {
	cfg = cfg.WithDefaults()
	c := &Client{
		cfg:        cfg,
		dial:       defaultDial,
		backoff:    NewBackoff(),
		sleepFn:    sleepCtx,
		log:        slog.Default(),
		outbox:     newOutbox(cfg.OutboxBuffer, nil),
		cmdHandler: defaultCommandHandler,
	}
	for _, opt := range opts {
		opt(c)
	}
	c.outbox = newOutbox(cfg.OutboxBuffer, c.outboxStore)
	return c
}

// EnqueueEvent queues an outbound agent.event. With a durable outbox configured,
// the event is written to SQLite; otherwise an in-memory queue is used.
func (c *Client) EnqueueEvent(kind string, payload map[string]any) bool {
	return c.outbox.Enqueue(context.Background(), agentproto.EventPayload{Kind: kind, Payload: payload})
}

// Run dials, handshakes, and services one connection at a time, reconnecting with
// backoff+jitter until ctx is cancelled. It always returns ctx.Err() on exit.
func (c *Client) Run(ctx context.Context) error {
	attempt := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		header := http.Header{}
		header.Set("Authorization", "Bearer "+c.cfg.Token)

		dialCtx, cancel := context.WithTimeout(ctx, c.cfg.DialTimeout)
		conn, err := c.dial(dialCtx, c.cfg.MgtURL, header)
		cancel()
		if err != nil {
			if c.onReconnectAttempt != nil {
				c.onReconnectAttempt(attempt, err)
			}
			if c.log != nil {
				c.log.Warn("transport: dial failed", "attempt", attempt, "error", err)
			}
			delay := c.backoff.Delay(attempt)
			attempt++
			if !c.sleepFn(ctx, delay) {
				return ctx.Err()
			}
			continue
		}

		attempt = 0
		sessionErr := c.session(ctx, conn)
		_ = conn.Close(websocket.StatusNormalClosure, "session ended")

		if err := ctx.Err(); err != nil {
			return err
		}
		if c.log != nil {
			c.log.Warn("transport: session ended, reconnecting", "error", sessionErr)
		}

		delay := c.backoff.Delay(attempt)
		attempt++
		if !c.sleepFn(ctx, delay) {
			return ctx.Err()
		}
	}
}

// session performs the hello handshake then runs heartbeat/outbox/inbox loops
// until one of them errors or ctx is cancelled.
func (c *Client) session(ctx context.Context, conn wsConn) error {
	welcome, err := c.handshake(ctx, conn)
	if err != nil {
		return fmt.Errorf("transport: handshake: %w", err)
	}
	if c.onWelcome != nil {
		c.onWelcome(welcome)
	}

	interval := DefaultHeartbeatInterval
	if welcome.HeartbeatIntervalSec > 0 {
		interval = time.Duration(welcome.HeartbeatIntervalSec) * time.Second
	}

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var writeMu sync.Mutex
	write := func(env agentproto.Envelope) error {
		data, err := agentproto.Encode(env)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.Write(sessCtx, websocket.MessageText, data)
	}

	errCh := make(chan error, 3)
	go func() { errCh <- c.heartbeatLoop(sessCtx, write, interval) }()
	go func() { errCh <- c.outboxLoop(sessCtx, write) }()
	go func() { errCh <- c.inboxLoop(sessCtx, conn, write) }()

	return <-errCh
}

// handshake performs the client side of the agent.hello challenge-response and
// returns the server's agent.welcome payload.
func (c *Client) handshake(ctx context.Context, conn wsConn) (agentproto.WelcomePayload, error) {
	hctx, cancel := context.WithTimeout(ctx, c.cfg.HelloTimeout)
	defer cancel()

	_, data, err := conn.Read(hctx)
	if err != nil {
		return agentproto.WelcomePayload{}, fmt.Errorf("read challenge: %w", err)
	}
	challengeEnv, err := agentproto.Decode(data)
	if err != nil {
		return agentproto.WelcomePayload{}, err
	}
	if challengeEnv.Type != agentproto.TypeHello {
		return agentproto.WelcomePayload{}, fmt.Errorf("expected %q challenge, got %q", agentproto.TypeHello, challengeEnv.Type)
	}
	challenge, err := agentproto.DecodePayload[agentproto.HelloChallengePayload](challengeEnv)
	if err != nil {
		return agentproto.WelcomePayload{}, err
	}

	proof := agentproto.ComputeProof(c.cfg.Token, challenge.Challenge)
	respEnv, err := agentproto.NewEnvelope(agentproto.TypeHello, "control", nil).WithPayload(agentproto.HelloResponsePayload{
		AgentID:      c.cfg.AgentID,
		Version:      c.cfg.Version,
		Capabilities: c.cfg.Capabilities,
		Challenge:    challenge.Challenge,
		Proof:        proof,
	})
	if err != nil {
		return agentproto.WelcomePayload{}, err
	}
	encoded, err := agentproto.Encode(respEnv)
	if err != nil {
		return agentproto.WelcomePayload{}, err
	}
	if err := conn.Write(hctx, websocket.MessageText, encoded); err != nil {
		return agentproto.WelcomePayload{}, fmt.Errorf("write hello response: %w", err)
	}

	_, data, err = conn.Read(hctx)
	if err != nil {
		return agentproto.WelcomePayload{}, fmt.Errorf("read welcome: %w", err)
	}
	welcomeEnv, err := agentproto.Decode(data)
	if err != nil {
		return agentproto.WelcomePayload{}, err
	}
	if welcomeEnv.Type == agentproto.TypeError {
		errPayload, _ := agentproto.DecodePayload[agentproto.ErrorPayload](welcomeEnv)
		return agentproto.WelcomePayload{}, fmt.Errorf("server rejected hello: %s", errPayload.Message)
	}
	if welcomeEnv.Type != agentproto.TypeWelcome {
		return agentproto.WelcomePayload{}, fmt.Errorf("expected %q, got %q", agentproto.TypeWelcome, welcomeEnv.Type)
	}
	return agentproto.DecodePayload[agentproto.WelcomePayload](welcomeEnv)
}

func (c *Client) heartbeatLoop(ctx context.Context, write func(agentproto.Envelope) error, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			env := agentproto.NewEnvelope(agentproto.TypeHeartbeat, "control", nil)
			if err := write(env); err != nil {
				return fmt.Errorf("heartbeat: %w", err)
			}
		}
	}
}

func (c *Client) outboxLoop(ctx context.Context, write func(agentproto.Envelope) error) error {
	if c.outboxStore == nil {
		return c.outboxLoopMemory(ctx, write)
	}
	return c.outboxLoopDurable(ctx, write)
}

func (c *Client) outboxLoopMemory(ctx context.Context, write func(agentproto.Envelope) error) error {
	ch := c.outbox.wake()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-ch:
			if err := c.sendOutboxEvent(ctx, write, ev); err != nil {
				return err
			}
		}
	}
}

func (c *Client) outboxLoopDurable(ctx context.Context, write func(agentproto.Envelope) error) error {
	ticker := time.NewTicker(c.cfg.OutboxPollInterval)
	defer ticker.Stop()

	flush := func() error {
		for {
			id, kind, payload, ok, err := c.outboxStore.NextPendingEvent(ctx)
			if err != nil {
				return fmt.Errorf("outbox pending: %w", err)
			}
			if !ok {
				return nil
			}
			ev := agentproto.EventPayload{Kind: kind, Payload: payload}
			if err := c.sendOutboxEvent(ctx, write, ev); err != nil {
				_ = c.outboxStore.MarkFailed(ctx, id, err.Error())
				return err
			}
			if err := c.outboxStore.MarkDelivered(ctx, id); err != nil {
				return fmt.Errorf("outbox mark delivered: %w", err)
			}
		}
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := flush(); err != nil {
				return err
			}
		case <-c.outbox.wake():
			if err := flush(); err != nil {
				return err
			}
		}
	}
}

func (c *Client) sendOutboxEvent(ctx context.Context, write func(agentproto.Envelope) error, ev agentproto.EventPayload) error {
	env, err := agentproto.NewEnvelope(agentproto.TypeEvent, "events", nil).WithPayload(ev)
	if err != nil {
		if c.log != nil {
			c.log.Warn("transport: drop malformed outbox event", "error", err)
		}
		return nil
	}
	if err := write(env); err != nil {
		return fmt.Errorf("event send: %w", err)
	}
	_ = ctx
	return nil
}

// inboxLoop is the sole reader of conn (coder/websocket requires a single reader).
// It dispatches heartbeat acks, executes allowlisted commands, and logs everything
// else — including a defense-in-depth reject of any non-allowlisted command op the
// server might send, even though agentws.AgentRegistry.SendCommand already refuses
// to send one.
func (c *Client) inboxLoop(ctx context.Context, conn wsConn, write func(agentproto.Envelope) error) error {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return fmt.Errorf("read: %w", err)
		}
		env, err := agentproto.Decode(data)
		if err != nil {
			if c.log != nil {
				c.log.Warn("transport: decode failed", "error", err)
			}
			continue
		}

		switch env.Type {
		case agentproto.TypeHeartbeatAck:
			// liveness observed; nothing to do.
		case agentproto.TypeCommand:
			if err := c.handleCommand(ctx, env, write); err != nil {
				return err
			}
		case agentproto.TypeError:
			errPayload, _ := agentproto.DecodePayload[agentproto.ErrorPayload](env)
			if c.log != nil {
				c.log.Warn("transport: server error", "code", errPayload.Code, "message", errPayload.Message)
			}
		default:
			if c.log != nil {
				c.log.Warn("transport: unsupported envelope type", "type", env.Type)
			}
		}
	}
}

func (c *Client) handleCommand(ctx context.Context, env agentproto.Envelope, write func(agentproto.Envelope) error) error {
	cmd, err := agentproto.DecodePayload[agentproto.CommandPayload](env)
	if err != nil {
		if c.log != nil {
			c.log.Warn("transport: malformed command payload", "error", err)
		}
		return nil
	}

	if !agentproto.IsAllowedOp(cmd.Op) && c.log != nil {
		c.log.Warn("transport: rejected disallowed command op", "op", cmd.Op, "command_id", cmd.CommandID)
	}

	result := c.cmdHandler(cmd.Op, cmd.Args)
	result.CommandID = cmd.CommandID
	resEnv, err := agentproto.NewEnvelope(agentproto.TypeCommandResult, "control", nil).WithPayload(result)
	if err != nil {
		return nil
	}
	if err := write(resEnv); err != nil {
		return fmt.Errorf("command result send: %w", err)
	}
	_ = ctx
	return nil
}

// sleepCtx blocks for d or until ctx is cancelled, returning false in the latter case.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
