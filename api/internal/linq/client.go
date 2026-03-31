package linq

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const baseURL = "https://api.linqapp.com/api/partner"

// Client is the Linq Partner API v3 client.
type Client struct {
	token      string
	fromNumber string
	httpClient *http.Client
}

// NewClient creates a new Linq client.
func NewClient(token, fromNumber string) *Client {
	return &Client{
		token:      token,
		fromNumber: fromNumber,
		httpClient: &http.Client{},
	}
}

// SendMessage sends a text message via Linq.
// If LINQ_PREFERRED_SERVICE is unset, Linq uses its default chain (iMessage → RCS → SMS),
// which is required for delivery to non-Apple phones. Set to "iMessage" only when you must
// force Blue Bubble and accept that non‑iMessage recipients may not receive the message.
func (c *Client) SendMessage(ctx context.Context, to, text string) error {
	if strings.TrimSpace(c.token) == "" || strings.TrimSpace(c.fromNumber) == "" {
		return fmt.Errorf("linq: LINQ_API_TOKEN and LINQ_FROM_NUMBER must be set")
	}
	msg := map[string]any{
		"parts": []any{
			map[string]any{"type": "text", "value": text},
		},
	}
	if ps := strings.TrimSpace(os.Getenv("LINQ_PREFERRED_SERVICE")); ps != "" {
		msg["preferred_service"] = ps
	}
	if chatID, _ := c.findChatID(ctx, to); chatID != "" {
		return c.postAndLog(ctx, "/v3/chats/"+url.PathEscape(chatID)+"/messages", map[string]any{"message": msg})
	}
	payload := map[string]any{
		"from":    c.fromNumber,
		"to":      []string{to},
		"message": msg,
	}
	return c.postAndLog(ctx, "/v3/chats", payload)
}

// SendTypingIndicator fires a typing indicator in the 1:1 chat for this handle (requires an existing chat).
func (c *Client) SendTypingIndicator(ctx context.Context, to string) error {
	chatID, err := c.findChatID(ctx, to)
	if err != nil || chatID == "" {
		return err
	}
	return c.postNoBody(ctx, "/v3/chats/"+url.PathEscape(chatID)+"/typing")
}

// RegisterWebhook registers a webhook subscription with Linq.
func (c *Client) RegisterWebhook(ctx context.Context, targetURL string) error {
	payload := map[string]any{
		"target_url": targetURL,
		"subscribed_events": []string{
			"message.received",
			"message.delivered",
			"message.read",
			"message.failed",
			"reaction.added",
			"chat.typing_indicator.started",
		},
	}
	return c.postAndLog(ctx, "/v3/webhook-subscriptions", payload)
}

// maxWebhookSkew limits how old or far in the future X-Webhook-Timestamp may be (V3 only).
const maxWebhookSkew = 10 * time.Minute

// ValidateSignature verifies an inbound Linq webhook. V3 uses X-Webhook-Signature and
// X-Webhook-Timestamp over "{timestamp}.{rawBody}". Legacy integrations may send
// X-Linq-Signature over the raw body only.
// It reads the body and refills r.Body so downstream handlers can still read it.
func (c *Client) ValidateSignature(r *http.Request) bool {
	secret := os.Getenv("LINQ_WEBHOOK_SECRET")
	if secret == "" {
		return false
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return false
	}
	r.Body = io.NopCloser(bytes.NewBuffer(body))

	sigV3 := strings.TrimSpace(r.Header.Get("X-Webhook-Signature"))
	ts := strings.TrimSpace(r.Header.Get("X-Webhook-Timestamp"))
	if sigV3 != "" && ts != "" {
		sec, err := strconv.ParseInt(ts, 10, 64)
		if err != nil {
			return false
		}
		if delta := time.Now().Unix() - sec; delta > int64(maxWebhookSkew.Seconds()) || delta < -int64(maxWebhookSkew.Seconds()) {
			return false
		}
		var signed bytes.Buffer
		signed.WriteString(ts)
		signed.WriteByte('.')
		signed.Write(body)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(signed.Bytes())
		expected := mac.Sum(nil)
		got, err := hex.DecodeString(sigV3)
		if err != nil || !hmac.Equal(expected, got) {
			return false
		}
		return true
	}

	sigLegacy := strings.TrimSpace(r.Header.Get("X-Linq-Signature"))
	if sigLegacy != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		return hmac.Equal([]byte(sigLegacy), []byte(expected))
	}

	return false
}

type listChatsResponse struct {
	Chats []struct {
		ID string `json:"id"`
	} `json:"chats"`
}

func (c *Client) findChatID(ctx context.Context, to string) (string, error) {
	q := url.Values{}
	q.Set("from", c.fromNumber)
	q.Set("to", to)
	q.Set("limit", "1")
	reqURL := baseURL + "/v3/chats?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", fmt.Errorf("linq: create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("linq: do request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("linq: GET /v3/chats returned %d: %s", resp.StatusCode, string(body))
	}
	var out listChatsResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("linq: decode chats: %w", err)
	}
	if len(out.Chats) == 0 {
		return "", nil
	}
	return out.Chats[0].ID, nil
}

func (c *Client) postAndLog(ctx context.Context, path string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("linq: marshal payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, bytes.NewBuffer(b))
	if err != nil {
		return fmt.Errorf("linq: create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("linq: do request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return fmt.Errorf("linq: %s %s returned %d: %s", http.MethodPost, path, resp.StatusCode, string(body))
	}
	logLinqSuccess(path, body)
	return nil
}

func logLinqSuccess(path string, body []byte) {
	tid := extractTraceID(body)
	if tid != "" {
		log.Printf("[linq] %s accepted trace_id=%s", path, tid)
	} else {
		log.Printf("[linq] %s accepted (http 2xx)", path)
	}
}

func extractTraceID(body []byte) string {
	var top struct {
		TraceID string `json:"trace_id"`
	}
	if json.Unmarshal(body, &top) == nil && top.TraceID != "" {
		return top.TraceID
	}
	var wrap struct {
		Chat struct {
			Message struct {
				ID string `json:"id"`
			} `json:"message"`
		} `json:"chat"`
		TraceID string `json:"trace_id"`
	}
	if json.Unmarshal(body, &wrap) == nil {
		if wrap.TraceID != "" {
			return wrap.TraceID
		}
	}
	return ""
}

func (c *Client) postNoBody(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("linq: create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("linq: do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("linq: %s %s returned %d: %s", http.MethodPost, path, resp.StatusCode, string(body))
	}
	return nil
}
