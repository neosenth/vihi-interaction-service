package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/grpcreflect"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"vihi-interaction-service/internal/accountdeletion"
	"vihi-interaction-service/internal/client"
	"vihi-interaction-service/internal/config"
	"vihi-interaction-service/internal/handler"
	"vihi-interaction-service/internal/middleware"
	"vihi-interaction-service/internal/repository"
	"vihi-interaction-service/internal/service"
	natspkg "vihi-interaction-service/pkg/nats"

	"github.com/neosenth/vihi-gen-go/interaction/v1/interactionv1connect"
)

func main() {
	// Initialize structured logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	logger.Info("Starting vihi-interaction-service",
		"port", cfg.Server.Port,
		"host", cfg.Server.Host,
	)

	// Initialize database connection
	db, err := initDatabase(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()
	logger.Info("Connected to database")

	// Initialize Redis client
	var redisClient *redis.Client
	if cfg.Redis.Mode == "sentinel" {
		// Sentinel mode
		failoverOpts := &redis.FailoverOptions{
			MasterName:    cfg.Redis.MasterName,
			SentinelAddrs: cfg.Redis.SentinelAddrs,
			Password:      cfg.Redis.Password,
			DB:            cfg.Redis.DB,
		}
		if cfg.Redis.SentinelPassword != "" {
			failoverOpts.SentinelPassword = cfg.Redis.SentinelPassword
		}
		redisClient = redis.NewFailoverClient(failoverOpts)
		logger.Info("Initialized Redis client in sentinel mode",
			"master", cfg.Redis.MasterName,
			"sentinels", cfg.Redis.SentinelAddrs)
	} else {
		// Standalone mode
		redisClient = redis.NewClient(&redis.Options{
			Addr:     cfg.GetRedisAddr(),
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
		})
		logger.Info("Initialized Redis client in standalone mode", "addr", cfg.GetRedisAddr())
	}
	defer redisClient.Close()

	// Verify Redis connection
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		logger.Warn("Failed to connect to Redis, continuing without caching", "error", err)
	} else {
		logger.Info("Connected to Redis")
	}

	// Initialize NATS publisher
	natsPublisher, err := natspkg.NewPublisher(natspkg.PublisherConfig{
		Servers:       cfg.NATS.Servers,
		AuthToken:     cfg.NATS.AuthToken,
		SubjectEvents: cfg.NATS.SubjectEvents,
		WriteTimeout:  cfg.NATS.WriteTimeout,
		RequiredAcks:  cfg.NATS.RequiredAcks,
	})
	if err != nil {
		log.Fatalf("Failed to initialize NATS publisher: %v", err)
	}
	defer natsPublisher.Close()
	logger.Info("Initialized NATS publisher")

	// Initialize repositories
	likeRepo := repository.NewLikeRepository(db)
	commentRepo := repository.NewCommentRepository(db)
	shareRepo := repository.NewShareRepository(db)
	bookmarkRepo := repository.NewBookmarkRepository(db)
	viewRepo := repository.NewViewRepository(db)
	eventRepo := repository.NewEventRepository(db)
	eventLogRepo := repository.NewInteractionEventLogRepository(db)
	outboxRepo := repository.NewInteractionOutboxRepository(db)
	reportRepo := repository.NewReportRepository(db)
	statsRepo := repository.NewStatsRepository(db)
	flagsRepo := repository.NewInteractionFlagsRepository(db)

	// Initialize service
	interactionService := service.NewInteractionService(
		db,
		service.Config{
			MaxCommentLength:  cfg.Service.MaxCommentLength,
			ViewSessionWindow: cfg.Service.ViewSessionWindow,
			DefaultPageSize:   cfg.Service.DefaultPageSize,
			MaxPageSize:       cfg.Service.MaxPageSize,
			RedisKeyPrefix:    cfg.Redis.KeyPrefix,
			LikeRateLimit:     cfg.Service.LikeRateLimit,
			CommentRateLimit:  cfg.Service.CommentRateLimit,
		},
		redisClient,
		natsPublisher,
		likeRepo,
		commentRepo,
		shareRepo,
		bookmarkRepo,
		viewRepo,
		eventRepo,
		eventLogRepo,
		outboxRepo,
		reportRepo,
		statsRepo,
		flagsRepo,
	)
	outboxDispatcher := service.NewInteractionOutboxDispatcher(outboxRepo, natsPublisher)
	outboxDispatcher.Start()
	defer outboxDispatcher.Stop()
	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()
	deletionWorker := accountdeletion.NewWorker(db, cfg.NATS.Servers, cfg.NATS.AuthToken, cfg.NATS.UserEventSubject)
	if err := deletionWorker.Start(appCtx); err != nil {
		logger.Warn("Account deletion worker disabled", "error", err)
	} else {
		defer deletionWorker.Stop()
		logger.Info("Account deletion worker started")
	}

	// User client for resolving likers and comment authors (GetContentLikes,
	// Comment.User).
	var userClient *client.UserClient
	if cfg.UserService.URL != "" {
		userClient = client.NewUserClient(cfg.UserService.URL, cfg.UserService.Timeout)
		logger.Info("User service client enabled for interaction resolution")
		interactionService.SetMentionResolver(userClient)
		interactionService.SetBlockResolver(userClient)
	}

	contentClient := client.NewContentClient(cfg.ContentService.URL, cfg.ContentService.Timeout)
	interactionService.SetContentClient(contentClient)
	logger.Info("Content service client enabled for canonical notification thumbnails",
		"url", cfg.ContentService.URL)

	// Initialize handlers
	interactionHandler := handler.NewInteractionServiceHandler(interactionService, userClient)
	internalInteractionHandler := handler.NewInternalInteractionServiceHandler(interactionService)

	// Create interceptors
	interceptors := connect.WithInterceptors(
		middleware.NewAuthInterceptor(cfg),
	)

	// Create HTTP mux
	mux := http.NewServeMux()

	// Register interaction service
	path, h := interactionv1connect.NewInteractionServiceHandler(interactionHandler, interceptors)
	mux.Handle(path, h)

	// Register internal interaction service (service-to-service only)
	internalPath, internalH := interactionv1connect.NewInternalInteractionServiceHandler(internalInteractionHandler, interceptors)
	mux.Handle(internalPath, internalH)

	// Register gRPC reflection if enabled
	if cfg.Server.EnableReflection {
		reflector := grpcreflect.NewStaticReflector(
			interactionv1connect.InteractionServiceName,
			interactionv1connect.InternalInteractionServiceName,
		)
		mux.Handle(grpcreflect.NewHandlerV1(reflector))
		mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))
		logger.Info("gRPC reflection enabled")
	}

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Ready check endpoint
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		checks := []readinessCheck{
			readyCheck("database", pingReady(r.Context(), db.PingContext)),
			readyCheck("redis", func() error {
				ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				defer cancel()
				return redisClient.Ping(ctx).Err()
			}),
		}
		writeReadiness(w, checks)
	})

	// Create HTTP server with h2c for HTTP/2 without TLS
	server := &http.Server{
		Addr:    cfg.GetServerAddr(),
		Handler: h2c.NewHandler(mux, &http2.Server{}),
	}

	// Start server in goroutine
	go func() {
		logger.Info("Server listening", "addr", cfg.GetServerAddr())
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("Server forced to shutdown", "error", err)
	}

	logger.Info("Server stopped")
}

