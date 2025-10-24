package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Promote sends a promote command to the agent at addr (e.g. http://host:9090).
// It retries a few times with exponential backoff on transient errors.
func Promote(addr, cluster, node string) error {
	url := fmt.Sprintf("%s/v1/commands/promote", addr)
	body := map[string]string{"cluster": cluster, "node": node}
	b, _ := json.Marshal(body)
	client := &http.Client{Timeout: 5 * time.Second}

	var lastErr error
	for i := 0; i < 3; i++ {
		resp, err := client.Post(url, "application/json", bytes.NewReader(b))
		if err != nil {
			lastErr = err
		} else {
			resp.Body.Close()
			if resp.StatusCode < 300 {
				return nil
			}
			lastErr = fmt.Errorf("agent returned status %d", resp.StatusCode)
		}
		// backoff
		time.Sleep(time.Duration(200*(1<<i)) * time.Millisecond)
	}
	return lastErr
}

// Backup asks agent to start a backup on the host (repo optional).
// Returns the agent-side job ID when available.
func Backup(addr, repo string) (string, error) {
	url := fmt.Sprintf("%s/v1/commands/backup", addr)
	body := map[string]string{"repo": repo}
	b, _ := json.Marshal(body)
	client := &http.Client{Timeout: 5 * time.Second}

	var lastErr error
	for i := 0; i < 3; i++ {
		resp, err := client.Post(url, "application/json", bytes.NewReader(b))
		if err != nil {
			lastErr = err
		} else {
			var respBody struct {
				JobID string `json:"job_id"`
			}
			if resp.StatusCode < 300 {
				_ = json.NewDecoder(resp.Body).Decode(&respBody)
				resp.Body.Close()
				return respBody.JobID, nil
			}
			resp.Body.Close()
			lastErr = fmt.Errorf("agent returned status %d", resp.StatusCode)
		}
		time.Sleep(time.Duration(200*(1<<i)) * time.Millisecond)
	}
	return "", lastErr
}
