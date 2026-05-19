// GoEdge — A production-style reverse proxy and load balancer.
//
// This is the application entry point. Following Go convention,
// main.go is kept minimal — it only initializes Cobra and delegates
// to the command handlers.
package main

import (
	"fmt"
	"os"

	"github.com/hemang1404/goedge/internal/config"
	"github.com/hemang1404/goedge/internal/server"
	"github.com/spf13/cobra"
)

var (
	// Version is set at build time via ldflags
	version   = "dev"
	cfgFile   string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "goedge",
		Short: "GoEdge — Production reverse proxy and load balancer",
		Long: `GoEdge is a production-style reverse proxy and load balancer written in Go.

It supports multiple load balancing strategies, active health checking,
automatic retries, Prometheus metrics, and structured logging.`,
	}

	// Global flags available to all subcommands
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file path (default: configs/goedge.yaml)")

	// Add subcommands
	rootCmd.AddCommand(serveCmd())
	rootCmd.AddCommand(versionCmd())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// serveCmd creates the 'serve' subcommand that starts the proxy server.
func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start the GoEdge reverse proxy server",
		Long: `Start the GoEdge reverse proxy server with the specified configuration.

The server will:
  - Load configuration from YAML
  - Initialize the backend pool
  - Start health checking goroutines
  - Begin accepting HTTP traffic
  - Handle graceful shutdown on SIGINT/SIGTERM`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Determine config path
			configPath := cfgFile
			if configPath == "" {
				configPath = "configs/goedge.yaml"
			}

			// Load and validate configuration
			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			// Create and start the server
			srv, err := server.New(cfg)
			if err != nil {
				return fmt.Errorf("failed to create server: %w", err)
			}

			return srv.Start()
		},
	}
}

// versionCmd creates the 'version' subcommand.
func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the GoEdge version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("GoEdge %s\n", version)
		},
	}
}
