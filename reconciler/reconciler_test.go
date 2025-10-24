package reconciler

import (
	"testing"

	"github.com/pgElephant/pgControlPlane/handlers"
)

// TestReconcilerPromotesReplica exercises the reconciler promoting a replica
// when a cluster has no primary.
func TestReconcilerPromotesReplica(t *testing.T) {
	// reset in-memory state and create cluster + nodes
	handlers.TestReset()
	c := handlers.Cluster{ID: "c-test", Name: "test"}
	handlers.TestSetCluster(c)
	n1 := handlers.Node{ID: "n1", Host: "a", Role: "replica", Status: "up", ReplicationLagMs: 5000}
	n2 := handlers.Node{ID: "n2", Host: "b", Role: "replica", Status: "up", ReplicationLagMs: 2000}
	handlers.TestSetNode(c.ID, n1)
	handlers.TestSetNode(c.ID, n2)

	// run one reconcile pass deterministically
	ReconcileOnce()

	if handlers.GetClusterStatus(c.ID) != "primary-up" {
		t.Fatalf("expected cluster to have a primary after reconciler ran; got %s", handlers.GetClusterStatus(c.ID))
	}
}

// test helpers are provided by the handlers package
