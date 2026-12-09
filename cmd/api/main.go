package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	orders "entradasya.local/orders"
)

func main() {
	if hasHealthcheckFlag(os.Args[1:]) {
		os.Exit(runHealthcheck(4003))
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	config, err := orders.ConfigFromEnv()
	if err != nil {
		logger.Error("invalid_configuration")
		os.Exit(1)
	}
	service, err := orders.New(config, orders.NewHTTPBackend(config), nil)
	if err != nil {
		logger.Error("initialization_failed")
		os.Exit(1)
	}
	server := &http.Server{Addr: net.JoinHostPort("0.0.0.0", strconv.Itoa(config.Port)), Handler: service.Handler(logger), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 * 1024}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
		}
	}()
	logger.Info("orders_starting", "port", config.Port)
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		<-shutdownDone
	}
	service.Close()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server_failed")
		os.Exit(1)
	}
}

func hasHealthcheckFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--healthcheck" {
			return true
		}
	}
	return false
}

func runHealthcheck(defaultPort int) int {
	port := defaultPort
	if raw := os.Getenv("PORT"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 65535 {
			return 1
		}
		port = parsed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	targetURL := fmt.Sprintf("http://127.0.0.1:%d/health", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 1
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return 0
	}
	return 1
}
