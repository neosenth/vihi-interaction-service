package config

import (
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds the application configuration
type Config struct {
	Server         ServerConfig
	Database       DatabaseConfig
	Redis          RedisConfig
	NATS           NATSConfig
	Service        ServiceConfig
	UserService    UserServiceConfig
	ContentService ContentServiceConfig
}

// ServerConfig holds server-related configuration
type ServerConfig struct {
	Port             int
	Host             string
	ReadTimeout      time.Duration
	WriteTimeout     time.Duration
	ShutdownTimeout  time.Duration
	EnableReflection bool
}

// DatabaseConfig holds database-related configuration
type DatabaseConfig struct {
	URL             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// RedisConfig holds Redis-related configuration
type RedisConfig struct {
	Addr             string
	Mode             string
	MasterName       string
	SentinelAddrs    []string
	Password         string
	SentinelPassword string
	DB               int
	KeyPrefix        string
}

// NATSConfig holds NATS-related configuration
type NATSConfig struct {
	Servers          []string
	AuthToken        string
	SubjectEvents    string
	UserEventSubject string
	WriteTimeout     time.Duration
	RequiredAcks     int
}

// ServiceConfig holds service-specific configuration
type ServiceConfig struct {
	// Comment settings
	MaxCommentLength    int
	MaxCommentsPerVideo int

	// View deduplication
	ViewSessionWindow time.Duration

	// Rate limiting
	LikeRateLimit    int // Per minute
	CommentRateLimit int // Per minute
	EventBatchSize   int

	// Pagination
	DefaultPageSize int
	MaxPageSize     int

	// Internal endpoints configuration
	InternalEndpoints map[string]bool // Service-to-service only RPCs
	ServiceName       string          // Name of this service
}

// UserServiceConfig holds User Service client configuration
type UserServiceConfig struct {
	URL      string
	Timeout  time.Duration
	CacheTTL time.Duration
}

// ContentServiceConfig holds Content Service (InternalContentService) client configuration.
type ContentServiceConfig struct {
	URL     string
	Timeout time.Duration
}

// Load loads configuration from environment variables
func Load() (*Config, error) {
	// Load .env file if it exists
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, relying on environment variables")
	}

	cfg := &Config{
		Server: ServerConfig{
			Port:             getEnvInt("SERVER_PORT", 8003),
			Host:             getEnv("SERVER_HOST", "0.0.0.0"),
			ReadTimeout:      getEnvDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:     getEnvDuration("SERVER_WRITE_TIMEOUT", 30*time.Second),
			ShutdownTimeout:  getEnvDuration("SERVER_SHUTDOWN_TIMEOUT", 15*time.Second),
			EnableReflection: getEnvBool("SERVER_ENABLE_REFLECTION", true),
		},
		Database: DatabaseConfig{
			URL:             getDatabaseURL(),
			MaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 25),
			ConnMaxLifetime: getEnvDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
		},
		Redis: RedisConfig{
			Addr:             getEnv("REDIS_ADDR", "localhost:6379"),
			Mode:             getEnv("REDIS_MODE", "standalone"),
			MasterName:       getEnv("REDIS_MASTER_NAME", "mymaster"),
			SentinelAddrs:    getEnvSlice("REDIS_SENTINEL_ADDRS", nil),
			Password:         getEnv("REDIS_PASSWORD", ""),
			SentinelPassword: getEnv("REDIS_SENTINEL_PASSWORD", ""),
			DB:               getEnvInt("REDIS_DB", 1),
			KeyPrefix:        getEnv("REDIS_KEY_PREFIX", "interaction-service"),
		},
		NATS: NATSConfig{
			Servers:          getEnvSlice("NATS_SERVERS", []string{"nats://localhost:4222"}),
			AuthToken:        getEnv("NATS_AUTH_TOKEN", ""),
			SubjectEvents:    getEnv("NATS_SUBJECT_EVENTS", "vihi.interaction.engagement.events.v1"),
			UserEventSubject: getEnv("NATS_SUBJECT_USER_EVENTS", "vihi.user.events.v1"),
			WriteTimeout:     getEnvDuration("NATS_PUBLISH_TIMEOUT", 10*time.Second),
			RequiredAcks:     getEnvInt("NATS_REQUIRED_ACKS", -1),
		},
		Service: ServiceConfig{
			MaxCommentLength:    getEnvInt("MAX_COMMENT_LENGTH", 1000),
			MaxCommentsPerVideo: getEnvInt("MAX_COMMENTS_PER_VIDEO", 10000),
			ViewSessionWindow:   getEnvDuration("VIEW_SESSION_WINDOW", 30*time.Minute),
			LikeRateLimit:       getEnvInt("LIKE_RATE_LIMIT", 100),
			CommentRateLimit:    getEnvInt("COMMENT_RATE_LIMIT", 30),
			EventBatchSize:      getEnvInt("EVENT_BATCH_SIZE", 50),
			DefaultPageSize:     getEnvInt("DEFAULT_PAGE_SIZE", 20),
			MaxPageSize:         getEnvInt("MAX_PAGE_SIZE", 100),
			InternalEndpoints:   make(map[string]bool),
			ServiceName:         getEnv("SERVICE_NAME", "interaction-service"),
		},
		UserService: UserServiceConfig{
			URL:      getEnv("USER_SERVICE_URL", "http://localhost:8001"),
			Timeout:  getEnvDuration("USER_SERVICE_TIMEOUT", 5*time.Second),
			CacheTTL: getEnvDuration("USER_SERVICE_CACHE_TTL", 5*time.Minute),
		},
		ContentService: ContentServiceConfig{
			URL:     strings.TrimSpace(getEnv("CONTENT_SERVICE_URL", "")),
			Timeout: getEnvDuration("CONTENT_SERVICE_TIMEOUT", 10*time.Second),
		},
	}

	// Initialize Internal Endpoints (service-to-service only, NOT accessible via gateway)
	cfg.Service.InternalEndpoints = map[string]bool{
		"/interaction.v1.InternalInteractionService/GetUserEngagementProfile":         true, // ML/personalization
		"/interaction.v1.InternalInteractionService/BatchGetContentInteractionStates": true, // Performance optimization
		"/interaction.v1.InternalInteractionService/GetUserBookmarks":                 true, // feed-service GetBookmarkFeed
		"/interaction.v1.InternalInteractionService/GetGuestFunnel":                   true, // admin-service guest-funnel report
		// NOTE: GetUserLikes and GetUserBookmarks (public) are client-facing (accessible via gateway with auth)
	}

	// Validate required configuration
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// validate checks that required configuration values are set
func (c *Config) validate() error {
	// Database Configuration
	if c.Database.URL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.Database.MaxOpenConns <= 0 {
		return fmt.Errorf("DB_MAX_OPEN_CONNS must be positive")
	}
	if c.Database.MaxIdleConns <= 0 {
		return fmt.Errorf("DB_MAX_IDLE_CONNS must be positive")
	}

	// NATS Configuration
	if len(c.NATS.Servers) == 0 {
		return fmt.Errorf("NATS_SERVERS is required")
	}
	if c.NATS.AuthToken == "" {
		return fmt.Errorf("NATS_AUTH_TOKEN is required")
	}
	if c.NATS.SubjectEvents == "" {
		return fmt.Errorf("NATS_SUBJECT_EVENTS is required")
	}
	if err := validateRequiredSetting("NATS_SUBJECT_EVENTS", c.NATS.SubjectEvents); err != nil {
		return err
	}

	// Server Configuration
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("SERVER_PORT must be between 1-65535, got %d", c.Server.Port)
	}
	if c.Server.Host == "" {
		return fmt.Errorf("SERVER_HOST is required")
	}

	// Service Configuration
	if c.Service.MaxCommentLength <= 0 {
		return fmt.Errorf("MAX_COMMENT_LENGTH must be positive")
	}
	if c.Service.DefaultPageSize <= 0 {
		return fmt.Errorf("DEFAULT_PAGE_SIZE must be positive")
	}
	if c.Service.MaxPageSize <= 0 {
		return fmt.Errorf("MAX_PAGE_SIZE must be positive")
	}
	if c.Service.MaxPageSize < c.Service.DefaultPageSize {
		return fmt.Errorf("MAX_PAGE_SIZE must be >= DEFAULT_PAGE_SIZE")
	}

	// Redis Configuration
	if c.Redis.Mode == "sentinel" && len(c.Redis.SentinelAddrs) == 0 {
		return fmt.Errorf("REDIS_SENTINEL_ADDRS is required when REDIS_MODE=sentinel")
	}
	if c.Redis.Mode != "sentinel" && c.Redis.Addr == "" {
		return fmt.Errorf("REDIS_ADDR is required")
	}

	// User Service Configuration
	if err := validateUpstreamServiceURL("USER_SERVICE_URL", c.UserService.URL); err != nil {
		return err
	}
	if err := validateUpstreamServiceURL("CONTENT_SERVICE_URL", c.ContentService.URL); err != nil {
		return err
	}

	return nil
}

