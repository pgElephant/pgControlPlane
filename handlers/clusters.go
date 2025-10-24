package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

var (
	clustersMu sync.Mutex
	clusters   = map[string]Cluster{}
	nextID     = 1
)

type Cluster struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func ListClustersHandler(w http.ResponseWriter, r *http.Request) {
	clustersMu.Lock()
	defer clustersMu.Unlock()
	list := make([]Cluster, 0, len(clusters))
	for _, c := range clusters {
		list = append(list, c)
	}
	json.NewEncoder(w).Encode(list)
}

func CreateClusterHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	clustersMu.Lock()
	defer clustersMu.Unlock()
	id := fmt.Sprintf("c-%d", nextID)
	nextID++
	c := Cluster{ID: id, Name: req.Name}
	clusters[c.ID] = c
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(c)
}

// GetAllClusters returns a snapshot of all clusters.
func GetAllClusters() []Cluster {
	clustersMu.Lock()
	defer clustersMu.Unlock()
	list := make([]Cluster, 0, len(clusters))
	for _, c := range clusters {
		list = append(list, c)
	}
	return list
}
