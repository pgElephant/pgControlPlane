package handlers

// Test helper functions for unit tests to manipulate in-memory state.

// TestReset clears the in-memory clusters and nodes.
func TestReset() {
	clustersMu.Lock()
	clusters = map[string]Cluster{}
	nextID = 1
	clustersMu.Unlock()

	nodesMu.Lock()
	nodes = map[string]map[string]Node{}
	nodeSeq = 1
	nodesMu.Unlock()
}

// TestSetCluster inserts or replaces a cluster (test-only helper).
func TestSetCluster(c Cluster) {
	clustersMu.Lock()
	defer clustersMu.Unlock()
	clusters[c.ID] = c
}

// TestSetNode inserts or replaces a node in a cluster (test-only helper).
func TestSetNode(cid string, n Node) {
	nodesMu.Lock()
	defer nodesMu.Unlock()
	if _, ok := nodes[cid]; !ok {
		nodes[cid] = map[string]Node{}
	}
	nodes[cid][n.ID] = n
}

// Internal helpers used by earlier prototypes (kept for compatibility)
func handlersClustersMuLock()      { clustersMu.Lock() }
func handlersClustersMuUnlock()    { clustersMu.Unlock() }
func handlersSetCluster(c Cluster) { clusters[c.ID] = c }
func handlersNodesMuLock()         { nodesMu.Lock() }
func handlersNodesMuUnlock()       { nodesMu.Unlock() }
func handlersSetNode(cid string, n Node) {
	if _, ok := nodes[cid]; !ok {
		nodes[cid] = map[string]Node{}
	}
	nodes[cid][n.ID] = n
}
