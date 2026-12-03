package cli

import (
	"fmt"
	"os"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/cli/ui"
	"github.com/3a9f6a8896/kcaddy2/app/services/dbseed"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/spf13/cobra"
)

func newDBCmd(configPath *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "db",
		Short: "Database maintenance commands",
	}
	cmd.AddCommand(newDBSeedCmd(configPath))
	return cmd
}

func newDBSeedCmd(configPath *string) *cobra.Command {
	var only string
	var force bool

	cmd := &cobra.Command{
		Use:   "seed",
		Short: "Seed PostgreSQL with demo data (dev only)",
		Long:  "Idempotently inserts MSW-aligned users, engagements, logs, and settings fixtures.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if os.Getenv("KCADDY_ENV") == "production" && !force {
				return fmt.Errorf("refusing to seed in production (use --force to override)")
			}

			result, err := config.Load(*configPath)
			if err != nil {
				return err
			}
			if result.Config.Database.URL == "" {
				return fmt.Errorf("DATABASE_URL is required for db seed")
			}

			ctx := cmd.Context()
			cfg := result.Config

			if err := store.RequirePostgresDSN(cfg.Database.URL); err != nil {
				return err
			}

			if cfg.Database.MigrateOnStart {
				if err := store.Migrate(ctx, cfg.Database.URL); err != nil {
					return fmt.Errorf("db migrate: %w", err)
				}
			}

			maxConns := cfg.Database.MaxConns
			if maxConns <= 0 {
				maxConns = 10
			}
			db, err := store.Open(ctx, cfg.Database.URL, maxConns)
			if err != nil {
				return fmt.Errorf("db open: %w", err)
			}
			defer db.Close()

			domains, err := dbseed.ParseDomains(only)
			if err != nil {
				return err
			}

			if err := dbseed.SeedAll(ctx, db, dbseed.Options{Only: domains}); err != nil {
				return err
			}

			ui.PrintInfo(cmd.OutOrStdout(), "database seed complete")
			return nil
		},
	}

	cmd.Flags().StringVar(&only, "only", "", "comma-separated domains: users,engagements,logs,settings")
	cmd.Flags().BoolVar(&force, "force", false, "allow seed in production")
	return cmd
}
