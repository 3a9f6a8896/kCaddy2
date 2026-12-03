package clientcli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
)

// credentials is the on-disk credential store (~/.kcaddy/credentials.json).
type credentials struct {
	ServerURL    string    `json:"server_url"`
	RefreshToken string    `json:"refresh_token"`
	SavedAt      time.Time `json:"saved_at"`
}

const credsFileName = "credentials.json"

func credsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".kcaddy", credsFileName), nil
}

// loadCreds reads credentials from disk. Returns nil if not present.
func loadCreds() (*credentials, error) {
	path, err := credsPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Reject if path is a symlink (prevents symlink attacks).
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("credentials file %s is a symlink; refusing to read", path)
	}
	var c credentials
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("malformed credentials: %w", err)
	}
	return &c, nil
}

// saveCreds writes credentials atomically with mode 0600.
func saveCreds(c *credentials) error {
	path, err := credsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Symlink check: refuse to write if the target path is a symlink.
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("credentials path %s is a symlink; refusing to overwrite", path)
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	// Atomic write: O_CREATE|O_TRUNC with mode 0600.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func removeCreds() error {
	path, err := credsPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// newAuthCmd builds the `kcaddy auth` subcommand tree.
func newAuthCmd(server *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage API credentials",
	}
	cmd.AddCommand(newAuthLoginCmd(server))
	cmd.AddCommand(newAuthLogoutCmd())
	cmd.AddCommand(newAuthStatusCmd())
	return cmd
}

func newAuthLoginCmd(server *string) *cobra.Command {
	var apiKey string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Exchange an API key for a stored refresh token",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if apiKey == "" {
				return fmt.Errorf("--api-key is required")
			}
			if *server == "" {
				return fmt.Errorf("--server is required for auth login " +
					"(the local kcaddy-agent UDS control socket does not require authentication)")
			}
			url := *server + "/api/v1/auth/token"
			payload, _ := json.Marshal(map[string]string{"api_key": apiKey})

			resp, err := http.Post(url, "application/json", bytes.NewReader(payload)) //nolint:gosec
			if err != nil {
				return fmt.Errorf("login: %w", err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("login failed (%d): %s", resp.StatusCode, body)
			}

			var result struct {
				RefreshToken string `json:"refresh_token"`
			}
			if err := json.Unmarshal(body, &result); err != nil {
				return fmt.Errorf("parse response: %w", err)
			}
			if result.RefreshToken == "" {
				return fmt.Errorf("server returned empty refresh_token")
			}

			c := &credentials{
				ServerURL:    *server,
				RefreshToken: result.RefreshToken,
				SavedAt:      time.Now().UTC(),
			}
			if err := saveCreds(c); err != nil {
				return fmt.Errorf("save credentials: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Authenticated. Credentials saved.")
			return nil
		},
	}
	cmd.Flags().StringVar(&apiKey, "api-key", "", "Plaintext API key secret (required)")
	_ = cmd.MarkFlagRequired("api-key")
	return cmd
}

func newAuthLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove stored credentials",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := removeCreds(); err != nil {
				return fmt.Errorf("logout: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Credentials removed.")
			return nil
		},
	}
}

func newAuthStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show stored credential status",
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := loadCreds()
			if err != nil {
				return fmt.Errorf("status: %w", err)
			}
			if c == nil {
				fmt.Fprintln(cmd.OutOrStdout(), "Not authenticated (no credentials found).")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Server:   %s\nSaved at: %s\n",
				c.ServerURL, c.SavedAt.Format(time.RFC3339))
			return nil
		},
	}
}
