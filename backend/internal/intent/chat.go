package intent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hackos/internal/model"
)

const (
	// requestTimeout bounds one LLM call; the reply must come in seconds.
	requestTimeout = 15 * time.Second
	// maxCompletionTokens covers the JSON plus gpt-oss's short reasoning.
	maxCompletionTokens = 1536
	// maxSteps caps steps per command; more is almost surely a misparse.
	maxSteps = 10
	// maxPastDays: a step dated further back than this is logged as today.
	maxPastDays = 30
	// errorBodyBytes is how much of a provider error body is logged.
	errorBodyBytes = 512
	// unitNone is the schema's value for "no unit said".
	unitNone = "none"
	// reasoningEffort keeps gpt-oss fast; the task is simple extraction.
	reasoningEffort = "low"
	// maxRetryAfter caps the wait shown to the user from a Retry-After header.
	maxRetryAfter = time.Minute
	// maxEarlierRunes caps each side of the previous exchange sent as
	// context; Groq's free tier counts every token.
	maxEarlierRunes = 240
)

// userMessage is the date, the previous exchange when there is one, and the command.
func userMessage(text string, c Context) string {
	s := fmt.Sprintf("Today is %s (%s).\n", c.Today, c.Today.Time().Weekday())
	if e := c.Earlier; e != nil {
		s += fmt.Sprintf("Earlier: %s\nAssistant: %s\n", clip(e.Said, maxEarlierRunes), clip(e.Reply, maxEarlierRunes))
	}
	return s + "Command: " + text
}

// clip shortens s to at most n runes.
func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// ChatParser calls any OpenAI-compatible chat completions API (Groq by
// default) with a strict JSON schema.
type ChatParser struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
	log     *slog.Logger
}

// NewChatParser builds a parser. apiKey must not be empty.
func NewChatParser(baseURL, apiKey, model string, log *slog.Logger) *ChatParser {
	return &ChatParser{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		client:  &http.Client{Timeout: requestTimeout},
		log:     log,
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model               string         `json:"model"`
	Messages            []chatMessage  `json:"messages"`
	ResponseFormat      responseFormat `json:"response_format"`
	Temperature         float64        `json:"temperature"`
	MaxCompletionTokens int            `json:"max_completion_tokens"`
	ReasoningEffort     string         `json:"reasoning_effort,omitempty"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type jsonSchema struct {
	Name   string         `json:"name"`
	Strict bool           `json:"strict"`
	Schema map[string]any `json:"schema"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	// Usage is logged per command: Groq's free tier limits tokens per minute.
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// rawStep and rawIntent are the JSON the model returns, before validation.
type rawStep struct {
	Action      string  `json:"action"`
	ProductText string  `json:"product_text"`
	Quantity    float64 `json:"quantity"`
	All         bool    `json:"all"`
	Unit        string  `json:"unit"`
	NumberWords string  `json:"number_words"`
	CostRupees  float64 `json:"cost_rupees"`
	MRPRupees   float64 `json:"mrp_rupees"`
	SaleRupees  float64 `json:"sale_rupees"`
	Expiry      string  `json:"expiry"`
	Date        string  `json:"date"`
}

type rawIntent struct {
	Steps      []rawStep `json:"steps"`
	Language   string    `json:"language"`
	HeardRoman string    `json:"heard_roman"`
	Confidence float64   `json:"confidence"`
}

// Parse sends text to the model and validates the result.
func (p *ChatParser) Parse(ctx context.Context, text string, c Context) (Intent, error) {
	today := c.Today
	user := userMessage(text, c)
	body, err := json.Marshal(chatRequest{
		Model: p.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: user},
		},
		ResponseFormat: responseFormat{
			Type:       "json_schema",
			JSONSchema: jsonSchema{Name: "intent", Strict: true, Schema: intentSchema()},
		},
		Temperature:         0,
		MaxCompletionTokens: maxCompletionTokens,
		ReasoningEffort:     reasoningEffort,
	})
	if err != nil {
		return Intent{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Intent{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	start := time.Now()
	resp, err := p.client.Do(req)
	if err != nil {
		return Intent{}, &BusyError{Cause: err.Error()}
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return Intent{}, ErrBadKey
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError:
		return Intent{}, &BusyError{
			RetryAfter: retryAfter(resp.Header.Get("Retry-After")),
			Cause:      fmt.Sprintf("status %d", resp.StatusCode),
		}
	case resp.StatusCode != http.StatusOK:
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodyBytes))
		return Intent{}, fmt.Errorf("llm status %d: %s", resp.StatusCode, snippet)
	}

	var cr chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		return Intent{}, fmt.Errorf("decode llm response: %w", err)
	}
	p.log.Info("llm usage",
		"prompt_tokens", cr.Usage.PromptTokens,
		"completion_tokens", cr.Usage.CompletionTokens,
		"total_tokens", cr.Usage.TotalTokens,
		"elapsed_ms", time.Since(start).Milliseconds())
	if len(cr.Choices) == 0 {
		return Intent{}, fmt.Errorf("llm returned no choices")
	}
	var raw rawIntent
	if err := json.Unmarshal([]byte(cr.Choices[0].Message.Content), &raw); err != nil {
		return Intent{}, fmt.Errorf("decode intent json: %w", err)
	}
	return validate(raw, today), nil
}

