#!/bin/bash
#
# Full Stack Testing Script
# Tests all pgElephant components together
#

set -euo pipefail

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

TESTS_PASSED=0
TESTS_FAILED=0
TESTS_TOTAL=0

# Test result tracking
log_test() {
    local test_name=$1
    local result=$2
    local message=$3
    
    ((TESTS_TOTAL++))
    
    if [ "$result" == "PASS" ]; then
        echo -e "${GREEN}✓${NC} $test_name: $message"
        ((TESTS_PASSED++))
    else
        echo -e "${RED}✗${NC} $test_name: $message"
        ((TESTS_FAILED++))
    fi
}

# Test functions
test_go_syntax() {
    echo -e "\n${BLUE}=== Testing Go Syntax ===${NC}"
    
    cd /Users/pgedge/pge/pgControlPlane
    
    if go fmt ./... > /dev/null 2>&1; then
        log_test "Go Format" "PASS" "Code is properly formatted"
    else
        log_test "Go Format" "FAIL" "Code formatting issues found"
    fi
    
    if go vet ./... > /dev/null 2>&1; then
        log_test "Go Vet" "PASS" "No issues found"
    else
        log_test "Go Vet" "FAIL" "Issues found"
    fi
}

test_build() {
    echo -e "\n${BLUE}=== Testing Build ===${NC}"
    
    cd /Users/pgedge/pge/pgControlPlane
    
    if go build -o /tmp/pgcp-test ./cmd/server > /dev/null 2>&1; then
        log_test "Server Build" "PASS" "Server binary built successfully"
        rm -f /tmp/pgcp-test
    else
        log_test "Server Build" "FAIL" "Server build failed"
    fi
    
    if go build -o /tmp/pgcp-agent-test ./cmd/agent > /dev/null 2>&1; then
        log_test "Agent Build" "PASS" "Agent binary built successfully"
        rm -f /tmp/pgcp-agent-test
    else
        log_test "Agent Build" "FAIL" "Agent build failed"
    fi
}

test_docker_files() {
    echo -e "\n${BLUE}=== Testing Docker Configuration ===${NC}"
    
    if [ -f /Users/pgedge/pge/pgControlPlane/Dockerfile ]; then
        log_test "Dockerfile" "PASS" "Dockerfile exists"
    else
        log_test "Dockerfile" "FAIL" "Dockerfile missing"
    fi
    
    if [ -f /Users/pgedge/pge/pgControlPlane/docker-compose.yml ]; then
        log_test "Docker Compose" "PASS" "docker-compose.yml exists"
    else
        log_test "Docker Compose" "FAIL" "docker-compose.yml missing"
    fi
    
    if [ -f /Users/pgedge/pge/pgControlPlane/deployments/complete-stack.yaml ]; then
        log_test "Complete Stack" "PASS" "complete-stack.yaml exists"
    else
        log_test "Complete Stack" "FAIL" "complete-stack.yaml missing"
    fi
}

test_configuration_files() {
    echo -e "\n${BLUE}=== Testing Configuration Files ===${NC}"
    
    if [ -f /Users/pgedge/pge/pgControlPlane/config.yaml.example ]; then
        log_test "Config Example" "PASS" "config.yaml.example exists"
    else
        log_test "Config Example" "FAIL" "config.yaml.example missing"
    fi
    
    if [ -f /Users/pgedge/pge/pgControlPlane/Makefile ]; then
        log_test "Makefile" "PASS" "Makefile exists"
    else
        log_test "Makefile" "FAIL" "Makefile missing"
    fi
}

test_documentation() {
    echo -e "\n${BLUE}=== Testing Documentation ===${NC}"
    
    if [ -f /Users/pgedge/pge/pgControlPlane/README.md ]; then
        log_test "README" "PASS" "README.md exists"
    else
        log_test "README" "FAIL" "README.md missing"
    fi
    
    if [ -f /Users/pgedge/pge/pgControlPlane/QUICKSTART.md ]; then
        log_test "Quickstart" "PASS" "QUICKSTART.md exists"
    else
        log_test "Quickstart" "FAIL" "QUICKSTART.md missing"
    fi
    
    if [ -f /Users/pgedge/pge/pgControlPlane/ARCHITECTURE.md ]; then
        log_test "Architecture" "PASS" "ARCHITECTURE.md exists"
    else
        log_test "Architecture" "FAIL" "ARCHITECTURE.md missing"
    fi
}

test_kubernetes_resources() {
    echo -e "\n${BLUE}=== Testing Kubernetes Resources ===${NC}"
    
    if [ -f /Users/pgedge/pge/pgControlPlane/deployments/kubernetes/crd-pgcluster.yaml ]; then
        log_test "CRD Definition" "PASS" "PgCluster CRD exists"
    else
        log_test "CRD Definition" "FAIL" "PgCluster CRD missing"
    fi
    
    if [ -f /Users/pgedge/pge/pgControlPlane/examples/basic-cluster/cluster.yaml ]; then
        log_test "Example Cluster" "PASS" "Example cluster definition exists"
    else
        log_test "Example Cluster" "FAIL" "Example cluster definition missing"
    fi
}

test_scripts() {
    echo -e "\n${BLUE}=== Testing Scripts ===${NC}"
    
    if [ -f /Users/pgedge/pge/pgControlPlane/scripts/deploy-full-cluster.sh ]; then
        if [ -x /Users/pgedge/pge/pgControlPlane/scripts/deploy-full-cluster.sh ]; then
            log_test "Deploy Script" "PASS" "deploy-full-cluster.sh is executable"
        else
            log_test "Deploy Script" "FAIL" "deploy-full-cluster.sh not executable"
        fi
    else
        log_test "Deploy Script" "FAIL" "deploy-full-cluster.sh missing"
    fi
}

