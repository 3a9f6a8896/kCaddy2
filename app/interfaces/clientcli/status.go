package clientcli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/spf13/cobra"
)

// remoteDialTimeout bounds kcaddy's HTTP calls to a remote kcaddy-mgt.
const remoteDialTimeout = 5 * time.Second

// newStatusCmd builds `kcaddy status`. With no --server flag it talks to
// the local kcaddy-agent over the default UDS control socket (agent.sock);
// with --server it talks to remote kcaddy-mgt over HTTP instead.
// Caddy daemon status is `kcaddy caddy status` — do not overload this.
func newStatusCmd(server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show kcaddy-agent (local) or kcaddy-mgt (--server) status",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if *server != "" {
				return remoteStatus(ctx, cmd.OutOrStdout(), *server)
			}
			return localStatus(ctx, cmd.OutOrStdout())
		},
	}
}

func localStatus(ctx context.Context, out io.Writer) error {
	var status map[string]any
	if err := getLocalJSON(ctx, "/local/v1/status", &status); err != nil {
		return err
	}
	fmt.Fprintf(out, "kcaddy-agent (local)\nstatus:  %v\nversion: %v\n", status["status"], status["version"])
	return nil
}

func remoteStatus(ctx context.Context, out io.Writer, server string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+"/readyz", nil)
	if err != nil {
		return err
	}

	resp, err := (&http.Client{Timeout: remoteDialTimeout}).Do(req)
	if err != nil {
		return fmt.Errorf("remote status: %w", err)
	}
	defer resp.Body.Close()

	var status map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return fmt.Errorf("parse remote status: %w", err)
	}
	fmt.Fprintf(out, "kcaddy-mgt (%s)\nstatus:  %v\nstorage: %v\n", server, status["status"], status["storage"])
	return nil
}
