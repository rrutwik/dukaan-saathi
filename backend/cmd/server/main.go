// Command server runs the kirana assistant's API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hackos/internal/api"
	"hackos/internal/command"
	"hackos/internal/config"
	"hackos/internal/intent"
	"hackos/internal/shop"
	"hackos/internal/store"
)

const (
	// readHeaderTimeout guards against slow clients.
	readHeaderTimeout = 5 * time.Second
	// readTimeout covers an uploaded voice clip (step 2).
	readTimeout = 30 * time.Second
	// writeTimeout covers the slowest reply: an LLM call plus margin.
	writeTimeout = 45 * time.Second
	// idleTimeout closes idle keep-alive connections.
	idleTimeout = 2 * time.Minute
	// shutdownTimeout lets in-flight requests finish on stop.
	shutdownTimeout = 10 * time.Second
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	var parser intent.Parser = intent.NoKeyParser{}
	llmReady := cfg.LLM.APIKey != ""
	if llmReady {
		parser = intent.NewChatParser(cfg.LLM.BaseURL, cfg.LLM.APIKey, cfg.LLM.Model, log)
	} else {
		log.Warn("LLM_API_KEY not set; commands will reply \"key not set\"")
	}

	commands := command.New(st, parser, log)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(st, commands, log, llmReady).Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	go shop.Cleanup(ctx, st, log)

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr, "db", cfg.DBPath, "llm_model", cfg.LLM.Model)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