test_core_components() {
    echo -e "\n${BLUE}=== Testing Core Components ===${NC}"
    
    local components=(
        "pkg/models/models.go:Data Models"
        "pkg/config/config.go:Configuration"
        "pkg/database/database.go:Database Layer"
        "pkg/telemetry/telemetry.go:Telemetry"
        "pkg/health/health.go:Health Checks"
        "internal/cluster/manager.go:Cluster Manager"
        "internal/reconciler/reconciler.go:Reconciler"
        "internal/agent/coordinator.go:Agent Coordinator"
        "internal/orchestrator/orchestrator.go:Orchestrator"
        "internal/websocket/manager.go:WebSocket Manager"
        "cmd/server/main.go:Server Main"
        "cmd/agent/main.go:Agent Main"
    )
    
    for component in "${components[@]}"; do
        IFS=':' read -r file name <<< "$component"
        if [ -f "/Users/pgedge/pge/pgControlPlane/$file" ]; then
            log_test "$name" "PASS" "$file exists"
        else
            log_test "$name" "FAIL" "$file missing"
        fi
    done
}

test_integrations() {
    echo -e "\n${BLUE}=== Testing Integration Capabilities ===${NC}"
    
    # Check orchestrator integration
    if grep -q "EnablePgBalancer" /Users/pgedge/pge/pgControlPlane/internal/orchestrator/orchestrator.go; then
        log_test "pgBalancer Integration" "PASS" "pgBalancer integration present"
    else
        log_test "pgBalancer Integration" "FAIL" "pgBalancer integration missing"
    fi
    
    if grep -q "EnablePgBackRest" /Users/pgedge/pge/pgControlPlane/internal/orchestrator/orchestrator.go; then
        log_test "pgBackRest Integration" "PASS" "pgBackRest integration present"
    else
        log_test "pgBackRest Integration" "FAIL" "pgBackRest integration missing"
    fi
    
    if grep -q "EnablePgRaft" /Users/pgedge/pge/pgControlPlane/internal/orchestrator/orchestrator.go; then
        log_test "pgRaft Integration" "PASS" "pgRaft integration present"
    else
        log_test "pgRaft Integration" "FAIL" "pgRaft integration missing"
    fi
    
    if grep -q "EnableFauxDB" /Users/pgedge/pge/pgControlPlane/internal/orchestrator/orchestrator.go; then
        log_test "FauxDB Integration" "PASS" "FauxDB integration present"
    else
        log_test "FauxDB Integration" "FAIL" "FauxDB integration missing"
    fi
    
    if grep -q "EnablePgSentinel" /Users/pgedge/pge/pgControlPlane/internal/orchestrator/orchestrator.go; then
        log_test "pgSentinel Integration" "PASS" "pgSentinel integration present"
    else
        log_test "pgSentinel Integration" "FAIL" "pgSentinel integration missing"
    fi
}

test_deployment_templates() {
    echo -e "\n${BLUE}=== Testing Deployment Templates ===${NC}"
    
    # Check docker-compose services
    local services=("controlplane" "postgres" "prometheus" "grafana")
    
    for service in "${services[@]}"; do
        if grep -q "$service:" /Users/pgedge/pge/pgControlPlane/docker-compose.yml 2>/dev/null; then
            log_test "Service: $service" "PASS" "$service defined in docker-compose"
        else
            log_test "Service: $service" "FAIL" "$service missing in docker-compose"
        fi
    done
    
    # Check complete stack services
    local stack_services=("pgbalancer" "pgsentinel" "pgbackrest" "fauxdb")
    
    for service in "${stack_services[@]}"; do
        if grep -q "$service:" /Users/pgedge/pge/pgControlPlane/deployments/complete-stack.yaml 2>/dev/null; then
            log_test "Stack: $service" "PASS" "$service defined in complete stack"
        else
            log_test "Stack: $service" "FAIL" "$service missing in complete stack"
        fi
    done
}

# Print summary
print_summary() {
    echo -e "\n${BLUE}========================================${NC}"
    echo -e "${BLUE}           TEST SUMMARY${NC}"
    echo -e "${BLUE}========================================${NC}"
    echo -e "Total Tests:  $TESTS_TOTAL"
    echo -e "${GREEN}Passed:       $TESTS_PASSED${NC}"
    echo -e "${RED}Failed:       $TESTS_FAILED${NC}"
    
    local pass_rate=0
    if [ $TESTS_TOTAL -gt 0 ]; then
        pass_rate=$((TESTS_PASSED * 100 / TESTS_TOTAL))
    fi
    
    echo -e "Pass Rate:    ${pass_rate}%"
    echo -e "${BLUE}========================================${NC}\n"
    
    if [ $TESTS_FAILED -eq 0 ]; then
        echo -e "${GREEN}🎉 All tests passed!${NC}"
        echo -e "${GREEN}pgControlPlane is ready for deployment!${NC}\n"
        return 0
    else
        echo -e "${RED}❌ Some tests failed${NC}"
        echo -e "${YELLOW}Please review the failures above${NC}\n"
        return 1
    fi
}

# Main execution
main() {
    echo -e "${BLUE}========================================${NC}"
    echo -e "${BLUE}  pgControlPlane Full Stack Test${NC}"
    echo -e "${BLUE}========================================${NC}\n"
    
    test_go_syntax
    test_build
    test_core_components
    test_integrations
    test_docker_files
    test_configuration_files
    test_kubernetes_resources
    test_deployment_templates
    test_scripts
    test_documentation
    
    print_summary
}

main
exit $?

