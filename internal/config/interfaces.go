package config

import "time"

type Config interface {
	Server() ServerConfig
	Log() LogConfig
}

type ServerConfig interface {
	Address() string
	ReadTimeout() time.Duration
	WriteTimeout() time.Duration
	ShutdownTimeout() time.Duration
}

type LogConfig interface {
	Level() string
	JSON() bool
}
