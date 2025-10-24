package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgElephant/pgControlPlane/pkg/config"
)

type Database struct {
	pool *pgxpool.Pool
}

// New creates a new database connection pool
func New(cfg *config.DatabaseConfig) (*Database, error) {
	poolConfig, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database URL: %w", err)
	}

	poolConfig.MaxConns = int32(cfg.MaxConnections)
	poolConfig.MinConns = int32(cfg.MaxIdleConnections)
	poolConfig.MaxConnLifetime = time.Hour
	poolConfig.MaxConnIdleTime = 30 * time.Minute
	poolConfig.HealthCheckPeriod = time.Minute
	poolConfig.ConnConfig.ConnectTimeout = cfg.ConnectionTimeout

	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Database{pool: pool}, nil
}

// Pool returns the underlying connection pool
func (db *Database) Pool() *pgxpool.Pool {
	return db.pool
}

// Close closes the database connection pool
func (db *Database) Close() {
	db.pool.Close()
}

// Health checks if the database is healthy
func (db *Database) Health(ctx context.Context) error {
	return db.pool.Ping(ctx)
}

// RunMigrations runs database migrations
func (db *Database) RunMigrations(ctx context.Context, migrationsPath string) error {
	// This will be implemented with a migration tool like golang-migrate
	// For now, we'll create the schema manually

	// Create extension for UUID generation
	if _, err := db.pool.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`); err != nil {
		return fmt.Errorf("failed to create uuid extension: %w", err)
	}

	// Create clusters table
	if _, err := db.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS clusters (
			id TEXT PRIMARY KEY DEFAULT uuid_generate_v4()::text,
			name TEXT NOT NULL UNIQUE,
			region TEXT NOT NULL,
			postgres_version TEXT NOT NULL,
			replication_mode TEXT NOT NULL,
			auto_failover BOOLEAN NOT NULL DEFAULT true,
			auto_healing BOOLEAN NOT NULL DEFAULT true,
			backup_enabled BOOLEAN NOT NULL DEFAULT true,
			maintenance_window TEXT,
			tags JSONB,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			status TEXT NOT NULL DEFAULT 'unknown',
			health_score FLOAT NOT NULL DEFAULT 0
		)
	`); err != nil {
		return fmt.Errorf("failed to create clusters table: %w", err)
	}

	// Create nodes table
	if _, err := db.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS nodes (
			id TEXT PRIMARY KEY DEFAULT uuid_generate_v4()::text,
			cluster_id TEXT NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			role TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'unknown',
			priority INTEGER NOT NULL DEFAULT 100,
			replication_lag_ms BIGINT NOT NULL DEFAULT 0,
			last_health_check TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			agent_addr TEXT,
			agent_version TEXT,
			postgres_version TEXT,
			data_directory TEXT,
			config_file TEXT,
			max_connections INTEGER,
			current_connections INTEGER,
			cpu_usage FLOAT,
			memory_usage FLOAT,
			disk_usage FLOAT,
			tags JSONB,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			health_score FLOAT NOT NULL DEFAULT 0,
			UNIQUE(cluster_id, host, port)
		)
	`); err != nil {
		return fmt.Errorf("failed to create nodes table: %w", err)
	}

	// Create agents table
	if _, err := db.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS agents (
			id TEXT PRIMARY KEY DEFAULT uuid_generate_v4()::text,
			node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
			address TEXT NOT NULL,
			version TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'active',
			last_seen TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			last_command TEXT,
			metadata JSONB,
			registered_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			UNIQUE(node_id)
		)
	`); err != nil {
		return fmt.Errorf("failed to create agents table: %w", err)
	}

	// Create backups table
	if _, err := db.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS backups (
			id TEXT PRIMARY KEY DEFAULT uuid_generate_v4()::text,
			cluster_id TEXT NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,
			node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
			type TEXT NOT NULL,
			status TEXT NOT NULL,
			start_time TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			end_time TIMESTAMP WITH TIME ZONE,
			size_bytes BIGINT NOT NULL DEFAULT 0,
			wal_start TEXT,
			wal_end TEXT,
			backup_label TEXT,
			compression BOOLEAN NOT NULL DEFAULT true,
			location TEXT,
			metadata JSONB,
			error TEXT,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("failed to create backups table: %w", err)
	}

	// Create events table
	if _, err := db.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY DEFAULT uuid_generate_v4()::text,
			cluster_id TEXT NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,
			node_id TEXT REFERENCES nodes(id) ON DELETE SET NULL,
			type TEXT NOT NULL,
			severity TEXT NOT NULL,
			message TEXT NOT NULL,
			details JSONB,
			actor TEXT NOT NULL,
			timestamp TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("failed to create events table: %w", err)
	}

	// Create configurations table
	if _, err := db.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS configurations (
			id TEXT PRIMARY KEY DEFAULT uuid_generate_v4()::text,
			cluster_id TEXT NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,
			version INTEGER NOT NULL,
			parameters JSONB NOT NULL,
			applied_at TIMESTAMP WITH TIME ZONE,
			created_by TEXT NOT NULL,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
			status TEXT NOT NULL DEFAULT 'pending',
			UNIQUE(cluster_id, version)
		)
	`); err != nil {
		return fmt.Errorf("failed to create configurations table: %w", err)
	}

	// Create indexes
	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_nodes_cluster_id ON nodes(cluster_id)",
		"CREATE INDEX IF NOT EXISTS idx_nodes_role ON nodes(role)",
		"CREATE INDEX IF NOT EXISTS idx_nodes_status ON nodes(status)",
		"CREATE INDEX IF NOT EXISTS idx_agents_node_id ON agents(node_id)",
		"CREATE INDEX IF NOT EXISTS idx_agents_last_seen ON agents(last_seen)",
		"CREATE INDEX IF NOT EXISTS idx_backups_cluster_id ON backups(cluster_id)",
		"CREATE INDEX IF NOT EXISTS idx_backups_status ON backups(status)",
		"CREATE INDEX IF NOT EXISTS idx_events_cluster_id ON events(cluster_id)",
		"CREATE INDEX IF NOT EXISTS idx_events_timestamp ON events(timestamp)",
		"CREATE INDEX IF NOT EXISTS idx_configurations_cluster_id ON configurations(cluster_id)",
	}

	for _, idx := range indexes {
		if _, err := db.pool.Exec(ctx, idx); err != nil {
			return fmt.Errorf("failed to create index: %w", err)
		}
	}

	return nil
}
