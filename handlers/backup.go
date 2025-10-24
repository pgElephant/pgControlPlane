package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/pgElephant/pgControlPlane/agent"
	"github.com/pgElephant/pgControlPlane/pkg/store"
)

// BackupRequest requests an immediate backup for a node.
func BackupRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NodeID string `json:"node_id"`
		Repo   string `json:"repo,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// resolve agent address
	addr := GetAgentAddr(req.NodeID)
	if addr == "" {
		// try node local AgentAddr
		// find node
		// (simple linear search in prototype)
		nodesMu.Lock()
		defer nodesMu.Unlock()
		for _, m := range nodes {
			if n, ok := m[req.NodeID]; ok {
				addr = n.AgentAddr
			}
		}
	}
	if addr == "" {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	// ask agent to start backup; create job record (agent returns job id in future)
	jobID := "bj-" + req.NodeID + "-" + fmt.Sprintf("%d", time.Now().UnixNano())
	// create control-plane job record for tracking
	_ = store.SaveJob(store.Job{ID: jobID, NodeID: req.NodeID, Status: "started"})
	go func(cpJobID, node, a, repo string) {
		// call agent and capture agent-side job id
		agentJobID, err := agent.Backup(a, repo)
		if err != nil {
			_ = store.SaveJob(store.Job{ID: cpJobID, NodeID: node, Status: "failed"})
			return
		}
		// persist mapping agentJobID -> cpJobID so AgentJobUpdate can translate updates
		agentToCpMu.Lock()
		agentToCp[agentJobID] = cpJobID
		agentToCpMu.Unlock()
		_ = store.SaveJob(store.Job{ID: cpJobID, NodeID: node, Status: "running"})
	}(jobID, req.NodeID, addr, req.Repo)

	json.NewEncoder(w).Encode(map[string]string{"job_id": jobID})
}