// GetDatabaseURL returns the PostgreSQL connection string
func (c *Config) GetDatabaseURL() string {
	return c.Database.URL
}

// GetRedisAddr returns the Redis address
func (c *Config) GetRedisAddr() string {
	return c.Redis.Addr
}

func getDatabaseURL() string {
	if url := os.Getenv("DATABASE_URL"); url != "" {
		return url
	}
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "vihi")
	password := getEnv("DB_PASSWORD", "vihi123")
	name := getEnv("DB_NAME", "vihi_interaction_db")
	sslmode := getEnv("DB_SSLMODE", "disable")

	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		user, password, host, port, name, sslmode)
}

// GetServerAddr returns the server address
func (c *Config) GetServerAddr() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}

// Helper functions

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}

func getEnvSlice(key string, defaultValue []string) []string {
	if value := os.Getenv(key); value != "" {
		return strings.Split(value, ",")
	}
	return defaultValue
}

func validateRequiredSetting(envKey, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", envKey)
	}
	if _, inCluster := os.LookupEnv("KUBERNETES_SERVICE_HOST"); inCluster {
		if explicit, set := os.LookupEnv(envKey); !set || strings.TrimSpace(explicit) == "" {
			return fmt.Errorf("%s must be explicitly set when running in Kubernetes", envKey)
		}
	}
	return nil
}

func validateUpstreamServiceURL(envKey, raw string) error {
	if err := validateRequiredSetting(envKey, raw); err != nil {
		return err
	}
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("%s must be a valid URL: %w", envKey, err)
	}
	if _, inCluster := os.LookupEnv("KUBERNETES_SERVICE_HOST"); inCluster && isLoopbackHost(parsed.Hostname()) {
		return fmt.Errorf("%s cannot use a loopback host when running in Kubernetes", envKey)
	}
	return nil
}

func isLoopbackHost(host string) bool {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return false
	}
	if strings.EqualFold(trimmed, "localhost") {
		return true
	}
	ip := net.ParseIP(trimmed)
	return ip != nil && ip.IsLoopback()
}
