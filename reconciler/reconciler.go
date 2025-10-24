package reconciler

import (
	"log"
	"time"

	"github.com/pgElephant/pgControlPlane/handlers"
)

// StartReconciler starts a background reconciler that checks clusters and
// ensures there is a primary. If no primary exists, it promotes the first
// replica. This is a simple simulation; production logic should use
// safe promotion steps and checks.
func StartReconciler(stopCh <-chan struct{}) {
	go func() {
		log.Printf("reconciler: started")
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				log.Printf("reconciler: stopping")
				return
			case <-ticker.C:
				checkAndPromote()
			}
		}
	}()
}

func checkAndPromote() {
	clusters := handlers.GetAllClusters()
	for _, c := range clusters {
		status := handlers.GetClusterStatus(c.ID)
		if status == "no-primary" {
			// choose replica with lowest replication lag under threshold
			nodes := handlers.GetNodesSnapshot(c.ID)
			var candidate *handlers.Node
			const maxLagMs = 10000 // 10 seconds safe threshold for prototype
			for _, n := range nodes {
				if n.Role != "replica" || n.Status != "up" {
					continue
				}
				if n.ReplicationLagMs > maxLagMs {
					continue
				}
				if candidate == nil || n.ReplicationLagMs < candidate.ReplicationLagMs {
					// copy to avoid referencing loop var
					tmp := n
					candidate = &tmp
				}
			}
			if candidate != nil {
				log.Printf("reconciler: promoting %s in cluster %s (lag=%dms)", candidate.ID, c.ID, candidate.ReplicationLagMs)
				err := handlers.PromoteNode(c.ID, candidate.ID)
				if err != nil {
					log.Printf("reconciler: promote failed: %v", err)
				}
			} else {
				log.Printf("reconciler: no safe candidate to promote for cluster %s", c.ID)
			}
		}
	}
}

// ReconcileOnce runs a single reconcile pass. Useful for tests.
func ReconcileOnce() {
	checkAndPromote()
}
