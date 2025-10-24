# pgControlPlane — Modern Architecture

## Overview

pgControlPlane is a production-ready, cloud-native control plane for managing PostgreSQL clusters at scale. It provides automated high availability, intelligent failover, backup orchestration, and comprehensive observability.

## Design Principles

1. **Cloud Native**: Built for Kubernetes and container environments
2. **Extensible**: Plugin architecture for custom integrations
3. **Observable**: Deep instrumentation with OpenTelemetry
4. **Reliable**: Battle-tested patterns for distributed systems
5. **Performant**: Efficient reconciliation and minimal overhead
6. **Secure**: Defense in depth with mTLS, RBAC, and audit logging

## Architecture Diagram

```
┌─────────────────────────────────────────────────────────────────┐
│                      pgControlPlane                             │
│                                                                 │
│  ┌────────────────── API Layer ─────────────────────┐           │
│  │  REST API     gRPC API     WebSocket API         │           │
│  │  (Port 8080)  (Port 9090)  (Port 8081)           │           │
│  └──────────────────┬───────────────────────────────┘           │
│                     │                                           │
│  ┌──────────────────▼────────────────────────────────┐          │
│  │           Service Layer                           │          │
│  │  • Cluster Manager    • Reconciler                │          │
│  │  • Agent Coordinator  • Backup Manager            │          │
│  │  • Config Manager     • Health Monitor            │          │
│  │  • Event Dispatcher   • Metrics Collector         │          │
│  └──────────────────┬────────────────────────────────┘          │
│                     │                                           │
│  ┌──────────────────▼────────────────────────────────┐          │
│  │        PostgreSQL State Store                     │          │
│  │  • Clusters     • Events                          │          │
│  │  • Nodes        • Configurations                  │          │
│  │  • Agents       • Backups                         │          │
│  └───────────────────────────────────────────────────┘          │
│                                                                 │
│  ┌──────────────────────────────────────────────────┐           │
│  │          Observability Stack                     │           │
│  │  • OpenTelemetry  • Prometheus  • Grafana        │           │
│  └──────────────────────────────────────────────────┘           │
└─────────────────────┬───────────────────────────────────────────┘
                      │
          ┌───────────┼───────────┐
          │           │           │
    ┌─────▼────┐ ┌─────▼────┐ ┌─────▼────┐
    │  Agent   │ │  Agent   │ │  Agent   │
    │  Node 1  │ │  Node 2  │ │  Node 3  │
    │ (Primary)│ │ (Replica)│ │ (Replica)│
    └─────┬────┘ └─────┬────┘ └─────┬────┘
          │           │           │
    ┌─────▼────┐ ┌─────▼────┐ ┌─────▼────┐
    │PostgreSQL│ │PostgreSQL│ │PostgreSQL│
    │   16.1   │ │   16.1   │ │   16.1   │
    └──────────┘ └──────────┘ └──────────┘
```

## Components

### 1. Control Plane Server

The control plane server is a stateless Go application that manages PostgreSQL clusters.

**Key Responsibilities:**
- Accept and validate API requests
- Store cluster state in PostgreSQL
- Coordinate agent actions
- Reconcile desired vs actual state
- Emit metrics and traces
- Stream real-time events via WebSocket

**Technology Stack:**
- **Language**: Go 1.22
- **HTTP Framework**: chi/v5 (REST)
- **gRPC**: google.golang.org/grpc
- **WebSocket**: gorilla/websocket
- **Database**: PostgreSQL 16 (via pgx/v5)
- **Observability**: OpenTelemetry, Prometheus
- **Logging**: zerolog

### 2. Agent

The agent runs on each PostgreSQL node and executes control plane commands.

**Key Responsibilities:**
- Register with control plane on startup
- Send periodic heartbeats
- Execute commands (promote, demote, backup, reload)
- Report node health metrics
- Handle graceful failover

**Commands Supported:**
- `promote`: Promote replica to primary
- `demote`: Demote primary to replica
- `reload`: Reload PostgreSQL configuration
- `backup`: Trigger backup (pgBackRest/pg_basebackup)
- `healthcheck`: Check node health
- `restart`: Restart PostgreSQL
- `stop`: Stop PostgreSQL
- `start`: Start PostgreSQL

### 3. Database (State Store)

PostgreSQL is used to store all control plane state.

