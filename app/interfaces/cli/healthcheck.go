package cli

import (
	"fmt"
	"net/http"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/cli/ui"
	"github.com/spf13/cobra"
)

func newHealthcheckCmd(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "healthcheck",
		Short: "Probe /healthz on the configured server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := config.Load(*configPath)
			if err != nil {
				return err
			}

			url := fmt.Sprintf("http://%s/healthz", result.Config.Address())
			client := &http.Client{Timeout: 5 * time.Second}

			resp, err := client.Get(url)
			if err != nil {
				return fmt.Errorf("healthcheck GET %s: %w", url, err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("healthcheck GET %s: unexpected status %d", url, resp.StatusCode)
			}

			ui.PrintSuccess(cmd.OutOrStdout(), "healthcheck %s", ui.StyleAccent(url))
			return nil
		},
	}
}
