package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/fitloop/api/internal/convo"
)

const groqURL = "https://api.groq.com/openai/v1/chat/completions"

// Client is the Groq LLM API client.
// The package is kept as "claude" so no other imports need changing.
type Client struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

// NewClient creates a new Groq client.
// model defaults to llama-3.3-70b-versatile if empty.
func NewClient(apiKey, model string) *Client {
	if model == "" {
		model = "llama-3.3-70b-versatile"
	}
	return &Client{
		apiKey:     apiKey,
		model:      model,
		httpClient: &http.Client{},
	}
}

// ReplyRequest encapsulates everything needed to call the LLM.
type ReplyRequest struct {
	SystemPrompt string
	Thread       *convo.Thread
}

// groqMessage is the OpenAI-compatible message format used by Groq.
type groqMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// groqRequest is the full request body for the Groq chat completions API.
type groqRequest struct {
	Model       string        `json:"model"`
	MaxTokens   int           `json:"max_tokens"`
	Messages    []groqMessage `json:"messages"`
}

// groqResponse is the relevant portion of the Groq API response.
type groqResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// groqChatRole maps thread roles to OpenAI/Groq chat roles. "agent" must become "assistant"
// or Groq returns 400 after a human agent reply is stored on the thread.
func groqChatRole(threadRole string) string {
	switch threadRole {
	case "user":
		return "user"
	case "assistant", "agent":
		return "assistant"
	default:
		return "user"
	}
}

// Reply calls Groq and returns the assistant's reply text.
func (c *Client) Reply(ctx context.Context, req ReplyRequest) (string, error) {
	// Build messages array: system prompt first, then thread history.
	msgs := []groqMessage{{Role: "system", Content: req.SystemPrompt}}
	for _, m := range req.Thread.Messages {
		msgs = append(msgs, groqMessage{
			Role:    groqChatRole(m.Role),
			Content: m.Content,
		})
	}

	body := groqRequest{
		Model:     c.model,
		MaxTokens: 512,
		Messages:  msgs,
	}

	b, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("groq: marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, groqURL, bytes.NewBuffer(b))
	if err != nil {
		return "", fmt.Errorf("groq: create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("groq: do request: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	var gr groqResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return "", fmt.Errorf("groq: decode response: %w", err)
	}
	if gr.Error != nil {
		return "", fmt.Errorf("groq: API error %s: %s", gr.Error.Type, gr.Error.Message)
	}
	if len(gr.Choices) == 0 {
		return "", fmt.Errorf("groq: empty response")
	}
	out := strings.TrimSpace(gr.Choices[0].Message.Content)
	if out == "" {
		return "", fmt.Errorf("groq: empty assistant content")
	}
	return out, nil
}
