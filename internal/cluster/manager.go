package cluster

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgElephant/pgControlPlane/pkg/models"
	"github.com/rs/zerolog/log"
)

// Manager handles cluster operations
type Manager struct {
	db *pgxpool.Pool
}

// NewManager creates a new cluster manager
func NewManager(db *pgxpool.Pool) *Manager {
	return &Manager{db: db}
}

// CreateCluster creates a new cluster
func (m *Manager) CreateCluster(ctx context.Context, cluster *models.Cluster) error {
	query := `
		INSERT INTO clusters (
			id, name, region, postgres_version, replication_mode,
			auto_failover, auto_healing, backup_enabled, maintenance_window, tags
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at
	`

	err := m.db.QueryRow(ctx, query,
		cluster.ID, cluster.Name, cluster.Region, cluster.PostgresVersion,
		cluster.ReplicationMode, cluster.AutoFailover, cluster.AutoHealing,
		cluster.BackupEnabled, cluster.MaintenanceWindow, cluster.Tags,
	).Scan(&cluster.ID, &cluster.CreatedAt, &cluster.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create cluster: %w", err)
	}

	log.Info().Str("cluster_id", cluster.ID).Str("name", cluster.Name).Msg("cluster created")
	return nil
}

// GetCluster retrieves a cluster by ID
func (m *Manager) GetCluster(ctx context.Context, id string) (*models.Cluster, error) {
	query := `
		SELECT id, name, region, postgres_version, replication_mode,
			   auto_failover, auto_healing, backup_enabled, maintenance_window, tags,
			   created_at, updated_at, status, health_score
		FROM clusters
		WHERE id = $1
	`

	var cluster models.Cluster
	err := m.db.QueryRow(ctx, query, id).Scan(
		&cluster.ID, &cluster.Name, &cluster.Region, &cluster.PostgresVersion,
		&cluster.ReplicationMode, &cluster.AutoFailover, &cluster.AutoHealing,
		&cluster.BackupEnabled, &cluster.MaintenanceWindow, &cluster.Tags,
		&cluster.CreatedAt, &cluster.UpdatedAt, &cluster.Status, &cluster.HealthScore,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get cluster: %w", err)
	}

	return &cluster, nil
}

// ListClusters retrieves all clusters
func (m *Manager) ListClusters(ctx context.Context) ([]models.Cluster, error) {
	query := `
		SELECT id, name, region, postgres_version, replication_mode,
			   auto_failover, auto_healing, backup_enabled, maintenance_window, tags,
			   created_at, updated_at, status, health_score
		FROM clusters
		ORDER BY created_at DESC
	`

	rows, err := m.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list clusters: %w", err)
	}
	defer rows.Close()

	var clusters []models.Cluster
	for rows.Next() {
		var cluster models.Cluster
		err := rows.Scan(
			&cluster.ID, &cluster.Name, &cluster.Region, &cluster.PostgresVersion,
			&cluster.ReplicationMode, &cluster.AutoFailover, &cluster.AutoHealing,
			&cluster.BackupEnabled, &cluster.MaintenanceWindow, &cluster.Tags,
			&cluster.CreatedAt, &cluster.UpdatedAt, &cluster.Status, &cluster.HealthScore,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan cluster: %w", err)
		}
		clusters = append(clusters, cluster)
	}

	return clusters, nil
}

// UpdateCluster updates a cluster
func (m *Manager) UpdateCluster(ctx context.Context, cluster *models.Cluster) error {
	query := `
		UPDATE clusters
		SET name = $2, region = $3, postgres_version = $4, replication_mode = $5,
		    auto_failover = $6, auto_healing = $7, backup_enabled = $8,
		    maintenance_window = $9, tags = $10, updated_at = NOW(),
		    status = $11, health_score = $12
		WHERE id = $1
	`

	_, err := m.db.Exec(ctx, query,
		cluster.ID, cluster.Name, cluster.Region, cluster.PostgresVersion,
		cluster.ReplicationMode, cluster.AutoFailover, cluster.AutoHealing,
		cluster.BackupEnabled, cluster.MaintenanceWindow, cluster.Tags,
		cluster.Status, cluster.HealthScore,
	)

	if err != nil {
		return fmt.Errorf("failed to update cluster: %w", err)
	}

	log.Info().Str("cluster_id", cluster.ID).Msg("cluster updated")
	return nil
}

