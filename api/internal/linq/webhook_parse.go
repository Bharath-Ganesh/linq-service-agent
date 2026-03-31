package linq

import (
	"encoding/json"
	"strings"
)

// ParseInboundMessage extracts the customer phone (E.164) and text for a message.received
// webhook. Supports Linq webhook_version 2025-01-01 and 2026-02-03, including the
// V3 envelope where fields live under "data".
// ourNumber is your Linq line (LINQ_FROM_NUMBER); if non-empty, messages from that
// handle are ignored so outbound/echo events never loop the bot.
func ParseInboundMessage(body []byte, eventType, ourNumber string) (phone, text string, ok bool) {
	if !strings.EqualFold(strings.TrimSpace(eventType), "message.received") {
		return "", "", false
	}

	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return "", "", false
	}

	root := messagePayload(v)
	if !isInboundUserMessage(root) {
		return "", "", false
	}

	phone = phoneFromPayload(root)
	text = textFromPayload(root)
	if phone == "" || text == "" {
		return "", "", false
	}
	if ourNumber != "" && strings.TrimSpace(phone) == strings.TrimSpace(ourNumber) {
		return "", "", false
	}
	return phone, text, true
}

// messagePayload returns the inner object Linq uses for message fields (V3 wraps in "data").
func messagePayload(v map[string]any) map[string]any {
	if d, ok := v["data"].(map[string]any); ok {
		return d
	}
	return v
}

func isInboundUserMessage(v map[string]any) bool {
	// Prefer sender_handle.is_me when present (Linq V3); it disambiguates edge cases.
	if sh, ok := v["sender_handle"].(map[string]any); ok {
		if me, ok := sh["is_me"].(bool); ok {
			return !me
		}
	}
	if d, ok := v["direction"].(string); ok {
		return d == "inbound"
	}
	if me, ok := v["is_from_me"].(bool); ok {
		return !me
	}
	if f, ok := v["from"].(string); ok && f != "" {
		return true
	}
	return false
}

func phoneFromPayload(v map[string]any) string {
	if s, ok := v["from"].(string); ok && s != "" {
		return s
	}
	if m, ok := v["from_handle"].(map[string]any); ok {
		if h, ok := m["handle"].(string); ok {
			return h
		}
	}
	switch sh := v["sender_handle"].(type) {
	case string:
		return sh
	case map[string]any:
		if h, ok := sh["handle"].(string); ok {
			return h
		}
	}
	return ""
}

func textFromPayload(v map[string]any) string {
	if t, ok := v["text"].(string); ok && t != "" {
		return t
	}
	if parts, ok := v["parts"].([]any); ok {
		if s := joinTextParts(parts); s != "" {
			return s
		}
	}
	if msg, ok := v["message"].(map[string]any); ok {
		if parts, ok := msg["parts"].([]any); ok {
			return joinTextParts(parts)
		}
	}
	return ""
}

func joinTextParts(parts []any) string {
	var b strings.Builder
	for _, p := range parts {
		pm, ok := p.(map[string]any)
		if !ok {
			continue
		}
		if typ, _ := pm["type"].(string); typ != "text" {
			continue
		}
		if val, ok := pm["value"].(string); ok {
			b.WriteString(val)
		}
	}
	return b.String()
}
