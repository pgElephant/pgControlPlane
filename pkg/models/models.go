package models

import (
	"time"
)

// Cluster represents a PostgreSQL cluster
type Cluster struct {
	ID                string            `json:"id" db:"id"`
	Name              string            `json:"name" db:"name"`
	Region            string            `json:"region" db:"region"`
	PostgresVersion   string            `json:"postgres_version" db:"postgres_version"`
	ReplicationMode   string            `json:"replication_mode" db:"replication_mode"` // sync, async
	AutoFailover      bool              `json:"auto_failover" db:"auto_failover"`
	AutoHealing       bool              `json:"auto_healing" db:"auto_healing"`
	BackupEnabled     bool              `json:"backup_enabled" db:"backup_enabled"`
	MaintenanceWindow string            `json:"maintenance_window" db:"maintenance_window"`
	Tags              map[string]string `json:"tags" db:"tags"`
	CreatedAt         time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at" db:"updated_at"`
	Status            string            `json:"status" db:"status"` // healthy, degraded, down
	HealthScore       float64           `json:"health_score" db:"health_score"`
}

// Node represents a PostgreSQL node in a cluster
type Node struct {
	ID                 string            `json:"id" db:"id"`
	ClusterID          string            `json:"cluster_id" db:"cluster_id"`
	Host               string            `json:"host" db:"host"`
	Port               int               `json:"port" db:"port"`
	Role               string            `json:"role" db:"role"` // primary, replica, standby
	Status             string            `json:"status" db:"status"` // up, down, unknown
	Priority           int               `json:"priority" db:"priority"` // for promotion preference
	ReplicationLagMS   int64             `json:"replication_lag_ms" db:"replication_lag_ms"`
	LastHealthCheck    time.Time         `json:"last_health_check" db:"last_health_check"`
	AgentAddr          string            `json:"agent_addr" db:"agent_addr"`
	AgentVersion       string            `json:"agent_version" db:"agent_version"`
	PostgresVersion    string            `json:"postgres_version" db:"postgres_version"`
	DataDirectory      string            `json:"data_directory" db:"data_directory"`
	ConfigFile         string            `json:"config_file" db:"config_file"`
	MaxConnections     int               `json:"max_connections" db:"max_connections"`
	CurrentConnections int               `json:"current_connections" db:"current_connections"`
	CPUUsage           float64           `json:"cpu_usage" db:"cpu_usage"`
	MemoryUsage        float64           `json:"memory_usage" db:"memory_usage"`
	DiskUsage          float64           `json:"disk_usage" db:"disk_usage"`
	Tags               map[string]string `json:"tags" db:"tags"`
	CreatedAt          time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time         `json:"updated_at" db:"updated_at"`
	HealthScore        float64           `json:"health_score" db:"health_score"`
}

// Agent represents a registered agent
type Agent struct {
	ID          string            `json:"id" db:"id"`
	NodeID      string            `json:"node_id" db:"node_id"`
	Address     string            `json:"address" db:"address"`
	Version     string            `json:"version" db:"version"`
	Status      string            `json:"status" db:"status"` // active, inactive, disconnected
	LastSeen    time.Time         `json:"last_seen" db:"last_seen"`
	LastCommand string            `json:"last_command" db:"last_command"`
	Metadata    map[string]string `json:"metadata" db:"metadata"`
	RegisteredAt time.Time        `json:"registered_at" db:"registered_at"`
}

// Backup represents a backup operation
type Backup struct {
	ID           string            `json:"id" db:"id"`
	ClusterID    string            `json:"cluster_id" db:"cluster_id"`
	NodeID       string            `json:"node_id" db:"node_id"`
	Type         string            `json:"type" db:"type"` // full, incremental, differential
	Status       string            `json:"status" db:"status"` // pending, running, completed, failed
	StartTime    time.Time         `json:"start_time" db:"start_time"`
	EndTime      *time.Time        `json:"end_time,omitempty" db:"end_time"`
	SizeBytes    int64             `json:"size_bytes" db:"size_bytes"`
	WALStart     string            `json:"wal_start" db:"wal_start"`
	WALEnd       string            `json:"wal_end" db:"wal_end"`
	BackupLabel  string            `json:"backup_label" db:"backup_label"`
	Compression  bool              `json:"compression" db:"compression"`
	Location     string            `json:"location" db:"location"`
	Metadata     map[string]string `json:"metadata" db:"metadata"`
	Error        string            `json:"error,omitempty" db:"error"`
	CreatedAt    time.Time         `json:"created_at" db:"created_at"`
}