// retryAfter reads a Retry-After header given in seconds, capped at maxRetryAfter.
func retryAfter(header string) time.Duration {
	secs, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || secs <= 0 {
		return 0
	}
	return min(time.Duration(secs)*time.Second, maxRetryAfter)
}

// datePrefix is the "Today is 2026-11-29 (Sunday)." line and "Command:"
// label Parse adds. The model sometimes copies them into heard_roman; they
// aren't what was said.
var datePrefix = regexp.MustCompile(`(?i)^\s*(today is \d{4}-\d{2}-\d{2}( \(\w+\))?\.?\s*)?(command:\s*)?`)

// validate converts the model's strings into typed values once, here.
// Anything unexpected lowers to unknown or zero, and dates that can't be
// used are flagged so the reply can say so.
func validate(raw rawIntent, today model.Date) Intent {
	in := Intent{
		Spoken:     SpokenHinglish,
		HeardRoman: strings.TrimSpace(datePrefix.ReplaceAllString(raw.HeardRoman, "")),
		Confidence: min(max(raw.Confidence, 0), 1),
	}
	for _, s := range Spokens {
		if string(s) == raw.Language {
			in.Spoken = s
		}
	}
	for _, rs := range raw.Steps {
		if len(in.Steps) == maxSteps {
			break
		}
		st := Step{
			Action:      ActionUnknown,
			ProductText: strings.TrimSpace(rs.ProductText),
			Quantity:    max(rs.Quantity, 0),
			All:         rs.All,
			NumberWords: strings.TrimSpace(rs.NumberWords),
			CostRupees:  max(rs.CostRupees, 0),
			MRPRupees:   max(rs.MRPRupees, 0),
			SaleRupees:  max(rs.SaleRupees, 0),
		}
		for _, a := range Actions {
			if string(a) == rs.Action {
				st.Action = a
			}
		}
		if rs.Unit != unitNone {
			if u, err := model.ParseUnit(rs.Unit); err == nil {
				st.Unit = u
			}
		}
		if e := strings.TrimSpace(rs.Expiry); e != "" {
			if d, err := model.ParseDate(e); err == nil {
				st.Expiry = d
			} else {
				st.BadExpiry = true
			}
		}
		if ds := strings.TrimSpace(rs.Date); ds != "" {
			d, err := model.ParseDate(ds)
			switch {
			case err != nil || d > today || today.DaysUntil(d) < -maxPastDays:
				st.BadDate = true
			case d < today:
				st.On = d
			}
		}
		in.Steps = append(in.Steps, st)
	}
	return in
}

func intentSchema() map[string]any {
	actions := make([]string, len(Actions))
	for i, a := range Actions {
		actions[i] = string(a)
	}
	units := []string{unitNone}
	for _, u := range model.Units {
		units = append(units, string(u))
	}
	spokens := make([]string, len(Spokens))
	for i, s := range Spokens {
		spokens[i] = string(s)
	}
	str := map[string]any{"type": "string"}
	num := map[string]any{"type": "number"}
	stepFields := []string{
		"action", "product_text", "quantity", "all", "unit", "number_words",
		"cost_rupees", "mrp_rupees", "sale_rupees", "expiry", "date",
	}
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"steps", "language", "heard_roman", "confidence"},
		"properties": map[string]any{
			"steps": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             stepFields,
					"properties": map[string]any{
						"action":       map[string]any{"type": "string", "enum": actions},
						"product_text": str,
						"quantity":     num,
						"all":          map[string]any{"type": "boolean"},
						"unit":         map[string]any{"type": "string", "enum": units},
						"number_words": str,
						"cost_rupees":  num,
						"mrp_rupees":   num,
						"sale_rupees":  num,
						"expiry":       str,
						"date":         str,
					},
				},
			},
			"language":    map[string]any{"type": "string", "enum": spokens},
			"heard_roman": str,
			"confidence":  num,
		},
	}
}
