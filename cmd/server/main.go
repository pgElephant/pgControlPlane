package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/pgElephant/pgControlPlane/internal/agent"
	"github.com/pgElephant/pgControlPlane/internal/cluster"
	"github.com/pgElephant/pgControlPlane/internal/reconciler"
	"github.com/pgElephant/pgControlPlane/internal/websocket"
	"github.com/pgElephant/pgControlPlane/pkg/config"
	"github.com/pgElephant/pgControlPlane/pkg/database"
	"github.com/pgElephant/pgControlPlane/pkg/health"
	"github.com/pgElephant/pgControlPlane/pkg/telemetry"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	if err := run(); err != nil {
		log.Fatal().Err(err).Msg("server failed")
	}
}

func run() error {
	// Load configuration
	cfgPath := os.Getenv("PGCP_CONFIG")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Setup logging
	setupLogging(cfg.Observability.Logging)

	log.Info().Msg("starting pgControlPlane server")

	// Initialize database
	db, err := database.New(&cfg.Database)
	if err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}
	defer db.Close()

	// Run migrations
	ctx := context.Background()
	if err := db.RunMigrations(ctx, cfg.Database.MigrationsPath); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	// Initialize telemetry
	tel, err := telemetry.New(&cfg.Observability)
	if err != nil {
		return fmt.Errorf("failed to initialize telemetry: %w", err)
	}
	defer tel.Shutdown(ctx)

	// Initialize components
	clusterMgr := cluster.NewManager(db.Pool())
	agentCoord := agent.NewCoordinator(db.Pool(), &cfg.Agents)
	recon := reconciler.NewReconciler(db.Pool(), &cfg.Reconciler, &cfg.Features, &cfg.Agents)
	wsMgr := websocket.NewManager()
	healthChecker := health.NewChecker(db)

	// Start background services
	go recon.Start(ctx)
	go agentCoord.StartPruneLoop(ctx)

	// Setup HTTP server
	r := setupRouter(cfg, clusterMgr, agentCoord, wsMgr, healthChecker, tel)

	// Setup metrics server
	metricsServer := setupMetricsServer(cfg)
	go func() {
		log.Info().Int("port", cfg.Observability.Metrics.Port).Msg("starting metrics server")
		if err := metricsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error().Err(err).Msg("metrics server failed")
		}
	}()

	// Setup main HTTP server
	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.HTTPPort),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Start HTTP server
	go func() {
		log.Info().Int("port", cfg.Server.HTTPPort).Msg("starting HTTP server")
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error().Err(err).Msg("HTTP server failed")
		}
	}()

	// Wait for interrupt signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	log.Info().Msg("shutting down gracefully...")

	// Shutdown with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("HTTP server shutdown failed")
	}

	if err := metricsServer.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("metrics server shutdown failed")
	}

	recon.Stop()

	log.Info().Msg("server stopped")
	return nil
}

func setupLogging(cfg config.LoggingConfig) {
	level, err := zerolog.ParseLevel(cfg.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)

	if cfg.Format == "text" {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	}

	log.Info().Str("level", level.String()).Str("format", cfg.Format).Msg("logging configured")
}

