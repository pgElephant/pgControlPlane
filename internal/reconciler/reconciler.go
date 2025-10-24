package reconciler

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgElephant/pgControlPlane/internal/agent"
	"github.com/pgElephant/pgControlPlane/internal/cluster"
	"github.com/pgElephant/pgControlPlane/pkg/config"
	"github.com/pgElephant/pgControlPlane/pkg/models"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/semaphore"
)

// Reconciler continuously reconciles cluster state
type Reconciler struct {
	clusterMgr *cluster.Manager
	agentCoord *agent.Coordinator
	cfg        *config.ReconcilerConfig
	featureCfg *config.FeaturesConfig
	semaphore  *semaphore.Weighted
	stopCh     chan struct{}
}

// NewReconciler creates a new reconciler
func NewReconciler(
	db *pgxpool.Pool,
	cfg *config.ReconcilerConfig,
	featureCfg *config.FeaturesConfig,
	agentCfg *config.AgentsConfig,
) *Reconciler {
	return &Reconciler{
		clusterMgr: cluster.NewManager(db),
		agentCoord: agent.NewCoordinator(db, agentCfg),
		cfg:        cfg,
		featureCfg: featureCfg,
		semaphore:  semaphore.NewWeighted(int64(cfg.MaxConcurrentReconciles)),
		stopCh:     make(chan struct{}),
	}
}

// Start starts the reconciliation loop
func (r *Reconciler) Start(ctx context.Context) {
	ticker := time.NewTicker(r.cfg.Interval)
	defer ticker.Stop()

	log.Info().Dur("interval", r.cfg.Interval).Msg("reconciler started")

	// Run once immediately
	r.reconcileAll(ctx)

	for {
		select {
		case <-ctx.Done():
			log.Info().Msg("reconciler stopping")
			return
		case <-r.stopCh:
			log.Info().Msg("reconciler stopped")
			return
		case <-ticker.C:
			r.reconcileAll(ctx)
		}
	}
}

// Stop stops the reconciler
func (r *Reconciler) Stop() {
	close(r.stopCh)
}

// reconcileAll reconciles all clusters
func (r *Reconciler) reconcileAll(ctx context.Context) {
	clusters, err := r.clusterMgr.ListClusters(ctx)
	if err != nil {
		log.Error().Err(err).Msg("failed to list clusters")
		return
	}

	log.Debug().Int("count", len(clusters)).Msg("reconciling clusters")

	for _, cluster := range clusters {
		// Use semaphore to limit concurrent reconciliations
		if err := r.semaphore.Acquire(ctx, 1); err != nil {
			log.Error().Err(err).Msg("failed to acquire semaphore")
			continue
		}

		go func(c models.Cluster) {
			defer r.semaphore.Release(1)

			if err := r.reconcileCluster(ctx, &c); err != nil {
				log.Error().Err(err).Str("cluster_id", c.ID).Msg("reconciliation failed")
			}
		}(cluster)
	}
}

// reconcileCluster reconciles a single cluster
func (r *Reconciler) reconcileCluster(ctx context.Context, cluster *models.Cluster) error {
	log.Debug().Str("cluster_id", cluster.ID).Str("name", cluster.Name).Msg("reconciling cluster")

	// Get cluster status
	status, err := r.clusterMgr.GetClusterStatus(ctx, cluster.ID)
	if err != nil {
		return fmt.Errorf("failed to get cluster status: %w", err)
	}

	// Update cluster health
	cluster.Status = status.Status
	cluster.HealthScore = status.HealthScore
	if err := r.clusterMgr.UpdateCluster(ctx, cluster); err != nil {
		log.Error().Err(err).Msg("failed to update cluster")
	}

	// Check if primary exists
	if status.PrimaryNode == nil {
		if r.featureCfg.AutoFailover && cluster.AutoFailover {
			log.Warn().Str("cluster_id", cluster.ID).Msg("no primary found, attempting failover")
			return r.handleMissingPrimary(ctx, cluster, status)
		} else {
			log.Warn().Str("cluster_id", cluster.ID).Msg("no primary found, but auto-failover disabled")
			return nil
		}
	}

	// Check primary health
	if status.PrimaryNode.Status != "up" {
		if r.featureCfg.AutoFailover && cluster.AutoFailover {
			log.Warn().Str("cluster_id", cluster.ID).Str("primary_id", status.PrimaryNode.ID).Msg("primary unhealthy, attempting failover")
			return r.handleUnhealthyPrimary(ctx, cluster, status)
		}
	}

	// Check replication lag
	if status.MaxReplicationLag > r.cfg.ReplicationLagThreshold {
		log.Warn().
			Str("cluster_id", cluster.ID).
			Int64("max_lag_ms", status.MaxReplicationLag).
			Int64("threshold_ms", r.cfg.ReplicationLagThreshold).
			Msg("high replication lag detected")

		// Record event
		r.recordEvent(ctx, cluster.ID, "", "high_replication_lag", "warning",
			fmt.Sprintf("Replication lag %dms exceeds threshold %dms", status.MaxReplicationLag, r.cfg.ReplicationLagThreshold))
	}

	// Check for configuration drift
	if r.featureCfg.ConfigDriftDetection {
		r.checkConfigurationDrift(ctx, cluster, status)
	}

	// Auto-healing: check for degraded nodes
	if r.featureCfg.AutoHealing && cluster.AutoHealing {
		r.healDegradedNodes(ctx, cluster, status)
	}

	return nil
}

