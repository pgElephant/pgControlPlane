package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

type Config struct {
	NodeID            string        `mapstructure:"node_id"`
	ControlPlaneURL   string        `mapstructure:"controlplane_url"`
	ListenPort        int           `mapstructure:"listen_port"`
	HeartbeatInterval time.Duration `mapstructure:"heartbeat_interval"`
	PostgresDataDir   string        `mapstructure:"postgres_data_dir"`
	PostgresBinDir    string        `mapstructure:"postgres_bin_dir"`
	LogLevel          string        `mapstructure:"log_level"`
}

type AgentCommand struct {
	ID         string                 `json:"id"`
	NodeID     string                 `json:"node_id"`
	Type       string                 `json:"type"`
	Parameters map[string]interface{} `json:"parameters"`
	Timeout    time.Duration          `json:"timeout"`
}

type Agent struct {
	cfg        *Config
	httpClient *http.Client
}

func main() {
	if err := run(); err != nil {
		log.Fatal().Err(err).Msg("agent failed")
	}
}

func run() error {
	// Load configuration
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Setup logging
	setupLogging(cfg.LogLevel)

	log.Info().Str("node_id", cfg.NodeID).Msg("starting pgControlPlane agent")

	agent := &Agent{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}

	// Register with control plane
	if err := agent.register(); err != nil {
		log.Error().Err(err).Msg("failed to register with control plane")
	}

	// Start heartbeat goroutine
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go agent.startHeartbeat(ctx)

	// Start HTTP server for receiving commands
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/commands", agent.handleCommand)
	mux.HandleFunc("/healthz", agent.handleHealth)

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.ListenPort),
		Handler: mux,
	}

	go func() {
		log.Info().Int("port", cfg.ListenPort).Msg("agent HTTP server started")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error().Err(err).Msg("HTTP server failed")
		}
	}()

	// Wait for interrupt signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	log.Info().Msg("shutting down gracefully...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("server shutdown failed")
	}

	log.Info().Msg("agent stopped")
	return nil
}

func loadConfig() (*Config, error) {
	v := viper.New()

	// Set defaults
	v.SetDefault("listen_port", 8090)
	v.SetDefault("heartbeat_interval", 30*time.Second)
	v.SetDefault("log_level", "info")
	v.SetDefault("postgres_bin_dir", "/usr/local/pgsql/bin")

	// Load from environment
	v.SetEnvPrefix("PGCP_AGENT")
	v.AutomaticEnv()

	// Load from config file if specified
	if cfgFile := os.Getenv("PGCP_AGENT_CONFIG"); cfgFile != "" {
		v.SetConfigFile(cfgFile)
		if err := v.ReadInConfig(); err != nil {
			return nil, err
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	// Validate required fields
	if cfg.NodeID == "" {
		return nil, fmt.Errorf("node_id is required")
	}
	if cfg.ControlPlaneURL == "" {
		return nil, fmt.Errorf("controlplane_url is required")
	}

	return &cfg, nil
}

func setupLogging(level string) {
	logLevel, err := zerolog.ParseLevel(level)
	if err != nil {
		logLevel = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(logLevel)
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
}

func (a *Agent) register() error {
	url := fmt.Sprintf("%s/api/v1/agents/register", a.cfg.ControlPlaneURL)

	reqBody := map[string]interface{}{
		"node_id": a.cfg.NodeID,
		"address": fmt.Sprintf("localhost:%d", a.cfg.ListenPort),
		"version": "1.0.0",
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("registration failed with status: %d", resp.StatusCode)
	}

	log.Info().Msg("registered with control plane")
	return nil
}

func (a *Agent) startHeartbeat(ctx context.Context) {
	ticker := time.NewTicker(a.cfg.HeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.sendHeartbeat(); err != nil {
				log.Error().Err(err).Msg("heartbeat failed")
			}
		}
	}
}

func (a *Agent) sendHeartbeat() error {
	url := fmt.Sprintf("%s/api/v1/agents/heartbeat", a.cfg.ControlPlaneURL)

	reqBody := map[string]interface{}{
		"node_id": a.cfg.NodeID,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("heartbeat failed with status: %d", resp.StatusCode)
	}

	log.Debug().Msg("heartbeat sent")
	return nil
}

func (a *Agent) handleCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var cmd AgentCommand
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	log.Info().Str("command_id", cmd.ID).Str("type", cmd.Type).Msg("received command")

	// Execute command
	var err error
	switch cmd.Type {
	case "promote":
		err = a.executePromote()
	case "demote":
		err = a.executeDemote()
	case "healthcheck":
		err = a.executeHealthCheck()
	case "reload":
		err = a.executeReload()
	case "backup":
		err = a.executeBackup(cmd.Parameters)
	default:
		err = fmt.Errorf("unknown command type: %s", cmd.Type)
	}

	if err != nil {
		log.Error().Err(err).Str("command_id", cmd.ID).Msg("command execution failed")
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	log.Info().Str("command_id", cmd.ID).Msg("command executed successfully")

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "success",
		"message": "command executed",
	})
}

func (a *Agent) executePromote() error {
	log.Info().Msg("promoting node to primary")

	// Execute pg_ctl promote
	pgCtl := fmt.Sprintf("%s/pg_ctl", a.cfg.PostgresBinDir)
	cmd := exec.Command(pgCtl, "promote", "-D", a.cfg.PostgresDataDir)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("promotion failed: %w, output: %s", err, string(output))
	}

	log.Info().Str("output", string(output)).Msg("promotion completed")
	return nil
}

func (a *Agent) executeDemote() error {
	log.Info().Msg("demoting node to replica")
	// Implementation would involve reconfiguring PostgreSQL as a replica
	return nil
}

func (a *Agent) executeHealthCheck() error {
	log.Debug().Msg("performing health check")

	// Check if PostgreSQL is running
	pgCtl := fmt.Sprintf("%s/pg_ctl", a.cfg.PostgresBinDir)
	cmd := exec.Command(pgCtl, "status", "-D", a.cfg.PostgresDataDir)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("PostgreSQL is not running: %w", err)
	}

	return nil
}

func (a *Agent) executeReload() error {
	log.Info().Msg("reloading PostgreSQL configuration")

	pgCtl := fmt.Sprintf("%s/pg_ctl", a.cfg.PostgresBinDir)
	cmd := exec.Command(pgCtl, "reload", "-D", a.cfg.PostgresDataDir)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("reload failed: %w, output: %s", err, string(output))
	}

	log.Info().Str("output", string(output)).Msg("reload completed")
	return nil
}

func (a *Agent) executeBackup(params map[string]interface{}) error {
	log.Info().Interface("params", params).Msg("executing backup")
	// Implementation would use pgBackRest or pg_basebackup
	return nil
}

func (a *Agent) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "healthy",
		"node_id":   a.cfg.NodeID,
		"timestamp": time.Now(),
	})
}
