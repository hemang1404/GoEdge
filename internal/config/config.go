// Package config handles YAML-based configuration loading and validation
// for GoEdge. It uses Viper for flexible config management with support
// for file-based config, environment variable overrides, and defaults.
package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds the complete application configuration.
// All durations use time.Duration for type safety.
type Config struct {
	Server       ServerConfig       `mapstructure:"server"`
	LoadBalancer LoadBalancerConfig `mapstructure:"load_balancer"`
	HealthCheck  HealthCheckConfig  `mapstructure:"health_check"`
	Retry        RetryConfig        `mapstructure:"retry"`
	Backends     []BackendConfig    `mapstructure:"backends"`
	Logging      LoggingConfig      `mapstructure:"logging"`
}

// ServerConfig controls the HTTP server behavior.
// We expose read/write/idle timeouts separately because they protect
// against different failure modes:
//   - ReadTimeout: slow clients sending data
//   - WriteTimeout: slow backends or large responses
//   - IdleTimeout: keep-alive connection reuse limits
type ServerConfig struct {
	Port         int           `mapstructure:"port"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
	IdleTimeout  time.Duration `mapstructure:"idle_timeout"`
}

// LoadBalancerConfig defines the backend selection strategy.
// Supported strategies: "round_robin", "least_connections", "random".
type LoadBalancerConfig struct {
	Strategy string `mapstructure:"strategy"`
}

// HealthCheckConfig controls periodic backend health probing.
// The checker runs in a background goroutine with interval-based ticks.
type HealthCheckConfig struct {
	Enabled  bool          `mapstructure:"enabled"`
	Interval time.Duration `mapstructure:"interval"`
	Timeout  time.Duration `mapstructure:"timeout"`
	Path     string        `mapstructure:"path"`
}

// RetryConfig controls retry behavior when a backend request fails.
// MaxAttempts includes the initial attempt — so 3 means 1 try + 2 retries.
type RetryConfig struct {
	MaxAttempts int           `mapstructure:"max_attempts"`
	Delay       time.Duration `mapstructure:"delay"`
}

// BackendConfig represents a single upstream backend server URL.
type BackendConfig struct {
	URL string `mapstructure:"url"`
}

// LoggingConfig controls structured logging output.
type LoggingConfig struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"`
}

// setDefaults registers sensible default values for all config keys.
// These are overridden by config file values and environment variables.
func setDefaults() {
	viper.SetDefault("server.port", 8080)
	viper.SetDefault("server.read_timeout", "15s")
	viper.SetDefault("server.write_timeout", "15s")
	viper.SetDefault("server.idle_timeout", "60s")

	viper.SetDefault("load_balancer.strategy", "round_robin")

	viper.SetDefault("health_check.enabled", true)
	viper.SetDefault("health_check.interval", "10s")
	viper.SetDefault("health_check.timeout", "2s")
	viper.SetDefault("health_check.path", "/health")

	viper.SetDefault("retry.max_attempts", 3)
	viper.SetDefault("retry.delay", "100ms")

	viper.SetDefault("logging.level", "info")
	viper.SetDefault("logging.format", "json")
}

// Load reads configuration from the specified file path, applies defaults
// and environment variable overrides, and returns a validated Config struct.
//
// Configuration precedence (highest to lowest):
//  1. Environment variables (GOEDGE_ prefix)
//  2. Config file values
//  3. Defaults
func Load(path string) (*Config, error) {
	setDefaults()

	// Enable environment variable overrides with GOEDGE_ prefix.
	// e.g., GOEDGE_SERVER_PORT=9090 overrides server.port
	viper.SetEnvPrefix("GOEDGE")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	if path != "" {
		viper.SetConfigFile(path)
		if err := viper.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// validate ensures the loaded configuration is logically consistent.
// We fail fast on invalid config rather than discovering issues at runtime.
func validate(cfg *Config) error {
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535, got %d", cfg.Server.Port)
	}

	if len(cfg.Backends) == 0 {
		return fmt.Errorf("at least one backend must be configured")
	}

	for i, b := range cfg.Backends {
		if b.URL == "" {
			return fmt.Errorf("backends[%d].url must not be empty", i)
		}
	}

	validStrategies := map[string]bool{
		"round_robin":       true,
		"least_connections": true,
		"random":            true,
	}
	if !validStrategies[cfg.LoadBalancer.Strategy] {
		return fmt.Errorf("load_balancer.strategy must be one of: round_robin, least_connections, random; got %q", cfg.LoadBalancer.Strategy)
	}

	if cfg.Retry.MaxAttempts < 1 {
		return fmt.Errorf("retry.max_attempts must be at least 1, got %d", cfg.Retry.MaxAttempts)
	}

	if cfg.HealthCheck.Enabled {
		if cfg.HealthCheck.Interval <= 0 {
			return fmt.Errorf("health_check.interval must be positive")
		}
		if cfg.HealthCheck.Timeout <= 0 {
			return fmt.Errorf("health_check.timeout must be positive")
		}
	}

	return nil
}
