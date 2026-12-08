// Package config loads and validates application configuration from
// environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Version is the CMS version. Override at build time with:
//
//	-ldflags "-X nusacms/internal/config.Version=1.0.0"
var Version = "0.1.0-dev"

// Config is the root application configuration.
type Config struct {
	Env      string
	HTTP     HTTPConfig
	Database DatabaseConfig
	Log      LogConfig
	Auth     AuthConfig
	Media    MediaConfig
}

// HTTPConfig holds HTTP server settings.
type HTTPConfig struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
	MaxHeaderBytes    int
}

// DatabaseConfig holds PostgreSQL pool settings.
type DatabaseConfig struct {
	URL               string
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration
	ConnectTimeout    time.Duration
}

// LogConfig holds logging settings.
type LogConfig struct {
	Level  slog.Level
	Format string // "text" or "json"
}

// AuthConfig holds authentication, session and CSRF settings.
type AuthConfig struct {
	CSRFSecret       string // minimal 32 karakter; jangan pernah dicatat di log
	CookieSecure     bool   // default true di production
	SessionTTL       time.Duration
	RememberTTL      time.Duration
	IdleTimeout      time.Duration
	MaxLoginAttempts int
	MaxIPAttempts    int
	AttemptWindow    time.Duration
	LockDuration     time.Duration
	LoginRateLimit   int // maksimum POST /login per menit per IP
}

// MediaConfig holds media library settings.
type MediaConfig struct {
	Dir     string // folder penyimpanan file upload
	BaseURL string // awalan URL publik, mis. "/uploads"
}

// IsProduction reports whether the app runs in production mode.
func (c Config) IsProduction() bool { return c.Env == "production" }

