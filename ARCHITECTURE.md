pgControlPlane — Architecture

Overview
--------
pgControlPlane is a lightweight control plane for managing PostgreSQL HIGH-AVAILABILITY clusters, pgbalancer instances, and related agents. It provides a central API to declare clusters, register nodes, observe cluster state, and trigger safe promotions/maintenance operations. This document outlines the architecture, main components, API contracts, data models, failure modes, security considerations, operational runbook, and a prioritized roadmap.

Goals
-----
- Provide a single control-plane to manage Postgres HA clusters across VMs or Kubernetes.
- Safe, observable automated failover with operator override.
- Minimal agent to execute critical host-level operations (promotion, configuration reload).
- Incremental design: prototype in-memory model → persistent datastore → operator integration.

Components
----------
1. Control Plane (Go)
   - HTTP REST API (gorilla/mux) for operators and agents.
   - Reconciler: background service that compares desired state vs actual and triggers actions.
   - Authentication/authorization: prototype HMAC/JWT initially, planned integration with Vault/OIDC later.
   - In-memory model (prototype): clusters, nodes, agents. Later move to Postgres/etcd for persistence.

2. Agent (Go)
  - Minimal HTTP agent running on each Postgres host.
  - Receives commands: promote, reload, health-check hooks, backup triggers.
  - Agent registers and heartbeats with the control-plane; control-plane keeps a TTL and prunes stale agent entries.
  - Agent exposes a small client behavior (retries + exponential backoff) used by the control-plane to call commands; the agent can also send heartbeats/registration on startup via `cmd/agent`.

3. Observability
   - Prometheus metrics exposed from control-plane and agents.
   - Event logs for promotions/failovers.
   - (Planned) Grafana dashboards and alert rules for replication lag and failover.

4. Optional External Integrations
  - pgBalancer config push (reload on membership changes). Note: this project uses the shorthand "pgBalancer" to mean your connection routing layer (HAProxy/Envoy/pgBalancer) — ensure it supports graceful reloads.
  - pgsential instrumentation & exporters
  - Backup tooling: pgBackRest (recommended) and WAL-G (alternative). Control-plane can orchestrate backups via agents.

Data model (prototype)
----------------------
- Cluster
  - id: string (c-N)
  - name: string
- Node
  - id: string (n-N)
  - host: string
  - role: primary|replica
  - status: up|down
  - replication_lag_ms: int
  - agent_addr: optional string (per-node agent endpoint)
- Agent Registry
  - node_id -> { addr, last_seen }

APIs (current prototype)
------------------------
- POST /api/v1/login — returns token (prototype)
- GET  /api/v1/clusters
- POST /api/v1/clusters
- GET  /api/v1/clusters/{cluster}/nodes
- POST /api/v1/clusters/{cluster}/nodes
- GET  /api/v1/clusters/{cluster}/status
- POST /api/v1/clusters/{cluster}/promote — requests a promotion (body: { target })
- POST /api/v1/agents/register — agent registers its addr and node id
- POST /api/v1/agents/heartbeat — agent heartbeat to refresh TTL
 - POST /api/v1/agents/register — agent registers its addr and node id (sets last_seen)
 - POST /api/v1/agents/heartbeat — agent heartbeat to refresh TTL (optionally updates addr)

Control flows
-------------
1. Agent registration
   - Agent on startup sends register/heartbeat with its node id and endpoint.
   - Control-plane records agent addr and uses it when issuing host-level commands.

2. Reconciliation loop
  - Periodically (configurable) run reconciliation across clusters.
  - If no primary exists, reconcile picks a safe candidate (lowest replication lag under a configurable threshold) and calls PromoteNode.
  - Promotion modes:
    - Safe (synchronous): controlled by `PGCP_SAFE_PROMOTE=true`; control-plane calls agent.Promote synchronously and only updates state after agent returns success.
    - Optimistic (default): update in-memory state immediately and call agent asynchronously (fire-and-forget). This is faster but riskier; use only with strong fencing.

3. Promotion
  - Control-plane calls the node's registered agent address (prefer centrally-registered addr, fallback to node's `agent_addr`) to perform host-level promotion.
  - Agent client uses retries and exponential backoff; control-plane supports synchronous (safe) and asynchronous promotion modes.
  - Agent is responsible for executing promotion steps (pg_ctl, repmgr, Patroni APIs, pg_rewind orchestration as needed). The prototype agent currently logs and returns success.

Failure modes and mitigation
----------------------------
- Split-brain / concurrent promotions
  - Mitigation: operator lock (future), fencing, quorum rules; prefer synchronous promotion + fencing.
- Stale data (in-memory state lost)
  - Mitigation: persist state to Postgres/etcd; write-ahead event log for reconciler actions.
- Agent unreachable
  - Mitigation: agent registry TTL and heartbeat; control-plane retries agent calls with backoff; fall back to manual operator intervention or selecting another candidate.
- Network partitions
  - Mitigation: detect via agent heartbeats, use conservative promotion thresholds and manual approvals.

Security
--------
- Prototype: simple HMAC-like token for auth and open agent registration.
- Production plan:
  - Vault for secrets and keys.
  - OIDC/JWT for API auth; RBAC for control-plane actions.
  - mTLS between control-plane and agents; certificates can be issued by Vault or cert-manager.
  - Signed audit logs for promotions.

Observability & metrics
-----------------------
- Expose metrics for:
  - reconciler runs, promotions attempted/succeeded/failed
  - agent call latency and retries (client-side metrics)
  - replication lag distributions and histograms
- Logs: structured JSON for promotions and agent events with correlation IDs.
- Alerts: high replication lag, repeated reconcile failures, agent flapping, missing agent registrations.

Operational runbook (high-level)
--------------------------------
- Investigate: check cluster status endpoint, node roles, agent heartbeats.
- Manual promote: operator may call POST /clusters/{id}/promote with target node.
- Rollback: if a wrong promotion occurs, use pg_rewind/restore procedures and re-sync replicas.

Roadmap (prioritized)
----------------------
1. (Now) Prototype: in-memory store, agent stub, reconciler, unit tests. (done)
2. Safe promotion: replication lag checks, fencing, synchronous agent promotion with retries and operator approval. (prototype done)
3. Agent lifecycle: heartbeat, registration TTL, and pruning (implemented)
4. Persistence: move state to Postgres/etcd + event log; make reconciler idempotent and restart-safe.
5. Backup integration: pgBackRest orchestration via agents (control-plane API to trigger and monitor backups).
6. Security: JWT/OIDC, Vault, mTLS for agents, RBAC.
7. PgBalancer orchestration: config generation and zero-downtime reloads.
8. Operator: Kubernetes operator with CRDs + Helm chart, or VM orchestration tooling (Ansible).
9. Observability: Prometheus metrics, Grafana dashboards, alerting rules.
10. Integration: pgsential exporters, FauxDB adapter, backup verification, chaos testing.

Appendix: Development notes
---------------------------
- Code layout:
  - `main.go` — router and server
  - `auth/jwt.go` — prototype auth
  - `handlers/*.go` — API handlers (clusters, nodes, agents)
  - `reconciler/*` — reconcile logic and tests
  - `agent/*` — agent and client

- Tests:
  - Unit tests for reconciler and handlers exist for critical paths.

Contact
-------
For questions about the design or to discuss production hardening, open an issue or ping the maintainer in the repository.