func setupRouter(
	cfg *config.Config,
	clusterMgr *cluster.Manager,
	agentCoord *agent.Coordinator,
	wsMgr *websocket.Manager,
	healthChecker *health.Checker,
	tel *telemetry.Telemetry,
) *chi.Mux {
	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))

	// CORS
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Health endpoints
	r.Get("/healthz", healthChecker.LivenessHandler)
	r.Get("/readyz", healthChecker.ReadinessHandler)

	// API v1
	r.Route("/api/v1", func(r chi.Router) {
		// Public endpoints
		r.Post("/auth/login", handleLogin)

		// Protected endpoints (would add JWT middleware here)
		r.Group(func(r chi.Router) {
			// Clusters
			r.Get("/clusters", handleListClusters(clusterMgr))
			r.Post("/clusters", handleCreateCluster(clusterMgr))
			r.Get("/clusters/{id}", handleGetCluster(clusterMgr))
			r.Put("/clusters/{id}", handleUpdateCluster(clusterMgr))
			r.Delete("/clusters/{id}", handleDeleteCluster(clusterMgr))
			r.Get("/clusters/{id}/status", handleGetClusterStatus(clusterMgr))
			r.Get("/clusters/{id}/topology", handleGetClusterTopology(clusterMgr))

			// Nodes
			r.Get("/clusters/{cluster_id}/nodes", handleListNodes(clusterMgr))
			r.Post("/clusters/{cluster_id}/nodes", handleAddNode(clusterMgr))
			r.Get("/clusters/{cluster_id}/nodes/{node_id}", handleGetNode(clusterMgr))
			r.Put("/clusters/{cluster_id}/nodes/{node_id}", handleUpdateNode(clusterMgr))
			r.Delete("/clusters/{cluster_id}/nodes/{node_id}", handleRemoveNode(clusterMgr))
			r.Post("/clusters/{cluster_id}/nodes/{node_id}/promote", handlePromoteNode(clusterMgr, agentCoord))

			// Agents
			r.Post("/agents/register", handleRegisterAgent(agentCoord))
			r.Post("/agents/heartbeat", handleAgentHeartbeat(agentCoord))

			// WebSocket
			r.Get("/ws", wsMgr.HandleConnection)
		})
	})

	// API documentation
	r.Get("/api/docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/api/docs/swagger", http.StatusFound)
	})

	return r
}

func setupMetricsServer(cfg *config.Config) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	return &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Observability.Metrics.Port),
		Handler: mux,
	}
}

// Handler implementations (simplified - would be in separate files)

func handleLogin(w http.ResponseWriter, r *http.Request) {
	// TODO: Implement proper authentication
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"access_token": "demo-token", "expires_in": 86400}`)
}

func handleListClusters(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clusters, err := mgr.ListClusters(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respondJSON(w, clusters)
	}
}

func handleCreateCluster(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// TODO: Parse request body and create cluster
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"message": "cluster created"}`)
	}
}

func handleGetCluster(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		cluster, err := mgr.GetCluster(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		respondJSON(w, cluster)
	}
}

func handleUpdateCluster(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// TODO: Implement
		w.WriteHeader(http.StatusOK)
	}
}

func handleDeleteCluster(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if err := mgr.DeleteCluster(r.Context(), id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleGetClusterStatus(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		status, err := mgr.GetClusterStatus(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respondJSON(w, status)
	}
}

func handleGetClusterTopology(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// TODO: Implement topology visualization
		w.WriteHeader(http.StatusOK)
	}
}

func handleListNodes(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clusterID := chi.URLParam(r, "cluster_id")
		nodes, err := mgr.ListNodes(r.Context(), clusterID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respondJSON(w, nodes)
	}
}

func handleAddNode(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// TODO: Parse request and add node
		w.WriteHeader(http.StatusCreated)
	}
}

func handleGetNode(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nodeID := chi.URLParam(r, "node_id")
		node, err := mgr.GetNode(r.Context(), nodeID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		respondJSON(w, node)
	}
}

func handleUpdateNode(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// TODO: Implement
		w.WriteHeader(http.StatusOK)
	}
}

func handleRemoveNode(mgr *cluster.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nodeID := chi.URLParam(r, "node_id")
		if err := mgr.RemoveNode(r.Context(), nodeID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handlePromoteNode(mgr *cluster.Manager, coord *agent.Coordinator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nodeID := chi.URLParam(r, "node_id")
		node, err := mgr.GetNode(r.Context(), nodeID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}

		if err := coord.SendPromoteCommand(r.Context(), node); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		node.Role = "primary"
		if err := mgr.UpdateNode(r.Context(), node); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		respondJSON(w, map[string]string{"message": "node promoted"})
	}
}

func handleRegisterAgent(coord *agent.Coordinator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// TODO: Parse request and register agent
		w.WriteHeader(http.StatusCreated)
	}
}

func handleAgentHeartbeat(coord *agent.Coordinator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// TODO: Parse request and update heartbeat
		w.WriteHeader(http.StatusOK)
	}
}

func respondJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	// TODO: Use proper JSON encoder
	fmt.Fprintf(w, `{"data": %v}`, data)
}
