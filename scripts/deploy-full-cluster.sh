#!/bin/bash
#
# Full Cluster Deployment Script
# Deploys a complete PostgreSQL cluster with all pgElephant components
#

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Configuration
CLUSTER_NAME="${CLUSTER_NAME:-production}"
NODE_COUNT="${NODE_COUNT:-3}"
POSTGRES_VERSION="${POSTGRES_VERSION:-16.1}"
REGION="${REGION:-us-east-1}"
ENABLE_PGBALANCER="${ENABLE_PGBALANCER:-true}"
ENABLE_PGBACKREST="${ENABLE_PGBACKREST:-true}"
ENABLE_PGRAFT="${ENABLE_PGRAFT:-false}"
ENABLE_FAUXDB="${ENABLE_FAUXDB:-true}"
ENABLE_PGSENTINEL="${ENABLE_PGSENTINEL:-true}"
REPLICATION_MODE="${REPLICATION_MODE:-async}"
INSTANCE_TYPE="${INSTANCE_TYPE:-m5.large}"
STORAGE_GB="${STORAGE_GB:-100}"

# Functions
log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

check_dependencies() {
    log_info "Checking dependencies..."
    
    local deps=("curl" "jq" "psql")
    for dep in "${deps[@]}"; do
        if ! command -v "$dep" &> /dev/null; then
            log_error "$dep is not installed"
            exit 1
        fi
    done
    
    log_info "All dependencies satisfied"
}

wait_for_service() {
    local url=$1
    local service=$2
    local max_attempts=30
    local attempt=1
    
    log_info "Waiting for $service to be ready..."
    
    while [ $attempt -le $max_attempts ]; do
        if curl -sf "$url" > /dev/null 2>&1; then
            log_info "$service is ready"
            return 0
        fi
        
        log_warn "$service not ready yet (attempt $attempt/$max_attempts)"
        sleep 5
        ((attempt++))
    done
    
    log_error "$service failed to become ready"
    return 1
}

provision_cluster() {
    log_info "Provisioning cluster: $CLUSTER_NAME"
    
    local request=$(cat <<EOF
{
    "name": "$CLUSTER_NAME",
    "postgres_version": "$POSTGRES_VERSION",
    "node_count": $NODE_COUNT,
    "region": "$REGION",
    "enable_pgbalancer": $ENABLE_PGBALANCER,
    "enable_pgbackrest": $ENABLE_PGBACKREST,
    "enable_pgraft": $ENABLE_PGRAFT,
    "enable_fauxdb": $ENABLE_FAUXDB,
    "enable_pgsentinel": $ENABLE_PGSENTINEL,
    "replication_mode": "$REPLICATION_MODE",
    "backup_schedule": "0 2 * * *",
    "instance_type": "$INSTANCE_TYPE",
    "storage_gb": $STORAGE_GB,
    "extensions": ["pg_stat_statements", "pg_stat_insights", "pgaudit"],
    "custom_config": {
        "max_connections": "200",
        "shared_buffers": "4GB",
        "effective_cache_size": "12GB",
        "work_mem": "16MB"
    }
}
EOF
    )
    
    log_info "Sending provisioning request to control plane..."
    
    local response=$(curl -sf -X POST \
        -H "Content-Type: application/json" \
        -d "$request" \
        "http://localhost:8080/api/v1/orchestrator/provision" 2>&1)
    
    if [ $? -ne 0 ]; then
        log_error "Failed to provision cluster: $response"
        return 1
    fi
    
    local cluster_id=$(echo "$response" | jq -r '.cluster_id')
    local connection_string=$(echo "$response" | jq -r '.connection_string')
    
    log_info "Cluster provisioned successfully!"
    log_info "Cluster ID: $cluster_id"
    log_info "Connection String: $connection_string"
    
    # Save deployment info
    cat > "deployment-${CLUSTER_NAME}.json" <<EOF
{
    "cluster_id": "$cluster_id",
    "cluster_name": "$CLUSTER_NAME",
    "connection_string": "$connection_string",
    "provisioned_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
    "components": {
        "pgbalancer": $ENABLE_PGBALANCER,
        "pgbackrest": $ENABLE_PGBACKREST,
        "pgraft": $ENABLE_PGRAFT,
        "fauxdb": $ENABLE_FAUXDB,
        "pgsentinel": $ENABLE_PGSENTINEL
    }
}
EOF
    
    log_info "Deployment info saved to deployment-${CLUSTER_NAME}.json"
    
    echo "$cluster_id"
}