**Schema:**
- `clusters`: Cluster metadata and configuration
- `nodes`: Node information and status
- `agents`: Agent registry and heartbeat
- `backups`: Backup history and metadata
- `events`: Audit log and event history
- `configurations`: Configuration versions

### 4. Reconciler

The reconciler continuously ensures actual state matches desired state.

**Reconciliation Loop:**
1. Fetch all clusters
2. For each cluster:
   - Get current status
   - Check for missing primary
   - Check primary health
   - Verify replication lag
   - Detect configuration drift
   - Trigger auto-healing if needed
3. Sleep for configured interval (default: 30s)
4. Repeat

**Smart Promotion Algorithm:**
```
score = priority + health_score - (replication_lag_ms / 1000)
       - (cpu_usage > 80 ? 10 : 0)
       - (memory_usage > 80 ? 10 : 0)
       - (disk_usage > 90 ? 20 : 0)

Select node with highest score
```

### 5. Agent Coordinator

Manages agent lifecycle and command execution.

**Features:**
- Agent registration and heartbeat tracking
- Command dispatch with retry logic
- Automatic pruning of stale agents
- Exponential backoff for retries
- Timeout handling

**Agent States:**
- `active`: Sending heartbeats regularly
- `inactive`: No recent heartbeat but within TTL
- `disconnected`: Exceeded TTL

### 6. Backup Manager

Orchestrates backup operations across the cluster.

**Supported Backup Tools:**
- pgBackRest (recommended)
- WAL-G
- pg_basebackup

**Features:**
- Scheduled backups
- Point-in-time recovery (PITR)
- Backup verification
- Retention policy enforcement
- Cross-region backup replication

### 7. WebSocket Manager

Provides real-time event streaming to clients.

**Features:**
- Cluster-specific subscriptions
- Event broadcasting
- Connection lifecycle management
- Heartbeat/ping-pong
- Automatic reconnection

**Event Types:**
- `cluster_status`: Status updates
- `node_added`: Node added
- `node_removed`: Node removed
- `promotion`: Node promoted
- `failover`: Failover occurred
- `backup_completed`: Backup finished
- `config_changed`: Configuration updated

### 8. Telemetry

Comprehensive observability with OpenTelemetry.

**Metrics Exposed:**
```
# Cluster Metrics
pgcp_clusters_total
pgcp_cluster_health_score{cluster_id,cluster_name}
pgcp_cluster_nodes_up{cluster_id}
pgcp_cluster_nodes_down{cluster_id}
pgcp_cluster_replication_lag_seconds{cluster_id,node_id}

# Reconciler Metrics
pgcp_reconcile_runs_total
pgcp_reconcile_duration_seconds

# Promotion Metrics
pgcp_promotions_total
pgcp_promotions_failed_total
pgcp_failovers_total

# Agent Metrics
pgcp_agent_commands_total{command_type,status}
pgcp_agent_commands_duration_seconds{command_type}

# Backup Metrics
pgcp_backup_operations_total{cluster_id,type,status}
pgcp_backup_size_bytes
```

**Distributed Tracing:**
- Full request tracing with OpenTelemetry
- Context propagation across services
- Trace sampling for production

## Data Flow

### 1. Cluster Creation

```
User Request
  → REST API Handler
  → Cluster Manager (Validate)
  → PostgreSQL (Insert cluster)
  → Event (cluster_created)
  → WebSocket (Broadcast)
  → Response
```

### 2. Auto Failover

```
Reconciler Loop
  → Detect unhealthy primary
  → Find best replica candidate
  → Agent Coordinator (Send promote command)
  → Agent (Execute pg_ctl promote)
  → PostgreSQL (Update node role)
  → Event (failover)
  → Metrics (increment failover counter)
  → WebSocket (Broadcast failover event)
```

### 3. Agent Heartbeat

```
Agent (Every 30s)
  → POST /api/v1/agents/heartbeat
  → Agent Coordinator (Update last_seen)
  → PostgreSQL (Update agents table)
  → Response (200 OK)
```

## Configuration

### Control Plane Configuration

See `config.yaml.example` for full configuration options.

Key settings:
- **Reconciler Interval**: How often to reconcile (default: 30s)
- **Safe Promote**: Wait for agent confirmation (default: true)
- **Auto Failover**: Enable automatic failover (default: true)
- **Replication Lag Threshold**: Max acceptable lag (default: 10s)

### Agent Configuration

