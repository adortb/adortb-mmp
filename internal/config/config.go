// Package config 提供 MMP 服务配置加载。
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config 服务运行时配置。
type Config struct {
	Port         int
	DatabaseDSN  string
	RedisAddr    string
	RedisDB      int
	PostbackTimeout time.Duration
	PostbackRetry   int
	SKANNetworkID   string
}

// Load 从环境变量加载配置，缺失必填项返回错误。
func Load() (*Config, error) {
	port, err := envInt("MMP_PORT", 8094)
	if err != nil {
		return nil, err
	}

	dsn := os.Getenv("MMP_DATABASE_DSN")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/adortb?sslmode=disable"
	}

	redisAddr := os.Getenv("MMP_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	redisDB, _ := strconv.Atoi(os.Getenv("MMP_REDIS_DB"))

	postbackTimeout, err := envDuration("MMP_POSTBACK_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}

	postbackRetry, err := envInt("MMP_POSTBACK_RETRY", 3)
	if err != nil {
		return nil, err
	}

	return &Config{
		Port:            port,
		DatabaseDSN:     dsn,
		RedisAddr:       redisAddr,
		RedisDB:         redisDB,
		PostbackTimeout: postbackTimeout,
		PostbackRetry:   postbackRetry,
		SKANNetworkID:   os.Getenv("MMP_SKAN_NETWORK_ID"),
	}, nil
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("env %s: %w", key, err)
	}
	return n, nil
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("env %s: %w", key, err)
	}
	return d, nil
}
