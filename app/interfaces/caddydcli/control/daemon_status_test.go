package control

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyproc"
	"github.com/stretchr/testify/require"
)

// staticProc is a fixed Status snapshot for same-package Status mapping tests.
type staticProc struct {
	st caddyproc.Status
}

func (s *staticProc) Start(context.Context, string) error  { return nil }
func (s *staticProc) Reload(context.Context, string) error { return nil }
func (s *staticProc) Stop(time.Duration) error             { return nil }
func (s *staticProc) Status() caddyproc.Status             { return s.st }

func TestDaemonStatus_RunningWithLastErrorDowngradesToDegraded(t *testing.T) {
	d := &Daemon{
		ConfigPath: filepath.Join(t.TempDir(), "kcaddy.yaml"),
		Proc:       &staticProc{st: caddyproc.Status{Running: false, PID: 0}},
		state:      "running",
		lastError:  "prior ops error",
	}
	st := d.Status("unix://test")
	require.Equal(t, "degraded", st.State)
	require.Zero(t, st.CaddyPID)
	require.Equal(t, "prior ops error", st.LastError)
	require.Equal(t, "degraded", d.state)
}

func TestDaemonStatus_StartingWithoutErrorDowngradesToStopped(t *testing.T) {
	d := &Daemon{
		ConfigPath: filepath.Join(t.TempDir(), "kcaddy.yaml"),
		Proc:       &staticProc{st: caddyproc.Status{Running: false, PID: 0}},
		state:      "starting",
	}
	st := d.Status("")
	require.Equal(t, "stopped", st.State)
	require.Zero(t, st.CaddyPID)
}
