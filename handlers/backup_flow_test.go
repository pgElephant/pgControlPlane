package handlers_test

import (
    "bytes"
    "encoding/json"
    "io/ioutil"
    "net/http"
    "net/http/httptest"
    "os"
    "path/filepath"
    "sync"
    "testing"
    "time"

    "github.com/pgElephant/pgControlPlane/handlers"
    "github.com/pgElephant/pgControlPlane/pkg/store"
)

func setupServer(t *testing.T) *httptest.Server {
    t.Helper()
    tmpDir, err := ioutil.TempDir("", "pgcp-test")
    if err != nil {
        t.Fatal(err)
    }
    t.Cleanup(func() { os.RemoveAll(tmpDir) })
    dataPath := filepath.Join(tmpDir, "jobs.json")
    if err := store.Init(dataPath); err != nil {
        t.Fatalf("store init: %v", err)
    }

    mux := http.NewServeMux()
    mux.HandleFunc("/api/v1/agents/register", handlers.RegisterAgentHandler)
    mux.HandleFunc("/api/v1/agents/job_update", handlers.AgentJobUpdate)
    mux.HandleFunc("/api/v1/backup", handlers.BackupRequest)
    mux.HandleFunc("/api/v1/backup/", handlers.GetBackupJob)
    return httptest.NewServer(mux)
}

// TestBackupFailure verifies the control-plane records a failed job update.
func TestBackupFailure(t *testing.T) {
    cs := setupServer(t)
    defer cs.Close()

    // fake agent that returns job id then posts failure
    agentMux := http.NewServeMux()
    agentMux.HandleFunc("/v1/commands/backup", func(w http.ResponseWriter, r *http.Request) {
        jobID := "agent-job-fail"
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]string{"job_id": jobID})
        go func() {
            time.Sleep(50 * time.Millisecond)
            body := map[string]string{"job_id": jobID, "node_id": "node-fail", "status": "failed"}
            b, _ := json.Marshal(body)
            http.Post(cs.URL+"/api/v1/agents/job_update", "application/json", bytes.NewReader(b))
        }()
    })
    agentSrv := httptest.NewServer(agentMux)
    defer agentSrv.Close()

    // register agent
    regBody := map[string]string{"node_id": "node-fail", "addr": agentSrv.URL}
    rb, _ := json.Marshal(regBody)
    resp, err := http.Post(cs.URL+"/api/v1/agents/register", "application/json", bytes.NewReader(rb))
    if err != nil {
        t.Fatalf("register: %v", err)
    }
    resp.Body.Close()

    // request backup
    reqBody := map[string]string{"node_id": "node-fail", "repo": "main"}
    rb2, _ := json.Marshal(reqBody)
    resp, err = http.Post(cs.URL+"/api/v1/backup", "application/json", bytes.NewReader(rb2))
    if err != nil {
        t.Fatalf("backup request: %v", err)
    }
    var respBody map[string]string
    _ = json.NewDecoder(resp.Body).Decode(&respBody)
    resp.Body.Close()
    jobID := respBody["job_id"]

    deadline := time.Now().Add(3 * time.Second)
    for time.Now().Before(deadline) {
        r, _ := http.Get(cs.URL + "/api/v1/backup/" + jobID)
        if r.StatusCode == 200 {
            var j map[string]interface{}
            _ = json.NewDecoder(r.Body).Decode(&j)
            r.Body.Close()
            if s, ok := j["status"].(string); ok && s == "failed" {
                return
            }
        }
        time.Sleep(50 * time.Millisecond)
    }
    t.Fatalf("job did not reach failed status in time")
}

// TestConcurrentBackups verifies multiple backup requests are handled concurrently.
func TestConcurrentBackups(t *testing.T) {
    cs := setupServer(t)
    defer cs.Close()

    // fake agent that returns unique job id and posts success
    agentMux := http.NewServeMux()
    agentMux.HandleFunc("/v1/commands/backup", func(w http.ResponseWriter, r *http.Request) {
        jobID := "agent-job-" + time.Now().Format("150405.000")
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]string{"job_id": jobID})
        go func(j string) {
            time.Sleep(50 * time.Millisecond)
            body := map[string]string{"job_id": j, "node_id": "node-conc", "status": "success"}
            b, _ := json.Marshal(body)
            http.Post(cs.URL+"/api/v1/agents/job_update", "application/json", bytes.NewReader(b))
        }(jobID)
    })
    agentSrv := httptest.NewServer(agentMux)
    defer agentSrv.Close()

    // register agent
    regBody := map[string]string{"node_id": "node-conc", "addr": agentSrv.URL}
    rb, _ := json.Marshal(regBody)
    resp, err := http.Post(cs.URL+"/api/v1/agents/register", "application/json", bytes.NewReader(rb))
    if err != nil {
        t.Fatalf("register: %v", err)
    }
    resp.Body.Close()

    // fire concurrent requests
    const n = 5
    var wg sync.WaitGroup
    wg.Add(n)
    for i := 0; i < n; i++ {
        go func() {
            defer wg.Done()
            reqBody := map[string]string{"node_id": "node-conc", "repo": "main"}
            rb2, _ := json.Marshal(reqBody)
            resp, err := http.Post(cs.URL+"/api/v1/backup", "application/json", bytes.NewReader(rb2))
            if err != nil {
                t.Errorf("backup request failed: %v", err)
                return
            }
            var respBody map[string]string
            _ = json.NewDecoder(resp.Body).Decode(&respBody)
            resp.Body.Close()
            jobID := respBody["job_id"]

            // wait for success
            deadline := time.Now().Add(3 * time.Second)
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
                time.Sleep(50 * time.Millisecond)
            }
            t.Errorf("job %s did not reach success", jobID)
        }()
    }
    wg.Wait()
}