// DeleteCluster deletes a cluster
func (m *Manager) DeleteCluster(ctx context.Context, id string) error {
	query := `DELETE FROM clusters WHERE id = $1`

	_, err := m.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete cluster: %w", err)
	}

	log.Info().Str("cluster_id", id).Msg("cluster deleted")
	return nil
}

// AddNode adds a node to a cluster
func (m *Manager) AddNode(ctx context.Context, node *models.Node) error {
	query := `
		INSERT INTO nodes (
			id, cluster_id, host, port, role, status, priority,
			agent_addr, postgres_version, data_directory, config_file, tags
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, created_at, updated_at
	`

	err := m.db.QueryRow(ctx, query,
		node.ID, node.ClusterID, node.Host, node.Port, node.Role, node.Status,
		node.Priority, node.AgentAddr, node.PostgresVersion, node.DataDirectory,
		node.ConfigFile, node.Tags,
	).Scan(&node.ID, &node.CreatedAt, &node.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to add node: %w", err)
	}

	log.Info().Str("cluster_id", node.ClusterID).Str("node_id", node.ID).Msg("node added")

	// Record event
	m.recordEvent(ctx, node.ClusterID, node.ID, "node_added", "info", "Node added to cluster", "system")

	return nil
}

// GetNode retrieves a node by ID
func (m *Manager) GetNode(ctx context.Context, id string) (*models.Node, error) {
	query := `
		SELECT id, cluster_id, host, port, role, status, priority,
			   replication_lag_ms, last_health_check, agent_addr, agent_version,
			   postgres_version, data_directory, config_file, max_connections,
			   current_connections, cpu_usage, memory_usage, disk_usage, tags,
			   created_at, updated_at, health_score
		FROM nodes
		WHERE id = $1
	`

	var node models.Node
	err := m.db.QueryRow(ctx, query, id).Scan(
		&node.ID, &node.ClusterID, &node.Host, &node.Port, &node.Role,
		&node.Status, &node.Priority, &node.ReplicationLagMS, &node.LastHealthCheck,
		&node.AgentAddr, &node.AgentVersion, &node.PostgresVersion, &node.DataDirectory,
		&node.ConfigFile, &node.MaxConnections, &node.CurrentConnections,
		&node.CPUUsage, &node.MemoryUsage, &node.DiskUsage, &node.Tags,
		&node.CreatedAt, &node.UpdatedAt, &node.HealthScore,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	return &node, nil
}

// ListNodes retrieves all nodes for a cluster
func (m *Manager) ListNodes(ctx context.Context, clusterID string) ([]models.Node, error) {
	query := `
		SELECT id, cluster_id, host, port, role, status, priority,
			   replication_lag_ms, last_health_check, agent_addr, agent_version,
			   postgres_version, data_directory, config_file, max_connections,
			   current_connections, cpu_usage, memory_usage, disk_usage, tags,
			   created_at, updated_at, health_score
		FROM nodes
		WHERE cluster_id = $1
		ORDER BY role DESC, priority DESC
	`

	rows, err := m.db.Query(ctx, query, clusterID)
	if err != nil {
		return nil, fmt.Errorf("failed to list nodes: %w", err)
	}
	defer rows.Close()

	var nodes []models.Node
	for rows.Next() {
		var node models.Node
		err := rows.Scan(
			&node.ID, &node.ClusterID, &node.Host, &node.Port, &node.Role,
			&node.Status, &node.Priority, &node.ReplicationLagMS, &node.LastHealthCheck,
			&node.AgentAddr, &node.AgentVersion, &node.PostgresVersion, &node.DataDirectory,
			&node.ConfigFile, &node.MaxConnections, &node.CurrentConnections,
			&node.CPUUsage, &node.MemoryUsage, &node.DiskUsage, &node.Tags,
			&node.CreatedAt, &node.UpdatedAt, &node.HealthScore,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan node: %w", err)
		}
		nodes = append(nodes, node)
	}

	return nodes, nil
}

// UpdateNode updates a node
func (m *Manager) UpdateNode(ctx context.Context, node *models.Node) error {
	query := `
		UPDATE nodes
		SET role = $2, status = $3, priority = $4, replication_lag_ms = $5,
		    last_health_check = $6, agent_addr = $7, agent_version = $8,
		    max_connections = $9, current_connections = $10, cpu_usage = $11,
		    memory_usage = $12, disk_usage = $13, health_score = $14, updated_at = NOW()
		WHERE id = $1
	`

	_, err := m.db.Exec(ctx, query,
		node.ID, node.Role, node.Status, node.Priority, node.ReplicationLagMS,
		node.LastHealthCheck, node.AgentAddr, node.AgentVersion,
		node.MaxConnections, node.CurrentConnections, node.CPUUsage,
		node.MemoryUsage, node.DiskUsage, node.HealthScore,
	)

	if err != nil {
		return fmt.Errorf("failed to update node: %w", err)
	}

	return nil
}

// RemoveNode removes a node from a cluster
func (m *Manager) RemoveNode(ctx context.Context, id string) error {
	// Get node info first for logging
	node, err := m.GetNode(ctx, id)
	if err != nil {
		return err
	}

	query := `DELETE FROM nodes WHERE id = $1`

	_, err = m.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to remove node: %w", err)
	}

	log.Info().Str("cluster_id", node.ClusterID).Str("node_id", id).Msg("node removed")

	// Record event
	m.recordEvent(ctx, node.ClusterID, id, "node_removed", "info", "Node removed from cluster", "system")

	return nil
}

