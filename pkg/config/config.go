package config

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Server        ServerConfig        `mapstructure:"server"`
	Database      DatabaseConfig      `mapstructure:"database"`
	Security      SecurityConfig      `mapstructure:"security"`
	Reconciler    ReconcilerConfig    `mapstructure:"reconciler"`
	Agents        AgentsConfig        `mapstructure:"agents"`
	Observability ObservabilityConfig `mapstructure:"observability"`
	Features      FeaturesConfig      `mapstructure:"features"`
}

type ServerConfig struct {
	HTTPPort     int           `mapstructure:"http_port"`
	GRPCPort     int           `mapstructure:"grpc_port"`
	WSPort       int           `mapstructure:"ws_port"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
}

type DatabaseConfig struct {
	URL                string        `mapstructure:"url"`
	MaxConnections     int           `mapstructure:"max_connections"`
	MaxIdleConnections int           `mapstructure:"max_idle_connections"`
	ConnectionTimeout  time.Duration `mapstructure:"connection_timeout"`
	MigrationsPath     string        `mapstructure:"migrations_path"`
}

type SecurityConfig struct {
	JWT  JWTConfig  `mapstructure:"jwt"`
	TLS  TLSConfig  `mapstructure:"tls"`
	RBAC RBACConfig `mapstructure:"rbac"`
}

type JWTConfig struct {
	Secret string        `mapstructure:"secret"`
	Expiry time.Duration `mapstructure:"expiry"`
}

type TLSConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	CertFile string `mapstructure:"cert_file"`
	KeyFile  string `mapstructure:"key_file"`
	CAFile   string `mapstructure:"ca_file"`
}

type RBACConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

type ReconcilerConfig struct {
	Interval                time.Duration `mapstructure:"interval"`
	PromotionTimeout        time.Duration `mapstructure:"promotion_timeout"`
	SafePromote             bool          `mapstructure:"safe_promote"`
	MaxConcurrentReconciles int           `mapstructure:"max_concurrent_reconciles"`
	ReplicationLagThreshold int64         `mapstructure:"replication_lag_threshold_ms"`
}

type AgentsConfig struct {
	TTL            time.Duration `mapstructure:"ttl"`
	PruneInterval  time.Duration `mapstructure:"prune_interval"`
	CommandTimeout time.Duration `mapstructure:"command_timeout"`
	MaxRetries     int           `mapstructure:"max_retries"`
}

type ObservabilityConfig struct {
	Logging LoggingConfig `mapstructure:"logging"`
	Metrics MetricsConfig `mapstructure:"metrics"`
	Tracing TracingConfig `mapstructure:"tracing"`
}

type LoggingConfig struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"` // json or text
}

type MetricsConfig struct {
	Enabled bool `mapstructure:"enabled"`
	Port    int  `mapstructure:"port"`
}

type TracingConfig struct {
	Enabled    bool    `mapstructure:"enabled"`
	Endpoint   string  `mapstructure:"endpoint"`
	SampleRate float64 `mapstructure:"sample_rate"`
}

type FeaturesConfig struct {
	AutoFailover         bool `mapstructure:"auto_failover"`
	AutoHealing          bool `mapstructure:"auto_healing"`
	ConfigDriftDetection bool `mapstructure:"config_drift_detection"`
	BackupOrchestration  bool `mapstructure:"backup_orchestration"`
}

// Load loads configuration from file and environment variables
func Load(configPath string) (*Config, error) {
	v := viper.New()

	// Set defaults
	setDefaults(v)

	// Load from config file
	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	}

	// Load from environment variables
	v.SetEnvPrefix("PGCP")
	v.AutomaticEnv()

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	// Server
	v.SetDefault("server.http_port", 8080)
	v.SetDefault("server.grpc_port", 9090)
	v.SetDefault("server.ws_port", 8081)
	v.SetDefault("server.read_timeout", 30*time.Second)
	v.SetDefault("server.write_timeout", 30*time.Second)

	// Database
	v.SetDefault("database.url", "postgres://localhost:5432/pgcontrolplane")
	v.SetDefault("database.max_connections", 100)
	v.SetDefault("database.max_idle_connections", 10)
	v.SetDefault("database.connection_timeout", 10*time.Second)
	v.SetDefault("database.migrations_path", "./migrations")

	// Security
	v.SetDefault("security.jwt.expiry", 24*time.Hour)
	v.SetDefault("security.tls.enabled", false)
	v.SetDefault("security.rbac.enabled", false)

	// Reconciler
	v.SetDefault("reconciler.interval", 30*time.Second)
	v.SetDefault("reconciler.promotion_timeout", 30*time.Second)
	v.SetDefault("reconciler.safe_promote", true)
	v.SetDefault("reconciler.max_concurrent_reconciles", 5)
	v.SetDefault("reconciler.replication_lag_threshold_ms", 10000)

	// Agents
	v.SetDefault("agents.ttl", 5*time.Minute)
	v.SetDefault("agents.prune_interval", 1*time.Minute)
	v.SetDefault("agents.command_timeout", 2*time.Minute)
	v.SetDefault("agents.max_retries", 3)

	// Observability
	v.SetDefault("observability.logging.level", "info")
	v.SetDefault("observability.logging.format", "json")
	v.SetDefault("observability.metrics.enabled", true)
	v.SetDefault("observability.metrics.port", 2112)
	v.SetDefault("observability.tracing.enabled", false)
	v.SetDefault("observability.tracing.sample_rate", 0.1)

	// Features
	v.SetDefault("features.auto_failover", true)
	v.SetDefault("features.auto_healing", true)
	v.SetDefault("features.config_drift_detection", true)
	v.SetDefault("features.backup_orchestration", true)
}