func initDatabase(cfg *config.Config) (*sqlx.DB, error) {
	// Open, not Connect: sqlx.Connect dials immediately, and on scale-to-zero that
	// means every bot that cold-starts the container wakes Postgres before anyone
	// has asked for data. database/sql pools lazily, so the first real query
	// dials. Connectivity is still proven before traffic shifts -- the
	// vihi-migrate job runs against this same database on every deploy.
	// See LAZY_DB_PLAN.md.
	db, err := sqlx.Open("postgres", cfg.GetDatabaseURL())
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)

	return db, nil
}

type readinessCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type readinessResponse struct {
	Status string           `json:"status"`
	Checks []readinessCheck `json:"checks"`
}

func readyCheck(name string, fn func() error) readinessCheck {
	if err := fn(); err != nil {
		return readinessCheck{Name: name, Status: "fail", Detail: err.Error()}
	}
	return readinessCheck{Name: name, Status: "ok"}
}

func pingReady(ctx context.Context, fn func(context.Context) error) func() error {
	return func() error {
		readyCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return fn(readyCtx)
	}
}

func checkHTTPDependency(ctx context.Context, baseURL string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/health", nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

func writeReadiness(w http.ResponseWriter, checks []readinessCheck) {
	status := http.StatusOK
	body := readinessResponse{Status: "ok", Checks: checks}
	for _, check := range checks {
		if check.Status != "ok" {
			status = http.StatusServiceUnavailable
			body.Status = "fail"
			break
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
