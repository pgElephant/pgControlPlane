package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgElephant/pgControlPlane/pkg/config"
	"github.com/pgElephant/pgControlPlane/pkg/models"
	"github.com/rs/zerolog/log"
)

// Coordinator manages agent communication and lifecycle
type Coordinator struct {
	db     *pgxpool.Pool
	cfg    *config.AgentsConfig
	client *http.Client
}

// NewCoordinator creates a new agent coordinator
func NewCoordinator(db *pgxpool.Pool, cfg *config.AgentsConfig) *Coordinator {
	return &Coordinator{
		db:  db,
		cfg: cfg,
		client: &http.Client{
			Timeout: cfg.CommandTimeout,
		},
	}
}

// RegisterAgent registers a new agent
func (c *Coordinator) RegisterAgent(ctx context.Context, agent *models.Agent) error {
	query := `
		INSERT INTO agents (id, node_id, address, version, status, metadata)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (node_id)
		DO UPDATE SET
			address = EXCLUDED.address,
			version = EXCLUDED.version,
			status = EXCLUDED.status,
			last_seen = NOW(),
			metadata = EXCLUDED.metadata
		RETURNING id, registered_at, last_seen
	`

	err := c.db.QueryRow(ctx, query,
		agent.ID, agent.NodeID, agent.Address, agent.Version,
		agent.Status, agent.Metadata,
	).Scan(&agent.ID, &agent.RegisteredAt, &agent.LastSeen)

	if err != nil {
		return fmt.Errorf("failed to register agent: %w", err)
	}

	log.Info().
		Str("agent_id", agent.ID).
		Str("node_id", agent.NodeID).
		Str("address", agent.Address).
		Msg("agent registered")

	return nil
}

