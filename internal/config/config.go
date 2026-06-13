package config

import (
	"log/slog"
	"os"
	"time"
)

type appConfig struct {
	server serverConfig
	log    logConfig
}

func (c *appConfig) Server() ServerConfig { return &c.server }
func (c *appConfig) Log() LogConfig       { return &c.log }

type serverConfig struct {
	address         string
	readTimeout     time.Duration
	writeTimeout    time.Duration
	shutdownTimeout time.Duration
}

func (s *serverConfig) Address() string              { return s.address }
func (s *serverConfig) ReadTimeout() time.Duration   { return s.readTimeout }
func (s *serverConfig) WriteTimeout() time.Duration  { return s.writeTimeout }
func (s *serverConfig) ShutdownTimeout() time.Duration { return s.shutdownTimeout }

type logConfig struct {
	level string
	json  bool
}

func (l *logConfig) Level() string { return l.level }
func (l *logConfig) JSON() bool    { return l.json }

func Load() Config {
	return &appConfig{
		server: serverConfig{
			address:         ":" + getEnv("PORT", "8080"),
			readTimeout:     parseDuration("SERVER_READ_TIMEOUT", 5*time.Second),
			writeTimeout:    parseDuration("SERVER_WRITE_TIMEOUT", 10*time.Second),
			shutdownTimeout: parseDuration("SERVER_SHUTDOWN_TIMEOUT", 5*time.Second),
		},
		log: logConfig{
			level: getEnv("LOG_LEVEL", "info"),
			json:  getEnv("LOG_FORMAT", "text") == "json",
		},
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		slog.Warn("invalid duration in env, using default", "key", key, "value", v, "default", fallback)
		return fallback
	}
	return d
}