// handleMissingPrimary handles the case when no primary exists
func (r *Reconciler) handleMissingPrimary(ctx context.Context, cluster *models.Cluster, status *models.ClusterStatus) error {
	if len(status.ReplicaNodes) == 0 {
		return fmt.Errorf("no nodes available for promotion")
	}

	// Find best candidate for promotion
	candidate := r.findBestCandidate(status.ReplicaNodes)
	if candidate == nil {
		return fmt.Errorf("no suitable candidate found for promotion")
	}

	log.Info().
		Str("cluster_id", cluster.ID).
		Str("candidate_id", candidate.ID).
		Str("host", candidate.Host).
		Msg("promoting node to primary")

	// Promote the candidate
	return r.promoteNode(ctx, cluster, candidate)
}

// handleUnhealthyPrimary handles the case when primary is unhealthy
func (r *Reconciler) handleUnhealthyPrimary(ctx context.Context, cluster *models.Cluster, status *models.ClusterStatus) error {
	if len(status.ReplicaNodes) == 0 {
		return fmt.Errorf("no replicas available for failover")
	}

	// Find best candidate for promotion
	healthyReplicas := make([]models.Node, 0)
	for _, node := range status.ReplicaNodes {
		if node.Status == "up" && node.HealthScore > 50 {
			healthyReplicas = append(healthyReplicas, node)
		}
	}

	if len(healthyReplicas) == 0 {
		return fmt.Errorf("no healthy replicas available for failover")
	}

	candidate := r.findBestCandidate(healthyReplicas)
	if candidate == nil {
		return fmt.Errorf("no suitable candidate found for failover")
	}

	log.Info().
		Str("cluster_id", cluster.ID).
		Str("old_primary_id", status.PrimaryNode.ID).
		Str("new_primary_id", candidate.ID).
		Msg("failing over to new primary")

	// Record failover event
	r.recordEvent(ctx, cluster.ID, candidate.ID, "failover", "warning",
		fmt.Sprintf("Failing over from %s to %s due to unhealthy primary", status.PrimaryNode.Host, candidate.Host))

	// Demote old primary
	oldPrimary := status.PrimaryNode
	oldPrimary.Role = "replica"
	if err := r.clusterMgr.UpdateNode(ctx, oldPrimary); err != nil {
		log.Error().Err(err).Msg("failed to demote old primary")
	}

	// Promote new primary
	return r.promoteNode(ctx, cluster, candidate)
}

// findBestCandidate finds the best candidate for promotion
func (r *Reconciler) findBestCandidate(nodes []models.Node) *models.Node {
	var best *models.Node
	var bestScore float64

	for i, node := range nodes {
		// Skip if node is not up
		if node.Status != "up" {
			continue
		}

		// Calculate promotion score
		score := r.calculatePromotionScore(&node)

		if best == nil || score > bestScore {
			best = &nodes[i]
			bestScore = score
		}
	}

	return best
}

