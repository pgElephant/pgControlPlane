package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"
)

type promoteReq struct {
	Cluster string `json:"cluster"`
	Node    string `json:"node"`
}

func promoteHandler(w http.ResponseWriter, r *http.Request) {
	var req promoteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// In a real agent this would run the promotion steps (pg_ctl, repmgr, etc.)
	log.Printf("agent: received promote request cluster=%s node=%s", req.Cluster, req.Node)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"result":"ok"}`))
}

// StartAgent starts a minimal agent HTTP server listening on addr (e.g. ":9090").
func StartAgent(addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/commands/promote", promoteHandler)
	mux.HandleFunc("/v1/commands/backup", backupHandler)
	mux.HandleFunc("/v1/commands/backup/", backupStatusHandler) // GET /v1/commands/backup/{jobid}
	log.Printf("agent: listening on %s", addr)
	return http.ListenAndServe(addr, mux)
}

// backupHandler triggers a backup on the host (stub). In production this would
// invoke pgBackRest or another backup tool and stream status.
func backupHandler(w http.ResponseWriter, r *http.Request) {
	type req struct {
		Repo string `json:"repo"`
	}
	var rr req
	if err := json.NewDecoder(r.Body).Decode(&rr); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	log.Printf("agent: backup requested repo=%s", rr.Repo)
	// create job id
	jobID := fmt.Sprintf("aj-%d", time.Now().UnixNano())
	job := &backupJob{ID: jobID, Repo: rr.Repo, Status: "running", StartedAt: time.Now()}
	jobsMu.Lock()
	jobs[jobID] = job
	jobsMu.Unlock()

	// run backup in background
	go func(j *backupJob) {
		// if pgbackrest is available, run it; otherwise simulate
		// post running status to control-plane if configured
		postJobUpdate(j.ID, j.Repo, "running")
		cmd := exec.Command("pgbackrest", "--stanza="+j.Repo, "backup")
		var out bytes.Buffer
		var stderr bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &stderr
		err := cmd.Run()
		jobsMu.Lock()
		defer jobsMu.Unlock()
		if err != nil {
			j.Status = "failed"
			j.FinishedAt = time.Now()
			j.Log = stderr.String() + "\n" + out.String() + "\n" + err.Error()
			postJobUpdate(j.ID, j.Repo, "failed")
			return
		}
		j.Status = "success"
		j.FinishedAt = time.Now()
		j.Log = out.String()
		postJobUpdate(j.ID, j.Repo, "success")
	}(job)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"job_id": jobID})
}

// backupJob tracks backup execution state on the agent
type backupJob struct {
	ID         string    `json:"id"`
	Repo       string    `json:"repo"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
	Log        string    `json:"log,omitempty"`
}

var (
	jobsMu sync.Mutex
	jobs   = map[string]*backupJob{}
)

// backupStatusHandler returns job status for GET /v1/commands/backup/{jobid}
func backupStatusHandler(w http.ResponseWriter, r *http.Request) {
	// path is /v1/commands/backup/{jobid}
	id := r.URL.Path[len("/v1/commands/backup/"):]
	jobsMu.Lock()
	j, ok := jobs[id]
	jobsMu.Unlock()
	if !ok {
		http.Error(w, "job not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(j)
}

// postJobUpdate posts job status to the control-plane if environment variables
// PGCP_ADDR and PGCP_NODE_ID are set. It's best-effort and errors are logged.
func postJobUpdate(jobID, repo, status string) {
	cp := ""
	node := ""
	if v := GetEnv("PGCP_ADDR", ""); v != "" {
		cp = v
	}
	if v := GetEnv("PGCP_NODE_ID", ""); v != "" {
		node = v
	}
	if cp == "" || node == "" {
		return
	}
	url := cp + "/api/v1/agents/job_update"
	body := map[string]string{"job_id": jobID, "node_id": node, "status": status}
	b, _ := json.Marshal(body)
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		log.Printf("agent: failed to post job update: %v", err)
		return
	}
	resp.Body.Close()
}

// GetEnv is a small helper to read env with fallback.
func GetEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// postJobLog posts a single log line to the control-plane (best-effort).
func postJobLog(jobID, line string) {
	cp := GetEnv("PGCP_ADDR", "")
	node := GetEnv("PGCP_NODE_ID", "")
	if cp == "" || node == "" {
		return
	}
	url := cp + "/api/v1/agents/job_log"
	body := map[string]string{"job_id": jobID, "line": line}
	b, _ := json.Marshal(body)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		log.Printf("agent: failed to post job log: %v", err)
		return
	}
	resp.Body.Close()
}
