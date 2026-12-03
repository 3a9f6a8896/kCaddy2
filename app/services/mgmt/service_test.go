package mgmt_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/stretchr/testify/require"
)

func TestWizardRoundTrip(t *testing.T) {
	dir := t.TempDir()
	svc, err := mgmt.New(filepath.Join(dir, "mgmt"))
	require.NoError(t, err)

	d, err := svc.GetWizardDraft(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, d.ID)
	d.Title = "t1"
	out, err := svc.PutWizardDraft(context.Background(), d)
	require.NoError(t, err)
	require.Equal(t, d.Version+1, out.Version)

	again, err := svc.GetWizardDraft(context.Background())
	require.NoError(t, err)
	require.Equal(t, "t1", again.Title)
}

func TestLogsSeeded(t *testing.T) {
	svc, err := mgmt.New(t.TempDir())
	require.NoError(t, err)
	rows, _, err := svc.ListLogs(context.Background(), mgmt.ListLogsFilter{})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rows), 3)
	_, err = svc.GetLog(context.Background(), rows[0].ID)
	require.NoError(t, err)
}
