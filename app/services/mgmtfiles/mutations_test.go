package mgmtfiles_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func validMutationCtx() mgmtfiles.MutationCtx {
	return mgmtfiles.MutationCtx{
		ClientIP:   "127.0.0.1",
		CSRFHeader: mgmtfiles.MgmtActionHeaderValue,
	}
}

func newMutationService(t *testing.T, base, redirectorPath string, opts ...mgmtfiles.ServiceOption) *mgmtfiles.Service {
	t.Helper()
	opts = append([]mgmtfiles.ServiceOption{
		mgmtfiles.WithListenHost("127.0.0.1"),
		mgmtfiles.WithLogger(zap.NewNop()),
		mgmtfiles.WithMutationRateLimit(1000),
	}, opts...)
	doc := &caddyconfig.Document{
		Paths: &caddyconfig.PathsConfig{Root: base, ConfigDir: "config", Log: "logs"},
	}
	reg, err := mgmtfiles.NewRootRegistry(redirectorPath, doc)
	require.NoError(t, err)
	return mgmtfiles.NewService(reg, opts...)
}

func TestMutations_TableSecurityAndErrors(t *testing.T) {
	t.Parallel()

	base, configDir, _, redirectorPath := testLayout(t)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "notes.txt"), []byte("hello"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(configDir, "filled"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "filled", "child.txt"), []byte("x"), 0o644))

	cases := []struct {
		name string
		opts []mgmtfiles.ServiceOption
		run  func(t *testing.T, svc *mgmtfiles.Service)
	}{
		{
			name: "upload conflict 409",
			run: func(t *testing.T, svc *mgmtfiles.Service) {
				ctx := validMutationCtx()
				_, err := svc.Upload(ctx, contract.Config, "config", "notes.txt", []byte("dup"))
				require.Error(t, err)
				assert.ErrorIs(t, err, mgmtfiles.ErrConflict)
			},
		},
		{
			name: "cross-root move 400",
			run: func(t *testing.T, svc *mgmtfiles.Service) {
				ctx := validMutationCtx()
				_, err := svc.Move(ctx, contract.Config, contract.Log, "config/notes.txt", "config/moved.txt")
				require.Error(t, err)
				assert.ErrorIs(t, err, mgmtfiles.ErrCrossRoot)
			},
		},
		{
			name: "non-empty dir delete 409",
			run: func(t *testing.T, svc *mgmtfiles.Service) {
				ctx := validMutationCtx()
				err := svc.Delete(ctx, contract.Config, "config/filled")
				require.Error(t, err)
				assert.ErrorIs(t, err, mgmtfiles.ErrConflict)
			},
		},
		{
			name: "csrf header missing 403",
			run: func(t *testing.T, svc *mgmtfiles.Service) {
				ctx := validMutationCtx()
				ctx.CSRFHeader = ""
				err := svc.Delete(ctx, contract.Config, "config/notes.txt")
				require.Error(t, err)
				assert.ErrorIs(t, err, mgmtfiles.ErrCSRFRequired)
			},
		},
		{
			name: "bind gate blocks mutations on non-loopback",
			opts: []mgmtfiles.ServiceOption{mgmtfiles.WithListenHost("0.0.0.0")},
			run: func(t *testing.T, svc *mgmtfiles.Service) {
				ctx := validMutationCtx()
				err := svc.Delete(ctx, contract.Config, "config/notes.txt")
				require.Error(t, err)
				assert.ErrorIs(t, err, mgmtfiles.ErrMutationBindDenied)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newMutationService(t, base, redirectorPath, tc.opts...)
			tc.run(t, svc)
		})
	}
}

func TestMutations_HappyPaths(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "edit.txt"), []byte("v1"), 0o644))
	svc := newMutationService(t, base, redirectorPath)
	ctx := validMutationCtx()

	entry, err := svc.Write(ctx, contract.Config, "config/edit.txt", contract.Utf8, "v2")
	require.NoError(t, err)
	assert.Equal(t, "edit.txt", entry.Name)

	created, err := svc.Create(ctx, contract.Config, "config/newdir", contract.Dir)
	require.NoError(t, err)
	assert.Equal(t, contract.Dir, created.Kind)

	uploaded, err := svc.Upload(ctx, contract.Config, "config/newdir", "uploaded.txt", []byte("up"))
	require.NoError(t, err)
	assert.Equal(t, "uploaded.txt", uploaded.Name)

	dup, err := svc.Duplicate(ctx, contract.Config, "config/edit.txt", "config/edit-copy.txt")
	require.NoError(t, err)
	assert.Equal(t, "edit-copy.txt", dup.Name)

	moved, err := svc.Move(ctx, contract.Config, contract.Config, "config/edit-copy.txt", "config/renamed.txt")
	require.NoError(t, err)
	assert.Equal(t, "renamed.txt", moved.Name)

	require.NoError(t, svc.Delete(ctx, contract.Config, "config/renamed.txt"))
}

func TestMutations_RateLimit429(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "a.txt"), []byte("a"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "b.txt"), []byte("b"), 0o644))

	svc := newMutationService(t, base, redirectorPath, mgmtfiles.WithMutationRateLimit(0.001))
	ctx := validMutationCtx()

	require.NoError(t, svc.Delete(ctx, contract.Config, "config/a.txt"))
	err := svc.Delete(ctx, contract.Config, "config/b.txt")
	require.Error(t, err)
	assert.ErrorIs(t, err, mgmtfiles.ErrRateLimited)
}

func TestMutations_AuditLogFields(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "audit.txt"), []byte("x"), 0o644))

	core, observed := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	svc := newMutationService(t, base, redirectorPath, mgmtfiles.WithLogger(logger))
	ctx := validMutationCtx()

	require.NoError(t, svc.Delete(ctx, contract.Config, "config/audit.txt"))
	entries := observed.FilterMessage("mgmtfiles mutation").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	assert.Equal(t, "delete", fields["op"])
	assert.Equal(t, "config", fields["root"])
	assert.Equal(t, "config/audit.txt", fields["rel_path"])
	assert.Equal(t, "success", fields["outcome"])
	assert.Equal(t, "127.0.0.1", fields["client_ip"])
}

func TestMutations_WriteAtomic(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	path := filepath.Join(configDir, "atomic.txt")
	require.NoError(t, os.WriteFile(path, []byte("before"), 0o644))
	svc := newMutationService(t, base, redirectorPath)
	ctx := validMutationCtx()

	_, err := svc.Write(ctx, contract.Config, "config/atomic.txt", contract.Utf8, "after")
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "after", string(data))
}

func TestMutations_ProtectedDeleteForbidden(t *testing.T) {
	t.Parallel()
	base, _, _, redirectorPath := testLayout(t)
	svc := newMutationService(t, base, redirectorPath)
	ctx := validMutationCtx()

	err := svc.Delete(ctx, contract.Config, "config/kcaddy.yaml")
	require.Error(t, err)
	assert.ErrorIs(t, err, mgmtfiles.ErrForbidden)
}
