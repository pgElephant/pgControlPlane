package telemetry

import (
	"context"
	"fmt"

	"github.com/pgElephant/pgControlPlane/pkg/config"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/sdk/metric"
)

// Telemetry provides observability functionality
type Telemetry struct {
	meterProvider *metric.MeterProvider

	// Metrics
	ClustersTotal        prometheus.Gauge
	NodesTotal           prometheus.Gauge
	ReconcileRuns        prometheus.Counter
	ReconcileDuration    prometheus.Histogram
	PromotionsTotal      prometheus.Counter
	PromotionsFailed     prometheus.Counter
	FailoversTotal       prometheus.Counter
	AgentCommands        *prometheus.CounterVec
	AgentCommandDuration *prometheus.HistogramVec
	BackupOperations     *prometheus.CounterVec
	BackupSizeBytes      prometheus.Histogram
	ClusterHealthScore   *prometheus.GaugeVec
	ReplicationLag       *prometheus.GaugeVec
	NodesUp              *prometheus.GaugeVec
	NodesDown            *prometheus.GaugeVec
}

// New creates a new telemetry instance
func New(cfg *config.ObservabilityConfig) (*Telemetry, error) {
	t := &Telemetry{}

	// Initialize Prometheus metrics
	t.initMetrics()

	// Initialize OpenTelemetry if tracing is enabled
	if cfg.Tracing.Enabled {
		exporter, err := prometheus.New()
		if err != nil {
			return nil, fmt.Errorf("failed to create prometheus exporter: %w", err)
		}

		provider := metric.NewMeterProvider(metric.WithReader(exporter))
		otel.SetMeterProvider(provider)
		t.meterProvider = provider
	}

	return t, nil
}

// initMetrics initializes all Prometheus metrics
func (t *Telemetry) initMetrics() {
	t.ClustersTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "pgcp_clusters_total",
		Help: "Total number of clusters",
	})

	t.NodesTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "pgcp_nodes_total",
		Help: "Total number of nodes",
	})

	t.ReconcileRuns = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pgcp_reconcile_runs_total",
		Help: "Total number of reconciliation runs",
	})

	t.ReconcileDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "pgcp_reconcile_duration_seconds",
		Help:    "Duration of reconciliation runs",
		Buckets: prometheus.DefBuckets,
	})

	t.PromotionsTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pgcp_promotions_total",
		Help: "Total number of node promotions",
	})

	t.PromotionsFailed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pgcp_promotions_failed_total",
		Help: "Total number of failed promotions",
	})

	t.FailoversTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pgcp_failovers_total",
		Help: "Total number of failovers",
	})

	t.AgentCommands = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "pgcp_agent_commands_total",
			Help: "Total number of agent commands",
		},
		[]string{"command_type", "status"},
	)

	t.AgentCommandDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "pgcp_agent_commands_duration_seconds",
			Help:    "Duration of agent commands",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"command_type"},
	)

	t.BackupOperations = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "pgcp_backup_operations_total",
			Help: "Total number of backup operations",
		},
		[]string{"cluster_id", "type", "status"},
	)

	t.BackupSizeBytes = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "pgcp_backup_size_bytes",
		Help:    "Size of backups in bytes",
		Buckets: prometheus.ExponentialBuckets(1024*1024, 2, 20), // 1MB to 1TB
	})

	t.ClusterHealthScore = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "pgcp_cluster_health_score",
			Help: "Health score of clusters (0-100)",
		},
		[]string{"cluster_id", "cluster_name"},
	)

	t.ReplicationLag = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "pgcp_cluster_replication_lag_seconds",
			Help: "Replication lag in seconds",
		},
		[]string{"cluster_id", "node_id"},
	)

	t.NodesUp = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "pgcp_cluster_nodes_up",
			Help: "Number of nodes that are up",
		},
		[]string{"cluster_id"},
	)

	t.NodesDown = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "pgcp_cluster_nodes_down",
			Help: "Number of nodes that are down",
		},
		[]string{"cluster_id"},
	)
}

// Shutdown shuts down the telemetry provider
func (t *Telemetry) Shutdown(ctx context.Context) error {
	if t.meterProvider != nil {
		return t.meterProvider.Shutdown(ctx)
	}
	return nil
}

// RecordPromotion records a promotion event
func (t *Telemetry) RecordPromotion(success bool) {
	t.PromotionsTotal.Inc()
	if !success {
		t.PromotionsFailed.Inc()
	}
}

// RecordFailover records a failover event
func (t *Telemetry) RecordFailover() {
	t.FailoversTotal.Inc()
}

// RecordAgentCommand records an agent command
func (t *Telemetry) RecordAgentCommand(commandType, status string, duration float64) {
	t.AgentCommands.WithLabelValues(commandType, status).Inc()
	t.AgentCommandDuration.WithLabelValues(commandType).Observe(duration)
}

// RecordBackup records a backup operation
func (t *Telemetry) RecordBackup(clusterID, backupType, status string, sizeBytes int64) {
	t.BackupOperations.WithLabelValues(clusterID, backupType, status).Inc()
	if status == "completed" && sizeBytes > 0 {
		t.BackupSizeBytes.Observe(float64(sizeBytes))
	}
}

// UpdateClusterMetrics updates cluster-level metrics
func (t *Telemetry) UpdateClusterMetrics(clusterID, clusterName string, healthScore float64, nodesUp, nodesDown int) {
	t.ClusterHealthScore.WithLabelValues(clusterID, clusterName).Set(healthScore)
	t.NodesUp.WithLabelValues(clusterID).Set(float64(nodesUp))
	t.NodesDown.WithLabelValues(clusterID).Set(float64(nodesDown))
}

// UpdateReplicationLag updates replication lag metrics
func (t *Telemetry) UpdateReplicationLag(clusterID, nodeID string, lagMS int64) {
	t.ReplicationLag.WithLabelValues(clusterID, nodeID).Set(float64(lagMS) / 1000.0)
}