// Load reads configuration from the environment and validates it.
// All problems are reported together.
func Load() (Config, error) {
	l := &loader{}

	env := strings.ToLower(l.str("APP_ENV", "development"))

	format := strings.ToLower(l.str("LOG_FORMAT", ""))
	if format == "" {
		if env == "production" {
			format = "json"
		} else {
			format = "text"
		}
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(l.str("LOG_LEVEL", "info"))); err != nil {
		l.errs = append(l.errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	cfg := Config{
		Env: env,
		HTTP: HTTPConfig{
			Addr:              l.str("HTTP_ADDR", ":8080"),
			ReadHeaderTimeout: l.duration("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
			ReadTimeout:       l.duration("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:      l.duration("HTTP_WRITE_TIMEOUT", 30*time.Second),
			IdleTimeout:       l.duration("HTTP_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout:   l.duration("HTTP_SHUTDOWN_TIMEOUT", 20*time.Second),
			MaxHeaderBytes:    l.int("HTTP_MAX_HEADER_BYTES", 1<<20),
		},
		Database: DatabaseConfig{
			URL:               l.str("DATABASE_URL", ""),
			MaxConns:          int32(l.int("DB_MAX_CONNS", 10)),
			MinConns:          int32(l.int("DB_MIN_CONNS", 1)),
			MaxConnLifetime:   l.duration("DB_MAX_CONN_LIFETIME", 30*time.Minute),
			MaxConnIdleTime:   l.duration("DB_MAX_CONN_IDLE_TIME", 10*time.Minute),
			HealthCheckPeriod: l.duration("DB_HEALTH_CHECK_PERIOD", time.Minute),
			ConnectTimeout:    l.duration("DB_CONNECT_TIMEOUT", 5*time.Second),
		},
		Log: LogConfig{Level: level, Format: format},
		Auth: AuthConfig{
			CSRFSecret:       l.str("CSRF_SECRET", ""),
			CookieSecure:     l.bool("COOKIE_SECURE", env == "production"),
			SessionTTL:       l.duration("SESSION_TTL", 12*time.Hour),
			RememberTTL:      l.duration("SESSION_REMEMBER_TTL", 720*time.Hour),
			IdleTimeout:      l.duration("SESSION_IDLE_TIMEOUT", 2*time.Hour),
			MaxLoginAttempts: l.int("LOGIN_MAX_ATTEMPTS", 5),
			MaxIPAttempts:    l.int("LOGIN_MAX_IP_ATTEMPTS", 30),
			AttemptWindow:    l.duration("LOGIN_ATTEMPT_WINDOW", 15*time.Minute),
			LockDuration:     l.duration("LOGIN_LOCK_DURATION", 15*time.Minute),
			LoginRateLimit:   l.int("LOGIN_RATE_LIMIT_PER_MIN", 10),
		},
		Media: MediaConfig{
			Dir:     l.str("MEDIA_DIR", "data/uploads"),
			BaseURL: strings.TrimRight(l.str("MEDIA_BASE_URL", "/uploads"), "/"),
		},
	}

	cfg.validate(l)

	if len(l.errs) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(l.errs...))
	}
	return cfg, nil
}

// reservedPrefixes tidak boleh dipakai sebagai MEDIA_BASE_URL.
var reservedPrefixes = []string{"/admin", "/static", "/api", "/install", "/login", "/logout", "/healthz", "/readyz"}

func (c Config) validate(l *loader) {
	switch c.Env {
	case "development", "staging", "production":
	default:
		l.errs = append(l.errs, fmt.Errorf("APP_ENV must be development, staging or production (got %q)", c.Env))
	}
	if c.Log.Format != "text" && c.Log.Format != "json" {
		l.errs = append(l.errs, fmt.Errorf("LOG_FORMAT must be text or json (got %q)", c.Log.Format))
	}
	if c.Database.URL == "" {
		l.errs = append(l.errs, errors.New("DATABASE_URL is required"))
	}
	if c.Database.MaxConns < 1 {
		l.errs = append(l.errs, errors.New("DB_MAX_CONNS must be >= 1"))
	}
	if c.Database.MinConns < 0 || c.Database.MinConns > c.Database.MaxConns {
		l.errs = append(l.errs, errors.New("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS"))
	}
	if c.HTTP.Addr == "" {
		l.errs = append(l.errs, errors.New("HTTP_ADDR must not be empty"))
	}

	// Nilai rahasia sengaja tidak dimasukkan ke pesan error.
	if len(c.Auth.CSRFSecret) < 32 {
		l.errs = append(l.errs, errors.New("CSRF_SECRET is required and must be at least 32 characters"))
	}
	if c.Env == "production" && !c.Auth.CookieSecure {
		l.errs = append(l.errs, errors.New("COOKIE_SECURE must be true in production"))
	}
	if c.Auth.SessionTTL <= 0 || c.Auth.RememberTTL <= 0 || c.Auth.IdleTimeout <= 0 ||
		c.Auth.AttemptWindow <= 0 || c.Auth.LockDuration <= 0 {
		l.errs = append(l.errs, errors.New("SESSION_* and LOGIN_* durations must be > 0"))
	}
	if c.Auth.MaxLoginAttempts < 1 || c.Auth.MaxIPAttempts < 1 || c.Auth.LoginRateLimit < 1 {
		l.errs = append(l.errs, errors.New("LOGIN_MAX_ATTEMPTS, LOGIN_MAX_IP_ATTEMPTS and LOGIN_RATE_LIMIT_PER_MIN must be >= 1"))
	}

	if c.Media.Dir == "" {
		l.errs = append(l.errs, errors.New("MEDIA_DIR must not be empty"))
	}
	b := c.Media.BaseURL
	if len(b) < 2 || !strings.HasPrefix(b, "/") || strings.HasPrefix(b, "//") || strings.ContainsAny(b, " ?#\\") {
		l.errs = append(l.errs, errors.New("MEDIA_BASE_URL must be a path such as /uploads"))
	} else {
		for _, p := range reservedPrefixes {
			if b == p || strings.HasPrefix(b, p+"/") {
				l.errs = append(l.errs, fmt.Errorf("MEDIA_BASE_URL must not start with %s", p))
				break
			}
		}
	}
}

// loader accumulates parse errors so Load can report them all at once.
type loader struct {
	errs []error
}

func (l *loader) str(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func (l *loader) int(key string, def int) int {
	raw := l.str(key, "")
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("%s: %q is not a valid integer", key, raw))
		return def
	}
	return n
}

func (l *loader) bool(key string, def bool) bool {
	raw := l.str(key, "")
	if raw == "" {
		return def
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("%s: %q is not a valid boolean", key, raw))
		return def
	}
	return b
}

func (l *loader) duration(key string, def time.Duration) time.Duration {
	raw := l.str(key, "")
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("%s: %q is not a valid duration", key, raw))
		return def
	}
	return d
}
