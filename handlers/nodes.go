package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"

	"github.com/gorilla/mux"
	"github.com/pgElephant/pgControlPlane/agent"
)

// Node represents a Postgres node
type Node struct {
	ID     string `json:"id"`
	Host   string `json:"host"`
	Role   string `json:"role"`   // primary | replica
	Status string `json:"status"` // up | down
	// ReplicationLagMs is an approximate replication lag in milliseconds; used by reconciler
	ReplicationLagMs int `json:"replication_lag_ms,omitempty"`
	// AgentAddr is the control agent's base URL for this node (e.g. "http://10.0.0.5:9090")
	AgentAddr string `json:"agent_addr,omitempty"`
}

var (
	nodesMu sync.Mutex
	nodes   = map[string]map[string]Node{} // clusterID -> nodeID -> Node
	nodeSeq = 1
)

func ListNodesHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	cid := vars["cluster"]

	nodesMu.Lock()
	defer nodesMu.Unlock()
	m, ok := nodes[cid]
	if !ok {
		json.NewEncoder(w).Encode([]Node{})
		return
	}
	list := make([]Node, 0, len(m))
	for _, n := range m {
		list = append(list, n)
	}
	json.NewEncoder(w).Encode(list)
}

func CreateNodeHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	cid := vars["cluster"]
	var req struct {
		Host             string `json:"host"`
		Role             string `json:"role"`
		ReplicationLagMs int    `json:"replication_lag_ms,omitempty"`
		AgentAddr        string `json:"agent_addr,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	nodesMu.Lock()
	defer nodesMu.Unlock()
	if _, ok := nodes[cid]; !ok {
		nodes[cid] = map[string]Node{}
	}
	id := fmt.Sprintf("n-%d", nodeSeq)
	nodeSeq++
	n := Node{ID: id, Host: req.Host, Role: req.Role, Status: "up", ReplicationLagMs: req.ReplicationLagMs, AgentAddr: req.AgentAddr}
	nodes[cid][id] = n
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(n)
}

func ClusterStatusHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	cid := vars["cluster"]

	nodesMu.Lock()
	defer nodesMu.Unlock()
	m, ok := nodes[cid]
	if !ok {
		json.NewEncoder(w).Encode(map[string]string{"status": "unknown"})
		return
	}
	// Simple status: if any primary exists and is up -> primary
	for _, n := range m {
		if n.Role == "primary" && n.Status == "up" {
			json.NewEncoder(w).Encode(map[string]string{"status": "primary-up", "primary": n.ID})
			return
		}
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "no-primary"})
}

// GetClusterStatus returns a simple status string for the cluster.
// Possible values: "primary-up", "no-primary", "unknown".
func GetClusterStatus(cid string) string {
	nodesMu.Lock()
	defer nodesMu.Unlock()
	m, ok := nodes[cid]
	if !ok {
		return "unknown"
	}
	for _, n := range m {
		if n.Role == "primary" && n.Status == "up" {
			return "primary-up"
		}
	}
	return "no-primary"
}

// GetNodesSnapshot returns a slice copy of nodes for a cluster.
func GetNodesSnapshot(cid string) []Node {
	nodesMu.Lock()
	defer nodesMu.Unlock()
	m, ok := nodes[cid]
	if !ok {
		return []Node{}
	}
	list := make([]Node, 0, len(m))
	for _, n := range m {
		list = append(list, n)
	}
	return list
}

// PromoteNode promotes the given node id to primary. Returns error if not found.
func PromoteNode(cid, nid string) error {
	nodesMu.Lock()
	// allow synchronous safe promotion (controlled by env var)
	safe := os.Getenv("PGCP_SAFE_PROMOTE") == "true"
	m, ok := nodes[cid]
	if !ok {
		nodesMu.Unlock()
		return fmt.Errorf("cluster not found")
	}
	tgt, ok := m[nid]
	if !ok {
		nodesMu.Unlock()
		return fmt.Errorf("node not found")
	}

	// prefer centrally-registered agent address if available
	agentAddr := GetAgentAddr(nid)
	if agentAddr == "" {
		agentAddr = tgt.AgentAddr
	}
	if agentAddr == "" {
		agentAddr = "http://localhost:9090"
	}

	if safe {
		// perform agent promotion synchronously; only update state on success
		nodesMu.Unlock()
		if err := agent.Promote(agentAddr, cid, nid); err != nil {
			return fmt.Errorf("agent promote failed: %w", err)
		}
		// on success, update in-memory state
		nodesMu.Lock()
		defer nodesMu.Unlock()
		if m2, ok2 := nodes[cid]; ok2 {
			for id, n := range m2 {
				if n.Role == "primary" {
					n.Role = "replica"
					m2[id] = n
				}
			}
			tgt2, ok3 := m2[nid]
			if ok3 {
				tgt2.Role = "primary"
				m2[nid] = tgt2
			}
		}
		return nil
	}

	// non-safe: update in-memory immediately and call agent asynchronously
	defer nodesMu.Unlock()
	for id, n := range m {
		if n.Role == "primary" {
			n.Role = "replica"
			m[id] = n
		}
	}
	tgt.Role = "primary"
	m[nid] = tgt
	go func(cluster, node, addr string) {
		_ = agent.Promote(addr, cluster, node)
	}(cid, nid, agentAddr)
	return nil
}

func PromoteHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	cid := vars["cluster"]
	var req struct {
		Target string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	nodesMu.Lock()
	defer nodesMu.Unlock()
	m, ok := nodes[cid]
	if !ok {
		http.Error(w, "cluster not found", http.StatusNotFound)
		return
	}
	// Find target
	tgt, ok := m[req.Target]
	if !ok {
		http.Error(w, "target not found", http.StatusNotFound)
		return
	}
	// Demote existing primary
	for id, n := range m {
		if n.Role == "primary" {
			n.Role = "replica"
			m[id] = n
		}
	}
	// Promote target
	tgt.Role = "primary"
	m[req.Target] = tgt

	json.NewEncoder(w).Encode(map[string]string{"result": "promoted", "target": req.Target})
}