// Event represents a cluster event
type Event struct {
	ID          string            `json:"id" db:"id"`
	ClusterID   string            `json:"cluster_id" db:"cluster_id"`
	NodeID      string            `json:"node_id,omitempty" db:"node_id"`
	Type        string            `json:"type" db:"type"` // promotion, failover, backup, config_change
	Severity    string            `json:"severity" db:"severity"` // info, warning, error, critical
	Message     string            `json:"message" db:"message"`
	Details     map[string]interface{} `json:"details" db:"details"`
	Actor       string            `json:"actor" db:"actor"` // user, system, reconciler
	Timestamp   time.Time         `json:"timestamp" db:"timestamp"`
}

// Configuration represents cluster configuration
type Configuration struct {
	ID          string            `json:"id" db:"id"`
	ClusterID   string            `json:"cluster_id" db:"cluster_id"`
	Version     int               `json:"version" db:"version"`
	Parameters  map[string]string `json:"parameters" db:"parameters"`
	AppliedAt   *time.Time        `json:"applied_at,omitempty" db:"applied_at"`
	CreatedBy   string            `json:"created_by" db:"created_by"`
	CreatedAt   time.Time         `json:"created_at" db:"created_at"`
	Status      string            `json:"status" db:"status"` // pending, applied, rollback
}

// ClusterStatus represents the current status of a cluster
type ClusterStatus struct {
	ClusterID         string       `json:"cluster_id"`
	Status            string       `json:"status"`
	HealthScore       float64      `json:"health_score"`
	NodesTotal        int          `json:"nodes_total"`
	NodesUp           int          `json:"nodes_up"`
	NodesDown         int          `json:"nodes_down"`
	PrimaryNode       *Node        `json:"primary_node"`
	ReplicaNodes      []Node       `json:"replica_nodes"`
	MaxReplicationLag int64        `json:"max_replication_lag_ms"`
	AvgReplicationLag int64        `json:"avg_replication_lag_ms"`
	LastFailover      *time.Time   `json:"last_failover,omitempty"`
	LastBackup        *time.Time   `json:"last_backup,omitempty"`
	Timestamp         time.Time    `json:"timestamp"`
}

// PromotionRequest represents a promotion request
type PromotionRequest struct {
	ClusterID string `json:"cluster_id"`
	NodeID    string `json:"node_id"`
	Force     bool   `json:"force"`
	Reason    string `json:"reason"`
}

// PromotionResponse represents the result of a promotion
type PromotionResponse struct {
	Success   bool      `json:"success"`
	Message   string    `json:"message"`
	NodeID    string    `json:"node_id"`
	Timestamp time.Time `json:"timestamp"`
}

// AgentCommand represents a command to be executed by an agent
type AgentCommand struct {
	ID          string                 `json:"id"`
	NodeID      string                 `json:"node_id"`
	Type        string                 `json:"type"` // promote, demote, reload, backup, healthcheck
	Parameters  map[string]interface{} `json:"parameters"`
	Timeout     time.Duration          `json:"timeout"`
	Retries     int                    `json:"retries"`
	Status      string                 `json:"status"` // pending, running, completed, failed
	Result      map[string]interface{} `json:"result,omitempty"`
	Error       string                 `json:"error,omitempty"`
	CreatedAt   time.Time              `json:"created_at"`
	CompletedAt *time.Time             `json:"completed_at,omitempty"`
}

// HealthCheck represents a health check result
type HealthCheck struct {
	NodeID           string            `json:"node_id"`
	Healthy          bool              `json:"healthy"`
	Status           string            `json:"status"`
	Latency          time.Duration     `json:"latency"`
	ConnectionOK     bool              `json:"connection_ok"`
	ReplicationOK    bool              `json:"replication_ok"`
	DiskSpaceOK      bool              `json:"disk_space_ok"`
	CPUUsage         float64           `json:"cpu_usage"`
	MemoryUsage      float64           `json:"memory_usage"`
	DiskUsage        float64           `json:"disk_usage"`
	ReplicationLagMS int64             `json:"replication_lag_ms"`
	Checks           map[string]bool   `json:"checks"`
	Timestamp        time.Time         `json:"timestamp"`
}

// ReconcileState represents the state of reconciliation
type ReconcileState struct {
	ClusterID       string    `json:"cluster_id"`
	LastReconcile   time.Time `json:"last_reconcile"`
	ReconcileCount  int64     `json:"reconcile_count"`
	LastError       string    `json:"last_error,omitempty"`
	DriftDetected   bool      `json:"drift_detected"`
	ActionsRequired []string  `json:"actions_required,omitempty"`
}

// Metrics represents cluster metrics
type Metrics struct {
	ClusterID         string    `json:"cluster_id"`
	QueriesPerSecond  float64   `json:"queries_per_second"`
	ConnectionsTotal  int       `json:"connections_total"`
	ConnectionsActive int       `json:"connections_active"`
	TransactionsTotal int64     `json:"transactions_total"`
	DatabaseSizeBytes int64     `json:"database_size_bytes"`
	CacheHitRatio     float64   `json:"cache_hit_ratio"`
	Timestamp         time.Time `json:"timestamp"`
}

