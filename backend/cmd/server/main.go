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
	"hackos/internal/geo"
	"hackos/internal/intent"
	"hackos/internal/quota"
	"hackos/internal/shop"
	"hackos/internal/speech"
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
	cfg := config.Load()
	out, closeLog, logErr := logWriter(cfg.LogFile)
	if logErr != nil {
		// A missing log file is no reason to stay down: stdout still works.
		out, closeLog = os.Stdout, func() {}
	}
	log := slog.New(slog.NewJSONHandler(out, nil))
	if logErr != nil {
		log.Warn("log file unavailable; logging to stdout only", "path", cfg.LogFile, "err", logErr)
	}
	err := run(cfg, log)
	if err != nil {
		log.Error("server stopped", "err", err)
	}
	closeLog()
	if err != nil {
		os.Exit(1)
	}
}

func run(cfg config.Config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	var parser intent.Parser = intent.NoKeyParser{}
	llmReady := cfg.LLM.APIKey != ""
	if llmReady {
		parser = intent.NewCachedParser(intent.NewChatParser(cfg.LLM.BaseURL, cfg.LLM.APIKey, cfg.LLM.Model, log))
	} else {
		log.Warn("LLM_API_KEY not set; commands will reply \"key not set\"")
	}

	// Speech-to-text: Sarvam first, Groq Whisper as the fallback.
	sarvam := speech.NewSarvam(cfg.Sarvam.BaseURL, cfg.Sarvam.APIKey, log)
	stt := speech.Chain{sarvam, speech.NewWhisper(cfg.Whisper.BaseURL, cfg.Whisper.APIKey, cfg.Whisper.Model, log)}
	voiceReady := cfg.Sarvam.APIKey != "" || cfg.Whisper.APIKey != ""
	ttsReady := cfg.Sarvam.APIKey != ""
	var speaker speech.Speaker = speech.NoSpeaker{}
	if ttsReady {
		speaker = sarvam
	} else {
		log.Warn("SARVAM_API_KEY not set; replies use the browser's voice")
	}
	if !voiceReady {
		log.Warn("no speech-to-text key; the mic replies \"voice key not set\"")
	}

	guard := quota.New(st, quota.Daily{LLM: cfg.Daily.LLM, STT: cfg.Daily.STT, TTS: cfg.Daily.TTS})
	commands := command.New(command.Deps{
		Store:      st,
		Parser:     parser,
		Voice:      intent.Pipeline{STT: stt, Text: parser},
		Speaker:    speaker,
		Quota:      guard,
		LLMReady:   llmReady,
		VoiceReady: voiceReady,
		TTSReady:   ttsReady,
		Log:        log,
	})
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(st, commands, log, geo.New(cfg.GeoIP.URL, cfg.GeoIP.Token, log)).Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	go shop.Cleanup(ctx, st, log, guard.Cleanup)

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