Environment variables:
- `PGCP_AGENT_NODE_ID`: Unique node identifier
- `PGCP_AGENT_CONTROLPLANE_URL`: Control plane URL
- `PGCP_AGENT_LISTEN_PORT`: Agent HTTP port (default: 8090)
- `PGCP_AGENT_HEARTBEAT_INTERVAL`: Heartbeat frequency (default: 30s)
- `PGCP_AGENT_POSTGRES_DATA_DIR`: PostgreSQL data directory
- `PGCP_AGENT_POSTGRES_BIN_DIR`: PostgreSQL bin directory

## Deployment Models

### 1. VM-Based Deployment

```
Control Plane (Single VM or HA pair)
  ↓
PostgreSQL Nodes (Each with agent)
```

### 2. Kubernetes Deployment

```
pgControlPlane Deployment (3 replicas)
  ↓
Agent DaemonSet (On each PostgreSQL pod)
  ↓
PostgreSQL StatefulSet
```

### 3. Hybrid Deployment

```
Control Plane (Kubernetes)
  ↓
PostgreSQL Nodes (VMs with agents)
```

## Security

### 1. API Authentication

- JWT-based authentication
- Token refresh mechanism
- Role-based access control (RBAC)

### 2. Agent Communication

- mTLS for agent-to-control-plane communication
- Certificate rotation
- Mutual authentication

### 3. Database Security

- Connection pooling with pgx
- Prepared statements
- SQL injection prevention
- Encrypted connections

### 4. Secrets Management

- HashiCorp Vault integration
- Kubernetes secrets
- Environment variable injection

## High Availability

### Control Plane HA

- Run 3+ replicas behind load balancer
- Stateless design (state in PostgreSQL)
- Leader election for reconciler (single active)
- Graceful shutdown and startup

### Database HA

- Control plane database should be separate cluster
- Use pgpool-II or pgbalancer for connection pooling
- Automated backups
- PITR capability

## Performance Characteristics

### Scalability

- **Clusters**: 1000+ clusters per control plane
- **Nodes**: 10,000+ nodes total
- **Reconciliation**: Sub-second for healthy clusters
- **API Latency**: < 100ms p99
- **Failover Time**: < 30s (configurable)

### Resource Usage

- **Control Plane**: 512MB RAM, 0.5 CPU (baseline)
- **Agent**: 50MB RAM, 0.1 CPU (baseline)
- **Database**: Depends on cluster count

## Monitoring & Alerting

### Key Metrics to Monitor

1. **Cluster Health Score**: Alert if < 50
2. **Replication Lag**: Alert if > 30s
3. **Failed Promotions**: Alert on any failure
4. **Agent Disconnections**: Alert if > 10% disconnected
5. **Reconcile Duration**: Alert if > 5s

### Grafana Dashboards

- Cluster Overview
- Node Health
- Replication Status
- Backup Status
- API Performance

## Roadmap

### Phase 1: Core Features (Current)
- [x] Cluster and node management
- [x] Automated failover
- [x] Agent coordination
- [x] REST API
- [x] WebSocket streaming
- [x] Prometheus metrics
- [x] PostgreSQL persistence

### Phase 2: Enhanced Features (Q1 2025)
- [ ] gRPC API with gateway
- [ ] Backup orchestration (pgBackRest)
- [ ] Configuration drift detection
- [ ] Blue-green deployments
- [ ] PITR support
- [ ] Multi-region support

### Phase 3: Enterprise Features (Q2 2025)
- [ ] Kubernetes operator
- [ ] Helm charts
- [ ] Vault integration
- [ ] RBAC implementation
- [ ] Audit logging
- [ ] Disaster recovery automation

### Phase 4: Advanced Features (Q3 2025)
- [ ] Machine learning for anomaly detection
- [ ] Predictive failover
- [ ] Auto-scaling recommendations
- [ ] Performance optimization suggestions
- [ ] Cost optimization

## Testing

### Unit Tests
```bash
make test
```

### Integration Tests
```bash
make test-integration
```

### E2E Tests
```bash
make test-e2e
```

### Load Testing
```bash
# Test with 100 clusters, 1000 nodes
./scripts/load-test.sh --clusters 100 --nodes 1000
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup and guidelines.

## License

Apache License 2.0

## Support

- **Documentation**: https://docs.pgelephant.com/pgcontrolplane
- **GitHub Issues**: https://github.com/pgElephant/pgControlPlane/issues
- **Discord**: https://discord.gg/pgelephant
- **Email**: support@pgelephant.com
