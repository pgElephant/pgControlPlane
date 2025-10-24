package handlers

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/pgElephant/pgControlPlane/pkg/store"
)

var (
	agentsMu sync.Mutex
	// nodeID -> agent entry
	agents = map[string]agentEntry{}
)

// mapping from agentJobID -> control-plane job ID
var (
	agentToCpMu sync.Mutex
	agentToCp   = map[string]string{}
)

// agentEntry stores the address and last-seen timestamp for an agent.
type agentEntry struct {
	Addr     string `json:"addr"`
	LastSeen int64  `json:"last_seen_unix"`
}

type agentRegisterReq struct {
	NodeID string `json:"node_id"`
	Addr   string `json:"addr"`
}

// RegisterAgentHandler registers an agent address for a node and sets last-seen.
func RegisterAgentHandler(w http.ResponseWriter, r *http.Request) {
	var req agentRegisterReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	agentsMu.Lock()
	agents[req.NodeID] = agentEntry{Addr: req.Addr, LastSeen: time.Now().Unix()}
	agentsMu.Unlock()
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"result": "ok"})
}

// HeartbeatAgentHandler updates last-seen for an agent. Optionally accepts addr to update.
func HeartbeatAgentHandler(w http.ResponseWriter, r *http.Request) {
	var req agentRegisterReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	agentsMu.Lock()
	e := agents[req.NodeID]
	if req.Addr != "" {
		e.Addr = req.Addr
	}
	e.LastSeen = time.Now().Unix()
	agents[req.NodeID] = e
	agentsMu.Unlock()
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"result": "ok"})
}

// GetAgentAddr returns the registered agent address for a node if it was seen
// recently (within ttl). If the entry is stale or missing, it returns empty string.
func GetAgentAddr(nodeID string) string {
	const ttl = 60 * time.Second
	agentsMu.Lock()
	defer agentsMu.Unlock()
	e, ok := agents[nodeID]
	if !ok {
		return ""
	}
	if time.Since(time.Unix(e.LastSeen, 0)) > ttl {
		return ""
	}
	return e.Addr
}

// PruneStaleAgents removes agent entries not seen within the provided ttl.
func PruneStaleAgents(ttl time.Duration) {
	cutoff := time.Now().Add(-ttl).Unix()
	agentsMu.Lock()
	defer agentsMu.Unlock()
	for id, e := range agents {
		if e.LastSeen < cutoff {
			delete(agents, id)
		}
	}
}

// AgentJobUpdate allows an agent to POST job status updates to the control-plane.
// Expected JSON: {"job_id":"...","node_id":"...","status":"running|success|failed"}
func AgentJobUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		JobID  string `json:"job_id"`
		NodeID string `json:"node_id"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.JobID == "" || req.NodeID == "" || req.Status == "" {
		http.Error(w, "missing fields", http.StatusBadRequest)
		return
	}
	// translate agent job id to control-plane job id if mapping exists
	cpID := req.JobID
	agentToCpMu.Lock()
	if mapped, ok := agentToCp[req.JobID]; ok {
		cpID = mapped
		// once consumed, remove mapping
		delete(agentToCp, req.JobID)
	}
	agentToCpMu.Unlock()

	if err := store.SaveJob(store.Job{ID: cpID, NodeID: req.NodeID, Status: req.Status}); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"result": "ok"})
}

// AgentJobLog accepts a log line from an agent for a given job.
// JSON: {"job_id":"...","line":"..."}
func AgentJobLog(w http.ResponseWriter, r *http.Request) {
	var req struct {
		JobID string `json:"job_id"`
		Line  string `json:"line"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.JobID == "" || req.Line == "" {
		http.Error(w, "missing fields", http.StatusBadRequest)
		return
	}
	// map agent job id to cp job id if present
	cpID := req.JobID
	agentToCpMu.Lock()
	if mapped, ok := agentToCp[req.JobID]; ok {
		cpID = mapped
	}
	agentToCpMu.Unlock()
	if err := store.AppendJobLog(cpID, req.Line); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"result": "ok"})
}
