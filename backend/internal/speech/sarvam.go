package speech

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"hackos/internal/model"
)

const (
	// sarvamSTTModel is Saaras v4, the current speech-to-text model.
	sarvamSTTModel = "saaras:v4"
	// sarvamSTTMode codemix keeps English words (brand names) in Latin
	// letters and Hindi in Devanagari, which suits Hinglish.
	sarvamSTTMode = "codemix"
	// Sarvam's language codes for the two reply languages.
	sarvamLangHindi   = "hi-IN"
	sarvamLangEnglish = "en-IN"
	// sarvamSTTLanguage: shopkeepers speak Hindi, English or a mix.
	sarvamSTTLanguage = sarvamLangHindi
	// maxKeyterms and maxKeytermRunes are Sarvam's limits on hints.
	maxKeyterms     = 50
	maxKeytermRunes = 64

	// sarvamTTSModel is Bulbul v4 Flash. v3 is reported to reach end of
	// life in November 2026, and the API defaults to v3 if model is omitted.
	sarvamTTSModel = "bulbul:v4-flash"
	// One voice persona for both languages, so replies sound the same.
	sarvamSpeakerHindi   = "aparna_hi_customer"
	sarvamSpeakerEnglish = "aparna_en_companion"
	// sarvamPace is Sarvam's advice for conversational replies.
	sarvamPace = 1.0
	// sarvamCodec: MP3 plays in every browser.
	sarvamCodec = "mp3"
	// sarvamHeader carries the key.
	sarvamHeader = "api-subscription-key"
)

// Sarvam calls Sarvam's speech-to-text and text-to-speech REST APIs.
type Sarvam struct {
	baseURL string
	apiKey  string
	client  *http.Client
	log     *slog.Logger
}

// NewSarvam builds a client. An empty key makes every call ErrKeyNotSet.
func NewSarvam(baseURL, apiKey string, log *slog.Logger) *Sarvam {
	return &Sarvam{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		client:  &http.Client{Timeout: requestTimeout},
		log:     log,
	}
}

type sarvamSTTResponse struct {
	RequestID    string `json:"request_id"`
	Transcript   string `json:"transcript"`
	LanguageCode string `json:"language_code"`
}

// Transcribe implements Transcriber.
func (s *Sarvam) Transcribe(ctx context.Context, a Audio, hints []string) (string, error) {
	if s.apiKey == "" {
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
	terms, err := json.Marshal(keyterms(hints))
	if err != nil {
		return "", err
	}
	for k, v := range map[string]string{
		"model": sarvamSTTModel, "mode": sarvamSTTMode, "language_code": sarvamSTTLanguage, "keyterms": string(terms),
	} {
		if err := mw.WriteField(k, v); err != nil {
			return "", err
		}
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	start := time.Now()
	var out sarvamSTTResponse
	if err := s.post(ctx, "/speech-to-text", mw.FormDataContentType(), &body, &out); err != nil {
		return "", err
	}
	s.log.Info("stt", "provider", "sarvam", "request_id", out.RequestID, "lang", out.LanguageCode,
		"bytes", len(a.Data), "elapsed_ms", time.Since(start).Milliseconds())
	text := strings.TrimSpace(out.Transcript)
	if text == "" {
		return "", ErrNothingHeard
	}
	return text, nil
}

// keyterms keeps the hints within Sarvam's limits.
func keyterms(hints []string) []string {
	out := []string{}
	for _, h := range hints {
		if len(out) == maxKeyterms {
			break
		}
		if h = strings.TrimSpace(h); h != "" && len([]rune(h)) <= maxKeytermRunes {
			out = append(out, h)
		}
	}
	return out
}

type sarvamTTSRequest struct {
	Text                string  `json:"text"`
	LanguageCode        string  `json:"language_code"`
	Model               string  `json:"model"`
	Speaker             string  `json:"speaker"`
	Pace                float64 `json:"pace"`
	OutputAudioCodec    string  `json:"output_audio_codec"`
	EnablePreprocessing bool    `json:"enable_preprocessing"` // reads ₹, digits and dates naturally
}

type sarvamTTSResponse struct {
	RequestID string   `json:"request_id"`
	Audios    []string `json:"audios"` // base64
}

// Speak implements Speaker.
func (s *Sarvam) Speak(ctx context.Context, text string, lang model.Lang) (Clip, error) {
	if s.apiKey == "" {
		return Clip{}, ErrKeyNotSet
	}
	req := sarvamTTSRequest{
		Text: text, LanguageCode: sarvamLangHindi, Model: sarvamTTSModel, Speaker: sarvamSpeakerHindi,
		Pace: sarvamPace, OutputAudioCodec: sarvamCodec, EnablePreprocessing: true,
	}
	if lang == model.LangEnglish {
		req.LanguageCode, req.Speaker = sarvamLangEnglish, sarvamSpeakerEnglish
	}
	body, err := json.Marshal(req)
	if err != nil {
		return Clip{}, err
	}
	start := time.Now()
	var out sarvamTTSResponse
	if err := s.post(ctx, "/text-to-speech", "application/json", bytes.NewReader(body), &out); err != nil {
		return Clip{}, err
	}
	if len(out.Audios) == 0 {
		return Clip{}, fmt.Errorf("sarvam tts returned no audio")
	}
	var audio []byte
	for _, a := range out.Audios {
		chunk, err := base64.StdEncoding.DecodeString(a)
		if err != nil {
			return Clip{}, fmt.Errorf("decode sarvam audio: %w", err)
		}
		audio = append(audio, chunk...)
	}
	s.log.Info("tts", "provider", "sarvam", "request_id", out.RequestID, "chars", len([]rune(text)),
		"elapsed_ms", time.Since(start).Milliseconds())
	return Clip{Data: audio, ContentType: "audio/mpeg"}, nil
}

// post sends one request and decodes a JSON reply, mapping provider errors.
func (s *Sarvam) post(ctx context.Context, path, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set(sarvamHeader, s.apiKey)
	resp, err := s.client.Do(req)
	if err != nil {
		return &BusyError{Cause: err.Error()}
	}
	defer resp.Body.Close()
	if err := statusError(resp); err != nil {
		return err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode sarvam response: %w", err)
	}
	return nil
}

// statusError maps a provider's HTTP status to ErrBadKey, *BusyError or a
// plain error with the start of the body.
func statusError(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusOK:
		return nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrBadKey
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError:
		return &BusyError{
			RetryAfter: retryAfter(resp.Header.Get("Retry-After")),
			Cause:      fmt.Sprintf("status %d", resp.StatusCode),
		}
	}
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodyBytes))
	return fmt.Errorf("speech status %d: %s", resp.StatusCode, snippet)
}