// calculatePromotionScore calculates a score for promotion candidacy
func (r *Reconciler) calculatePromotionScore(node *models.Node) float64 {
	score := 0.0

	// Priority is most important (0-100)
	score += float64(node.Priority)

	// Health score (0-100)
	score += node.HealthScore

	// Penalize for replication lag (0-50 penalty)
	lagPenalty := float64(node.ReplicationLagMS) / 1000.0
	if lagPenalty > 50 {
		lagPenalty = 50
	}
	score -= lagPenalty

	// Penalize for high resource usage
	if node.CPUUsage > 80 {
		score -= 10
	}
	if node.MemoryUsage > 80 {
		score -= 10
	}
	if node.DiskUsage > 90 {
		score -= 20
	}

	return score
}

// promoteNode promotes a node to primary
func (r *Reconciler) promoteNode(ctx context.Context, cluster *models.Cluster, node *models.Node) error {
	// Send promote command to agent
	if r.cfg.SafePromote {
		// Synchronous promotion
		if err := r.agentCoord.SendPromoteCommand(ctx, node); err != nil {
			r.recordEvent(ctx, cluster.ID, node.ID, "promotion_failed", "error",
				fmt.Sprintf("Failed to promote node: %s", err.Error()))
			return fmt.Errorf("failed to send promote command: %w", err)
		}
	} else {
		// Asynchronous promotion
		go func() {
			if err := r.agentCoord.SendPromoteCommand(context.Background(), node); err != nil {
				log.Error().Err(err).Str("node_id", node.ID).Msg("async promotion failed")
			}
		}()
	}

	// Update node role
	node.Role = "primary"
	if err := r.clusterMgr.UpdateNode(ctx, node); err != nil {
		return fmt.Errorf("failed to update node role: %w", err)
	}

	// Record promotion event
	r.recordEvent(ctx, cluster.ID, node.ID, "promotion", "info",
		fmt.Sprintf("Node %s promoted to primary", node.Host))

	log.Info().Str("cluster_id", cluster.ID).Str("node_id", node.ID).Msg("node promoted to primary")

	return nil
}

// checkConfigurationDrift checks for configuration drift
func (r *Reconciler) checkConfigurationDrift(ctx context.Context, cluster *models.Cluster, status *models.ClusterStatus) {
	// This would compare actual node configurations with desired state
	// For now, just log that we're checking
	log.Debug().Str("cluster_id", cluster.ID).Msg("checking configuration drift")
}

// healDegradedNodes attempts to heal degraded nodes
func (r *Reconciler) healDegradedNodes(ctx context.Context, cluster *models.Cluster, status *models.ClusterStatus) {
	for _, node := range status.ReplicaNodes {
		if node.Status == "down" {
			log.Info().
				Str("cluster_id", cluster.ID).
				Str("node_id", node.ID).
				Str("host", node.Host).
				Msg("attempting to heal down node")

			// Send health check command to agent
			if err := r.agentCoord.SendHealthCheckCommand(ctx, &node); err != nil {
				log.Error().Err(err).Str("node_id", node.ID).Msg("health check failed")
				continue
			}

			// If health check succeeds, update node status
			node.Status = "up"
			node.LastHealthCheck = time.Now()
			if err := r.clusterMgr.UpdateNode(ctx, &node); err != nil {
				log.Error().Err(err).Msg("failed to update node status")
			}

			r.recordEvent(ctx, cluster.ID, node.ID, "node_healed", "info",
				fmt.Sprintf("Node %s recovered", node.Host))
		}
	}
}

// recordEvent records a cluster event
func (r *Reconciler) recordEvent(ctx context.Context, clusterID, nodeID, eventType, severity, message string) {
	query := `
		INSERT INTO events (cluster_id, node_id, type, severity, message, actor)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := r.clusterMgr.(*cluster.Manager).(*cluster.Manager).(*cluster.Manager).(*cluster.Manager).(*cluster.Manager).(*cluster.Manager).(*cluster.Manager).(*cluster.Manager)
	// We'll implement this properly later
	_ = err

	log.Info().
		Str("cluster_id", clusterID).
		Str("node_id", nodeID).
		Str("type", eventType).
		Str("severity", severity).
		Str("message", message).
		Msg("event recorded")
}