// GetClusterStatus retrieves the current status of a cluster
func (m *Manager) GetClusterStatus(ctx context.Context, clusterID string) (*models.ClusterStatus, error) {
	nodes, err := m.ListNodes(ctx, clusterID)
	if err != nil {
		return nil, err
	}

	status := &models.ClusterStatus{
		ClusterID:  clusterID,
		NodesTotal: len(nodes),
		Timestamp:  time.Now(),
	}

	var replicaNodes []models.Node
	var totalLag int64
	var lagCount int64

	for _, node := range nodes {
		if node.Status == "up" {
			status.NodesUp++
		} else {
			status.NodesDown++
		}

		if node.Role == "primary" {
			status.PrimaryNode = &node
		} else {
			replicaNodes = append(replicaNodes, node)
			if node.ReplicationLagMS > status.MaxReplicationLag {
				status.MaxReplicationLag = node.ReplicationLagMS
			}
			totalLag += node.ReplicationLagMS
			lagCount++
		}
	}

	status.ReplicaNodes = replicaNodes

	if lagCount > 0 {
		status.AvgReplicationLag = totalLag / lagCount
	}

	// Determine overall status
	if status.PrimaryNode == nil {
		status.Status = "down"
	} else if status.NodesDown > 0 {
		status.Status = "degraded"
	} else {
		status.Status = "healthy"
	}

	// Calculate health score (0-100)
	healthScore := 100.0
	if status.PrimaryNode == nil {
		healthScore = 0
	} else {
		// Penalize for down nodes
		if status.NodesTotal > 0 {
			healthScore -= (float64(status.NodesDown) / float64(status.NodesTotal)) * 50
		}

		// Penalize for high replication lag
		if status.MaxReplicationLag > 10000 {
			healthScore -= 25
		} else if status.MaxReplicationLag > 5000 {
			healthScore -= 15
		}
	}

	status.HealthScore = healthScore

	return status, nil
}

// recordEvent records a cluster event
func (m *Manager) recordEvent(ctx context.Context, clusterID, nodeID, eventType, severity, message, actor string) {
	query := `
		INSERT INTO events (cluster_id, node_id, type, severity, message, actor)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := m.db.Exec(ctx, query, clusterID, nodeID, eventType, severity, message, actor)
	if err != nil {
		log.Error().Err(err).Msg("failed to record event")
	}
}