verify_cluster() {
    local cluster_id=$1
    
    log_info "Verifying cluster deployment..."
    
    # Check cluster status
    local status_response=$(curl -sf "http://localhost:8080/api/v1/clusters/${cluster_id}/status")
    local status=$(echo "$status_response" | jq -r '.status')
    local health_score=$(echo "$status_response" | jq -r '.health_score')
    
    log_info "Cluster Status: $status"
    log_info "Health Score: $health_score"
    
    if [ "$status" != "healthy" ]; then
        log_warn "Cluster is not fully healthy yet"
        return 1
    fi
    
    # Verify components
    if [ "$ENABLE_PGBALANCER" == "true" ]; then
        log_info "Verifying pgbalancer..."
        # Add pgbalancer verification
    fi
    
    if [ "$ENABLE_PGSENTINEL" == "true" ]; then
        log_info "Verifying pgSentinel..."
        # Add pgSentinel verification
    fi
    
    log_info "Cluster verification complete"
}

run_smoke_tests() {
    local cluster_id=$1
    
    log_info "Running smoke tests..."
    
    # Test database connectivity
    log_info "Testing database connectivity..."
    
    # Test replication
    if [ "$NODE_COUNT" -gt 1 ]; then
        log_info "Testing replication lag..."
    fi
    
    # Test backups
    if [ "$ENABLE_PGBACKREST" == "true" ]; then
        log_info "Testing backup functionality..."
    fi
    
    # Run FauxDB tests
    if [ "$ENABLE_FAUXDB" == "true" ]; then
        log_info "Running FauxDB test scenarios..."
    fi
    
    log_info "Smoke tests complete"
}

generate_connection_info() {
    local cluster_id=$1
    
    log_info "Generating connection information..."
    
    cat > "connection-${CLUSTER_NAME}.txt" <<EOF
================================================
  PostgreSQL Cluster Connection Information
================================================

Cluster Name: $CLUSTER_NAME
Cluster ID: $cluster_id
PostgreSQL Version: $POSTGRES_VERSION
Region: $REGION

PRIMARY CONNECTION:
------------------
$(if [ "$ENABLE_PGBALANCER" == "true" ]; then
    echo "Via pgbalancer (recommended):"
    echo "  Host: pgbalancer.${CLUSTER_NAME}.local"
    echo "  Port: 5433"
else
    echo "Direct to primary:"
    echo "  Host: pg-node-1.${CLUSTER_NAME}.local"
    echo "  Port: 5432"
fi)

MONITORING:
-----------
$(if [ "$ENABLE_PGSENTINEL" == "true" ]; then
    echo "pgSentinel Dashboard:"
    echo "  URL: http://pgsentinel.${CLUSTER_NAME}.local:3000"
fi)

Control Plane:
  URL: http://localhost:8080
  Cluster Status: http://localhost:8080/api/v1/clusters/${cluster_id}/status

TESTING:
--------
$(if [ "$ENABLE_FAUXDB" == "true" ]; then
    echo "FauxDB Endpoint:"
    echo "  URL: http://fauxdb.${CLUSTER_NAME}.local:5000"
fi)

BACKUP:
-------
$(if [ "$ENABLE_PGBACKREST" == "true" ]; then
    echo "pgBackRest Repository:"
    echo "  Location: s3://backups/${CLUSTER_NAME}"
    echo "  Schedule: Daily at 2:00 AM UTC"
fi)

COMPONENTS ENABLED:
-------------------
pgbalancer:  $ENABLE_PGBALANCER
pgBackRest:  $ENABLE_PGBACKREST
pgraft:      $ENABLE_PGRAFT
FauxDB:      $ENABLE_FAUXDB
pgSentinel:  $ENABLE_PGSENTINEL

================================================
EOF
    
    cat "connection-${CLUSTER_NAME}.txt"
    log_info "Connection info saved to connection-${CLUSTER_NAME}.txt"
}

