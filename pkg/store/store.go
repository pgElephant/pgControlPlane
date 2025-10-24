package store

import (
	"encoding/json"
	"errors"
	"io/ioutil"
	"os"
	"path/filepath"
	"sync"
)

// Job is a lightweight representation of a backup job stored on disk.
type Job struct {
	ID     string `json:"id"`
	NodeID string `json:"node_id"`
	Status string `json:"status"`
	// AgentJobID is the identifier returned by the agent for the job (optional)
	AgentJobID string   `json:"agent_job_id,omitempty"`
	Logs       []string `json:"logs,omitempty"`
}

type fileStore struct {
	path string
	mu   sync.Mutex
}

var defaultStore *fileStore

// Init initializes the default file-backed store. If path is empty, uses ./data/jobs.json
func Init(path string) error {
	if path == "" {
		path = filepath.Join(".", "data", "jobs.json")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	defaultStore = &fileStore{path: path}
	// ensure file exists
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := ioutil.WriteFile(path, []byte("{}"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// SaveJob writes or updates a job record in the file store.
func SaveJob(j Job) error {
	if defaultStore == nil {
		if err := Init(""); err != nil {
			return err
		}
	}
	return defaultStore.save(j)
}

// AppendJobLog appends a log line to an existing job and persist it.
func AppendJobLog(jobID, line string) error {
	if defaultStore == nil {
		if err := Init(""); err != nil {
			return err
		}
	}
	defaultStore.mu.Lock()
	defer defaultStore.mu.Unlock()
	data, err := ioutil.ReadFile(defaultStore.path)
	if err != nil {
		return err
	}
	m := map[string]Job{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}
	}
	j, ok := m[jobID]
	if !ok {
		return errors.New("job not found")
	}
	j.Logs = append(j.Logs, line)
	m[jobID] = j
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(defaultStore.path, out, 0o644)
}

// GetJob retrieves a job by ID. ok=false if not found.
func GetJob(id string) (Job, bool, error) {
	if defaultStore == nil {
		if err := Init(""); err != nil {
			return Job{}, false, err
		}
	}
	return defaultStore.get(id)
}

func (s *fileStore) save(j Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := ioutil.ReadFile(s.path)
	if err != nil {
		return err
	}
	m := map[string]Job{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}
	}
	m[j.ID] = j
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile(s.path, out, 0o644)
}

func (s *fileStore) get(id string) (Job, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := ioutil.ReadFile(s.path)
	if err != nil {
		return Job{}, false, err
	}
	m := map[string]Job{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &m); err != nil {
			return Job{}, false, err
		}
	}
	j, ok := m[id]
	return j, ok, nil
}
