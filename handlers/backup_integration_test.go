package handlers_test

import (
    "bytes"
    "encoding/json"
    "io/ioutil"
    "net/http"
    "net/http/httptest"
    "os"
    "path/filepath"
    "testing"
    "time"

    "github.com/pgElephant/pgControlPlane/handlers"
    "github.com/pgElephant/pgControlPlane/pkg/store"
)

// TestBackupFlow starts a control-plane server and a fake agent. It
// registers the agent, requests a backup, and verifies the job reaches
// success via the control-plane job API.
func TestBackupFlow(t *testing.T) {
    tmpDir, err := ioutil.TempDir("", "pgcp-test")
    if err != nil {
        t.Fatal(err)
    }
    defer os.RemoveAll(tmpDir)
    dataPath := filepath.Join(tmpDir, "jobs.json")
    if err := store.Init(dataPath); err != nil {
        t.Fatalf("store init: %v", err)
    }

    // control-plane mux
    mux := http.NewServeMux()
    mux.HandleFunc("/api/v1/agents/register", handlers.RegisterAgentHandler)
    mux.HandleFunc("/api/v1/agents/job_update", handlers.AgentJobUpdate)
    mux.HandleFunc("/api/v1/backup", handlers.BackupRequest)
    mux.HandleFunc("/api/v1/backup/", handlers.GetBackupJob)

    cs := httptest.NewServer(mux)
    defer cs.Close()

    // fake agent that responds to /v1/commands/backup and then posts an update
    agentMux := http.NewServeMux()
    agentMux.HandleFunc("/v1/commands/backup", func(w http.ResponseWriter, r *http.Request) {
        var req struct{ Repo string `json:"repo"` }
        _ = json.NewDecoder(r.Body).Decode(&req)
        // reply with job id
        jobID := "agent-job-1"
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]string{"job_id": jobID})
        // asynchronously notify control-plane of success
        go func() {
            time.Sleep(100 * time.Millisecond)
            body := map[string]string{"job_id": jobID, "node_id": "node-1", "status": "success"}
            b, _ := json.Marshal(body)
            http.Post(cs.URL+"/api/v1/agents/job_update", "application/json", bytes.NewReader(b))
        }()
    })
    agentSrv := httptest.NewServer(agentMux)
    defer agentSrv.Close()

    // register agent with control-plane
    regBody := map[string]string{"node_id": "node-1", "addr": agentSrv.URL}
    rb, _ := json.Marshal(regBody)
    resp, err := http.Post(cs.URL+"/api/v1/agents/register", "application/json", bytes.NewReader(rb))
    if err != nil {
        t.Fatalf("register agent: %v", err)
    }
    resp.Body.Close()

    // request backup
    reqBody := map[string]string{"node_id": "node-1", "repo": "main"}
    rb2, _ := json.Marshal(reqBody)
    resp, err = http.Post(cs.URL+"/api/v1/backup", "application/json", bytes.NewReader(rb2))
    if err != nil {
        t.Fatalf("backup request: %v", err)
    }
    var respBody map[string]string
    _ = json.NewDecoder(resp.Body).Decode(&respBody)
    resp.Body.Close()
    jobID, ok := respBody["job_id"]
    if !ok || jobID == "" {
        t.Fatalf("no job id returned")
    }

    // poll for job status
    deadline := time.Now().Add(5 * time.Second)
    for time.Now().Before(deadline) {
        r, _ := http.Get(cs.URL + "/api/v1/backup/" + jobID)
        if r.StatusCode == 200 {
            var j map[string]interface{}
            _ = json.NewDecoder(r.Body).Decode(&j)
            r.Body.Close()
            if s, ok := j["status"].(string); ok && s == "success" {
                return
            }
        }
        time.Sleep(100 * time.Millisecond)
    }
    t.Fatalf("job did not reach success in time")
}