// UpdateHeartbeat updates agent heartbeat
func (c *Coordinator) UpdateHeartbeat(ctx context.Context, nodeID string) error {
	query := `
		UPDATE agents
		SET last_seen = NOW(), status = 'active'
		WHERE node_id = $1
	`

	result, err := c.db.Exec(ctx, query, nodeID)
	if err != nil {
		return fmt.Errorf("failed to update heartbeat: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("agent not found for node %s", nodeID)
	}

	return nil
}

// GetAgent retrieves an agent by node ID
func (c *Coordinator) GetAgent(ctx context.Context, nodeID string) (*models.Agent, error) {
	query := `
		SELECT id, node_id, address, version, status, last_seen,
			   last_command, metadata, registered_at
		FROM agents
		WHERE node_id = $1
	`

	var agent models.Agent
	err := c.db.QueryRow(ctx, query, nodeID).Scan(
		&agent.ID, &agent.NodeID, &agent.Address, &agent.Version,
		&agent.Status, &agent.LastSeen, &agent.LastCommand, &agent.Metadata,
		&agent.RegisteredAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get agent: %w", err)
	}

	return &agent, nil
}

// PruneStaleAgents removes agents that haven't sent heartbeat within TTL
func (c *Coordinator) PruneStaleAgents(ctx context.Context) error {
	query := `
		UPDATE agents
		SET status = 'disconnected'
		WHERE last_seen < NOW() - $1::interval
		AND status != 'disconnected'
	`

	result, err := c.db.Exec(ctx, query, c.cfg.TTL)
	if err != nil {
		return fmt.Errorf("failed to prune stale agents: %w", err)
	}

	if result.RowsAffected() > 0 {
		log.Info().Int64("count", result.RowsAffected()).Msg("marked stale agents as disconnected")
	}

	return nil
}

// SendPromoteCommand sends a promote command to an agent
func (c *Coordinator) SendPromoteCommand(ctx context.Context, node *models.Node) error {
	agent, err := c.GetAgent(ctx, node.ID)
	if err != nil {
		return fmt.Errorf("failed to get agent: %w", err)
	}

	if agent.Status != "active" {
		return fmt.Errorf("agent is not active: %s", agent.Status)
	}

	cmd := models.AgentCommand{
		ID:         fmt.Sprintf("cmd-%d", time.Now().UnixNano()),
		NodeID:     node.ID,
		Type:       "promote",
		Parameters: map[string]interface{}{},
		Timeout:    c.cfg.CommandTimeout,
		Retries:    c.cfg.MaxRetries,
		Status:     "pending",
		CreatedAt:  time.Now(),
	}

	return c.sendCommand(ctx, agent, &cmd)
}

// SendDemoteCommand sends a demote command to an agent
func (c *Coordinator) SendDemoteCommand(ctx context.Context, node *models.Node) error {
	agent, err := c.GetAgent(ctx, node.ID)
	if err != nil {
		return fmt.Errorf("failed to get agent: %w", err)
	}

	cmd := models.AgentCommand{
		ID:         fmt.Sprintf("cmd-%d", time.Now().UnixNano()),
		NodeID:     node.ID,
		Type:       "demote",
		Parameters: map[string]interface{}{},
		Timeout:    c.cfg.CommandTimeout,
		Retries:    c.cfg.MaxRetries,
		Status:     "pending",
		CreatedAt:  time.Now(),
	}

	return c.sendCommand(ctx, agent, &cmd)
}

// SendHealthCheckCommand sends a health check command to an agent
func (c *Coordinator) SendHealthCheckCommand(ctx context.Context, node *models.Node) error {
	agent, err := c.GetAgent(ctx, node.ID)
	if err != nil {
		return fmt.Errorf("failed to get agent: %w", err)
	}

	cmd := models.AgentCommand{
		ID:         fmt.Sprintf("cmd-%d", time.Now().UnixNano()),
		NodeID:     node.ID,
		Type:       "healthcheck",
		Parameters: map[string]interface{}{},
		Timeout:    30 * time.Second,
		Retries:    1,
		Status:     "pending",
		CreatedAt:  time.Now(),
	}

	return c.sendCommand(ctx, agent, &cmd)
}

// SendReloadCommand sends a reload command to an agent
func (c *Coordinator) SendReloadCommand(ctx context.Context, node *models.Node, configPath string) error {
	agent, err := c.GetAgent(ctx, node.ID)
	if err != nil {
		return fmt.Errorf("failed to get agent: %w", err)
	}

	cmd := models.AgentCommand{
		ID:     fmt.Sprintf("cmd-%d", time.Now().UnixNano()),
		NodeID: node.ID,
		Type:   "reload",
		Parameters: map[string]interface{}{
			"config_path": configPath,
		},
		Timeout:   c.cfg.CommandTimeout,
		Retries:   c.cfg.MaxRetries,
		Status:    "pending",
		CreatedAt: time.Now(),
	}

	return c.sendCommand(ctx, agent, &cmd)
}

// SendBackupCommand sends a backup command to an agent
func (c *Coordinator) SendBackupCommand(ctx context.Context, node *models.Node, backupType string) error {
	agent, err := c.GetAgent(ctx, node.ID)
	if err != nil {
		return fmt.Errorf("failed to get agent: %w", err)
	}

	cmd := models.AgentCommand{
		ID:     fmt.Sprintf("cmd-%d", time.Now().UnixNano()),
		NodeID: node.ID,
		Type:   "backup",
		Parameters: map[string]interface{}{
			"backup_type": backupType,
		},
		Timeout:   c.cfg.CommandTimeout,
		Retries:   c.cfg.MaxRetries,
		Status:    "pending",
		CreatedAt: time.Now(),
	}

	return c.sendCommand(ctx, agent, &cmd)
}

// sendCommand sends a command to an agent with retry logic
func (c *Coordinator) sendCommand(ctx context.Context, agent *models.Agent, cmd *models.AgentCommand) error {
	var lastErr error

	for attempt := 0; attempt <= cmd.Retries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			backoff := time.Duration(attempt) * time.Second
			log.Debug().
				Str("agent_id", agent.ID).
				Str("command_type", cmd.Type).
				Int("attempt", attempt).
				Dur("backoff", backoff).
				Msg("retrying command")

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		if err := c.executeCommand(ctx, agent, cmd); err != nil {
			lastErr = err
			log.Warn().
				Err(err).
				Str("agent_id", agent.ID).
				Str("command_type", cmd.Type).
				Int("attempt", attempt).
				Msg("command execution failed")
			continue
		}

		// Success
		c.updateAgentLastCommand(ctx, agent.NodeID, cmd.Type)
		return nil
	}

	return fmt.Errorf("command failed after %d attempts: %w", cmd.Retries+1, lastErr)
}

// executeCommand executes a single command
func (c *Coordinator) executeCommand(ctx context.Context, agent *models.Agent, cmd *models.AgentCommand) error {
	url := fmt.Sprintf("http://%s/api/v1/commands", agent.Address)

	body, err := json.Marshal(cmd)
	if err != nil {
		return fmt.Errorf("failed to marshal command: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("agent returned non-OK status: %d", resp.StatusCode)
	}

	log.Info().
		Str("agent_id", agent.ID).
		Str("command_type", cmd.Type).
		Str("command_id", cmd.ID).
		Msg("command executed successfully")

	return nil
}

// updateAgentLastCommand updates the last command executed by an agent
func (c *Coordinator) updateAgentLastCommand(ctx context.Context, nodeID, commandType string) {
	query := `
		UPDATE agents
		SET last_command = $2, last_seen = NOW()
		WHERE node_id = $1
	`

	if _, err := c.db.Exec(ctx, query, nodeID, commandType); err != nil {
		log.Error().Err(err).Msg("failed to update agent last command")
	}
}

// StartPruneLoop starts a background loop to prune stale agents
func (c *Coordinator) StartPruneLoop(ctx context.Context) {
	ticker := time.NewTicker(c.cfg.PruneInterval)
	defer ticker.Stop()

	log.Info().Dur("interval", c.cfg.PruneInterval).Msg("agent prune loop started")

	for {
		select {
		case <-ctx.Done():
			log.Info().Msg("agent prune loop stopping")
			return
		case <-ticker.C:
			if err := c.PruneStaleAgents(ctx); err != nil {
				log.Error().Err(err).Msg("failed to prune stale agents")
			}
		}
	}
}