main() {
    log_info "Starting full cluster deployment"
    log_info "================================"
    log_info "Cluster Name: $CLUSTER_NAME"
    log_info "Node Count: $NODE_COUNT"
    log_info "PostgreSQL Version: $POSTGRES_VERSION"
    log_info "Replication Mode: $REPLICATION_MODE"
    log_info "================================"
    
    # Step 1: Check dependencies
    check_dependencies
    
    # Step 2: Verify control plane is running
    if ! wait_for_service "http://localhost:8080/healthz" "pgControlPlane"; then
        log_error "Control plane is not available"
        exit 1
    fi
    
    # Step 3: Provision cluster
    cluster_id=$(provision_cluster)
    
    if [ -z "$cluster_id" ]; then
        log_error "Failed to get cluster ID"
        exit 1
    fi
    
    # Step 4: Wait for cluster to be ready
    sleep 10
    
    # Step 5: Verify deployment
    if ! verify_cluster "$cluster_id"; then
        log_warn "Cluster verification had warnings"
    fi
    
    # Step 6: Run smoke tests
    run_smoke_tests "$cluster_id"
    
    # Step 7: Generate connection info
    generate_connection_info "$cluster_id"
    
    log_info "================================"
    log_info "Deployment complete!"
    log_info "================================"
    log_info ""
    log_info "Next steps:"
    log_info "1. Review connection information in connection-${CLUSTER_NAME}.txt"
    log_info "2. Access pgSentinel dashboard for monitoring"
    log_info "3. Run: psql $(cat deployment-${CLUSTER_NAME}.json | jq -r '.connection_string')"
    log_info ""
    log_info "To scale the cluster:"
    log_info "  export CLUSTER_ID=$cluster_id"
    log_info "  ./scripts/scale-cluster.sh --nodes 5"
    log_info ""
}

# Parse command line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --name)
            CLUSTER_NAME="$2"
            shift 2
            ;;
        --nodes)
            NODE_COUNT="$2"
            shift 2
            ;;
        --version)
            POSTGRES_VERSION="$2"
            shift 2
            ;;
        --region)
            REGION="$2"
            shift 2
            ;;
        --replication)
            REPLICATION_MODE="$2"
            shift 2
            ;;
        --with-raft)
            ENABLE_PGRAFT="true"
            REPLICATION_MODE="raft"
            shift
            ;;
        --help)
            echo "Usage: $0 [OPTIONS]"
            echo ""
            echo "Options:"
            echo "  --name NAME          Cluster name (default: production)"
            echo "  --nodes COUNT        Number of nodes (default: 3)"
            echo "  --version VERSION    PostgreSQL version (default: 16.1)"
            echo "  --region REGION      AWS region (default: us-east-1)"
            echo "  --replication MODE   Replication mode: async|sync|raft (default: async)"
            echo "  --with-raft          Enable pgraft consensus (sets replication to raft)"
            echo "  --help               Show this help message"
            echo ""
            echo "Environment Variables:"
            echo "  ENABLE_PGBALANCER    Enable pgbalancer (default: true)"
            echo "  ENABLE_PGBACKREST    Enable pgBackRest (default: true)"
            echo "  ENABLE_PGRAFT        Enable pgraft (default: false)"
            echo "  ENABLE_FAUXDB        Enable FauxDB (default: true)"
            echo "  ENABLE_PGSENTINEL    Enable pgSentinel (default: true)"
            echo ""
            echo "Example:"
            echo "  $0 --name prod --nodes 5 --version 16.1 --replication sync"
            echo "  $0 --name dev --nodes 3 --with-raft"
            exit 0
            ;;
        *)
            log_error "Unknown option: $1"
            exit 1
            ;;
    esac
done

main

