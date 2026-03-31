package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// SentimentResult is produced by Groq for escalation decisions.
// Negativity is 0.0 (warm/positive) → 1.0 (angry, upset, strongly negative).
type SentimentResult struct {
	Negativity float64 `json:"negativity"`
	Label      string  `json:"label"` // positive | neutral | negative
}

type groqSentimentRequest struct {
	Model          string         `json:"model"`
	MaxTokens      int            `json:"max_tokens"`
	Temperature    float64        `json:"temperature"`
	Messages       []groqMessage  `json:"messages"`
	ResponseFormat map[string]any `json:"response_format,omitempty"`
}

// AnalyzeSentiment scores a single user message for negativity (Groq JSON mode).
func (c *Client) AnalyzeSentiment(ctx context.Context, text string) (SentimentResult, error) {
	prompt := `You are a sentiment analyst for customer support. Read the user's message and respond with ONLY a JSON object (no markdown) in this exact shape:
{"negativity": <number from 0.0 to 1.0>, "label": "<positive|neutral|negative>"}
Rules:
- "negativity" 0.0 = clearly positive/warm; 0.3–0.5 = mild frustration or mixed; 0.6–0.8 = clearly upset or complaining; 0.85–1.0 = very negative, hostile, or demanding a human.
- "label" must be one word: positive, neutral, or negative, consistent with negativity.
User message:`

	body := groqSentimentRequest{
		Model:       c.model,
		MaxTokens:   200,
		Temperature: 0.1,
		Messages: []groqMessage{
			{Role: "user", Content: prompt + "\n\n" + text},
		},
		ResponseFormat: map[string]any{"type": "json_object"},
	}

	b, err := json.Marshal(body)
	if err != nil {
		return SentimentResult{}, fmt.Errorf("groq sentiment: marshal: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", groqURL, bytes.NewReader(b))
	if err != nil {
		return SentimentResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return SentimentResult{}, fmt.Errorf("groq sentiment: request: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	var gr groqResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return SentimentResult{}, fmt.Errorf("groq sentiment: decode: %w", err)
	}
	if gr.Error != nil {
		return SentimentResult{}, fmt.Errorf("groq sentiment: %s", gr.Error.Message)
	}
	if len(gr.Choices) == 0 {
		return SentimentResult{}, fmt.Errorf("groq sentiment: empty choices")
	}
	content := strings.TrimSpace(gr.Choices[0].Message.Content)
	var out SentimentResult
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return SentimentResult{}, fmt.Errorf("groq sentiment: parse json %q: %w", content, err)
	}
	if out.Negativity < 0 {
		out.Negativity = 0
	}
	if out.Negativity > 1 {
		out.Negativity = 1
	}
	l := strings.ToLower(strings.TrimSpace(out.Label))
	switch l {
	case "positive", "neutral", "negative":
		out.Label = l
	default:
		if out.Negativity >= 0.65 {
			out.Label = "negative"
		} else if out.Negativity >= 0.35 {
			out.Label = "neutral"
		} else {
			out.Label = "positive"
		}
	}
	return out, nil
}
