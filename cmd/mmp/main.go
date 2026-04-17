// Package main 是 MMP 移动归因服务的主程序入口。
// 处理链路：Click/Impression 追踪 → Install 接收 → 归因决策 → Postback 回调
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/adortb/adortb-mmp/internal/api"
	"github.com/adortb/adortb-mmp/internal/attribution"
	"github.com/adortb/adortb-mmp/internal/click"
	"github.com/adortb/adortb-mmp/internal/config"
	"github.com/adortb/adortb-mmp/internal/impression"
	"github.com/adortb/adortb-mmp/internal/install"
	"github.com/adortb/adortb-mmp/internal/metrics"
	"github.com/adortb/adortb-mmp/internal/postback"
	"github.com/adortb/adortb-mmp/internal/skadnetwork"
	"github.com/adortb/adortb-mmp/internal/store"
)

func main() {
	log := newLogger()

	cfg, err := config.Load()
	if err != nil {
		log.Error("config load failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	db, err := store.Open(cfg.DatabaseDSN)
	if err != nil {
		log.Warn("postgres unavailable, continuing without DB", slog.String("error", err.Error()))
		// 非致命：服务可启动，部分功能降级
	}
	if db != nil {
		defer db.Close()
	}

	rdb, err := store.NewRedis(cfg.RedisAddr, cfg.RedisDB)
	if err != nil {
		log.Warn("redis unavailable, continuing without cache", slog.String("error", err.Error()))
	}
	if rdb != nil {
		defer rdb.Close()
	}

	m := metrics.New()

	// 初始化各层组件（db/rdb 可能为 nil，各 package 内部做 nil 防护）
	clickStore := click.NewStore(db, rdb)
	clickTracker := click.NewTracker(clickStore)
	impTracker := impression.NewTracker(db)
	instReceiver := install.NewReceiver(db)
	attrEngine := attribution.NewEngine(db, clickStore, impTracker, log)
	pbSender := postback.NewSender(db, log)
	skanSigner := skadnetwork.NewSigner(loadSKANPublicKey())
	skanParser := skadnetwork.NewParser(db, skanSigner)

	h := api.New(log, m, clickTracker, impTracker, instReceiver, attrEngine, pbSender, skanParser)

	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	mux.Handle("/metrics", m.Handler())

	addr := listenAddr(cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("MMP server listening", slog.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		log.Error("server error", slog.String("error", err.Error()))
		os.Exit(1)
	case sig := <-quit:
		log.Info("shutting down", slog.String("signal", sig.String()))
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Error("graceful shutdown failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("MMP server stopped")
}

func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "debug" {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}

func listenAddr(port int) string {
	if p := os.Getenv("PORT"); p != "" {
		return ":" + p
	}
	if port > 0 {
		return ":" + strconv.Itoa(port)
	}
	return ":8094"
}


// loadSKANPublicKey 从文件加载 Apple SKAN 公钥（PEM 格式）。
func loadSKANPublicKey() []byte {
	if path := os.Getenv("SKAN_PUBLIC_KEY_PATH"); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			return data
		}
	}
	return nil
}
