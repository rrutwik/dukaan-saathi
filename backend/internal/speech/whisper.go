package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

// maxPromptRunes keeps Whisper's prompt (product names as hints) short;
// Whisper reads only a couple of hundred tokens of it.
const maxPromptRunes = 400

// Whisper calls an OpenAI-compatible /audio/transcriptions API (Groq by
// default). It is the fallback when Sarvam has no key or is busy.
type Whisper struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
	log     *slog.Logger
}

// NewWhisper builds a client. An empty key makes every call ErrKeyNotSet.
func NewWhisper(baseURL, apiKey, model string, log *slog.Logger) *Whisper {
	return &Whisper{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		client:  &http.Client{Timeout: requestTimeout},
		log:     log,
	}
}

// Transcribe implements Transcriber.
func (w *Whisper) Transcribe(ctx context.Context, a Audio, hints []string) (string, error) {
	if w.apiKey == "" {
		return "", ErrKeyNotSet
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", fileName(a.ContentType))
	if err != nil {
		return "", err
	}
	if _, err := part.Write(a.Data); err != nil {
		return "", err
	}
	fields := map[string]string{"model": w.model, "response_format": "json", "temperature": "0"}
	if p := prompt(hints); p != "" {
		fields["prompt"] = p
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			return "", err
		}
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.baseURL+"/audio/transcriptions", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+w.apiKey)
	start := time.Now()
	resp, err := w.client.Do(req)
	if err != nil {
		return "", &BusyError{Cause: err.Error()}
	}
	defer resp.Body.Close()
	if err := statusError(resp); err != nil {
		return "", err
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode whisper response: %w", err)
	}
	w.log.Info("stt", "provider", "whisper", "bytes", len(a.Data), "elapsed_ms", time.Since(start).Milliseconds())
	text := strings.TrimSpace(out.Text)
	if text == "" {
		return "", ErrNothingHeard
	}
	return text, nil
}

// prompt lists product names so Whisper spells them as the shop does.
func prompt(hints []string) string {
	var b strings.Builder
	for _, h := range hints {
		if b.Len() > 0 {
			h = ", " + h
		}
		if len([]rune(b.String()))+len([]rune(h)) > maxPromptRunes {
			break
		}
		b.WriteString(h)
	}
	return b.String()
}
