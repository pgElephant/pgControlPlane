package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/pgElephant/pgControlPlane/pkg/store"
)

// GetBackupJob returns a job by id from the persistent file-backed store.
func GetBackupJob(w http.ResponseWriter, r *http.Request) {
	// path: /api/v1/backup/{id}
	id := r.URL.Path[len("/api/v1/backup/"):]
	j, ok, err := store.GetJob(id)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	json.NewEncoder(w).Encode(j)
}
