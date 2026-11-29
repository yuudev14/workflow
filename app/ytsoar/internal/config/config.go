package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	DefaultNodeMemoryLimitMB   = 256
	DefaultPythonMemoryLimitMB = 512

	// DefaultJWTSecret makes local dev easy. cmd/api refuses to start with it when APP_ENV is
	// production.
	DefaultJWTSecret = "secret"

	// DefaultEncryptionKey is for local dev only. cmd/api refuses it when APP_ENV is production.
	DefaultEncryptionKey = "ZGV2LW9ubHktZW5jcnlwdGlvbi1rZXktMzJieXRlcyE="
)

type Config struct {
	DBUrl      string
	LoggerMode string
	JWTSecret  string
	// EncryptionKey seals the auth provider secrets (base64 of 32 bytes).
	EncryptionKey string
	HTTPAddr      string

	// AppEnv turns on the production safety checks in cmd/api.
	AppEnv string

	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	CORSOrigins []string

	CookieSecure bool

	// admin seed, used on first boot when nobody has the admin role
	AdminUsername string
	AdminEmail    string
	AdminPassword string

	// OIDC. FrontendURL is where the callback sends the browser after sign-in. AuthPublicURL
	// is the browser base that the IdP redirects to (nginx strips /auth-api/ before the api).
	FrontendURL   string
	AuthPublicURL string

	// SMTP for the invite and password reset emails. An empty host writes them to the log.
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string

	// SandboxAddr is where the worker sends every dynamic node (ConnectorRuntime gRPC on
	// cmd/sandbox).
	SandboxAddr string

	SandboxListenAddr string

	// AgentURL is where the chat route sends a message (the agent service).
	AgentURL string

	// ConnectorsDir is the unified connectors tree (a directory named "connectors" with
	// <id>/{info.json, connector.py|connector.ts|connector.js}). The API serves the
	// metadata, and the sandbox runs from it. Empty disables connectors.
	ConnectorsDir string

	// worker tuning
	MaxParallelNodes    int           // nodes run concurrently within one playbook run
	PlaybookConcurrency int           // playbook runs one worker runs concurrently
	RunTimeout          time.Duration // cap for one whole playbook run
	WorkerStopGrace     time.Duration // time that running playbooks get to finish when the worker stops
	NodeTimeout         time.Duration // per-node execution timeout (sandbox fallback too)

	// sandbox subprocess memory caps. Keep concurrency x cap under the memory limit of the
	// sandbox container.
	NodeMemoryLimitMB   int // V8 --max-old-space-size for JS/TS subprocesses
	PythonMemoryLimitMB int // RLIMIT_AS the python harnesses apply to themselves
}

// Load reads .env (if it exists) and builds the root configuration.
func Load() Config {
	return LoadFrom("")
}

// LoadFrom loads the configuration with the given dotenv path. An empty path uses ./.env.
func LoadFrom(dest string) Config {
	if dest == "" {
		_ = godotenv.Load("./.env")
	} else {
		_ = godotenv.Load(dest)
	}

	return Config{
		DBUrl:         getDbUrl(),
		LoggerMode:    getEnvOr("LOGGER_MODE", "DEBUG"),
		JWTSecret:     getEnvOr("JWT_SECRET", DefaultJWTSecret),
		EncryptionKey: getEnvOr("YTSOAR_ENCRYPTION_KEY", DefaultEncryptionKey),
		HTTPAddr:      getEnvOr("HTTP_ADDR", ":8080"),

		AppEnv:          getEnvOr("APP_ENV", "development"),
		AccessTokenTTL:  time.Duration(getEnvIntOr("ACCESS_TOKEN_TTL_MINUTES", 15)) * time.Minute,
		RefreshTokenTTL: time.Duration(getEnvIntOr("REFRESH_TOKEN_TTL_HOURS", 168)) * time.Hour,
		CORSOrigins:     getEnvListOr("CORS_ORIGINS", []string{"http://localhost:9999", "http://localhost:3000"}),
		CookieSecure:    getEnvBoolOr("COOKIE_SECURE", false),
		AdminUsername:   getEnvOr("ADMIN_USERNAME", "admin"),
		AdminEmail:      getEnvOr("ADMIN_EMAIL", "admin@ytsoar.local"),
		AdminPassword:   os.Getenv("ADMIN_PASSWORD"),

		FrontendURL:   getEnvOr("FRONTEND_URL", "http://localhost:9999"),
		AuthPublicURL: getEnvOr("AUTH_PUBLIC_URL", "http://localhost:9999/auth-api"),

		SMTPHost:     os.Getenv("SMTP_HOST"),
		SMTPPort:     getEnvIntOr("SMTP_PORT", 587),
		SMTPUsername: os.Getenv("SMTP_USERNAME"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:     getEnvOr("SMTP_FROM", "ytsoar@localhost"),

		SandboxAddr:       getEnvOr("SANDBOX_ADDR", "localhost:50052"),
		AgentURL:          getEnvOr("AGENT_URL", "http://localhost:8000"),
		SandboxListenAddr: getEnvOr("SANDBOX_LISTEN_ADDR", ":50052"),
		ConnectorsDir:     getEnvOr("CONNECTORS_DIR", ""),

		MaxParallelNodes:    getEnvIntOr("MAX_PARALLEL_NODES", 4),
		PlaybookConcurrency: getEnvIntOr("PLAYBOOK_CONCURRENCY", 1),
		RunTimeout:          time.Duration(getEnvPositiveIntOr("RUN_TIMEOUT_MINUTES", 60)) * time.Minute,
		WorkerStopGrace:     time.Duration(getEnvPositiveIntOr("WORKER_STOP_GRACE_SECONDS", 20)) * time.Second,
		NodeTimeout:         time.Duration(getEnvIntOr("NODE_TIMEOUT_SECONDS", 300)) * time.Second,

		NodeMemoryLimitMB:   getEnvIntOr("NODE_MEMORY_LIMIT_MB", DefaultNodeMemoryLimitMB),
		PythonMemoryLimitMB: getEnvIntOr("PYTHON_MEMORY_LIMIT_MB", DefaultPythonMemoryLimitMB),
	}
}

func getDbUrl() string {
	return fmt.Sprintf(
		"postgres://%v:%v@%v:%v/%v?sslmode=disable",
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_NAME"),
	)
}

func getEnvOr(key string, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

// getEnvIntOr parses an integer env var. Unset or invalid values use the fallback.
func getEnvIntOr(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return n
}

// getEnvPositiveIntOr is for limits. 0 or less would become the River default (1 minute)
// or "no limit", so it uses the fallback.
func getEnvPositiveIntOr(key string, fallback int) int {
	if n := getEnvIntOr(key, fallback); n > 0 {
		return n
	}
	return fallback
}

func getEnvBoolOr(key string, fallback bool) bool {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return fallback
	}
	return b
}

// getEnvListOr reads a comma-separated env var and trims blanks.
func getEnvListOr(key string, fallback []string) []string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}

	parts := strings.Split(val, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}
