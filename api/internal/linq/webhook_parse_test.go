package linq

import "testing"

func TestParseInboundMessage_2026(t *testing.T) {
	body := []byte(`{"direction":"inbound","sender_handle":"+15551234567","parts":[{"type":"text","value":"hello"}]}`)
	phone, text, ok := ParseInboundMessage(body, "message.received", "")
	if !ok || phone != "+15551234567" || text != "hello" {
		t.Fatalf("got ok=%v phone=%q text=%q", ok, phone, text)
	}
}

func TestParseInboundMessage_V3DataEnvelope(t *testing.T) {
	body := []byte(`{
  "api_version": "v3",
  "webhook_version": "2026-02-03",
  "event_type": "message.received",
  "data": {
    "direction": "inbound",
    "parts": [{"type": "text", "value": "Reply"}],
    "sender_handle": {"handle": "+15551234567", "is_me": false}
  }
}`)
	phone, text, ok := ParseInboundMessage(body, "message.received", "")
	if !ok || phone != "+15551234567" || text != "Reply" {
		t.Fatalf("got ok=%v phone=%q text=%q", ok, phone, text)
	}
}

func TestParseInboundMessage_2026_senderObject(t *testing.T) {
	body := []byte(`{"direction":"inbound","sender_handle":{"handle":"+12025551234"},"parts":[{"type":"text","value":"x"}]}`)
	phone, text, ok := ParseInboundMessage(body, "message.received", "")
	if !ok || phone != "+12025551234" || text != "x" {
		t.Fatalf("got ok=%v phone=%q text=%q", ok, phone, text)
	}
}

func TestParseInboundMessage_2025(t *testing.T) {
	body := []byte(`{"is_from_me":false,"from_handle":{"handle":"+15559876543"},"message":{"parts":[{"type":"text","value":"yo"}]}}`)
	phone, text, ok := ParseInboundMessage(body, "message.received", "")
	if !ok || phone != "+15559876543" || text != "yo" {
		t.Fatalf("got ok=%v phone=%q text=%q", ok, phone, text)
	}
}

func TestParseInboundMessage_skipsOutbound(t *testing.T) {
	body := []byte(`{"direction":"outbound","parts":[{"type":"text","value":"nope"}]}`)
	_, _, ok := ParseInboundMessage(body, "message.received", "")
	if ok {
		t.Fatal("expected not ok for outbound")
	}
}

func TestParseInboundMessage_skipsFromMe(t *testing.T) {
	body := []byte(`{"sender_handle":{"handle":"+12054909704","is_me":true},"parts":[{"type":"text","value":"our outbound echo"}]}`)
	_, _, ok := ParseInboundMessage(body, "message.received", "")
	if ok {
		t.Fatal("expected not ok when is_me is true")
	}
}

func TestParseInboundMessage_skipsOurLineNumber(t *testing.T) {
	body := []byte(`{"direction":"inbound","from":"+12054909704","parts":[{"type":"text","value":"x"}]}`)
	_, _, ok := ParseInboundMessage(body, "message.received", "+12054909704")
	if ok {
		t.Fatal("expected not ok when from matches our line")
	}
}

func TestParseInboundMessage_eventTypeCaseInsensitive(t *testing.T) {
	body := []byte(`{"direction":"inbound","from":"+15550001112","parts":[{"type":"text","value":"Cool"}]}`)
	phone, text, ok := ParseInboundMessage(body, "Message.Received", "")
	if !ok || phone != "+15550001112" || text != "Cool" {
		t.Fatalf("got ok=%v phone=%q text=%q", ok, phone, text)
	}
}

func TestParseInboundMessage_skipsOtherEvents(t *testing.T) {
	body := []byte(`{}`)
	_, _, ok := ParseInboundMessage(body, "message.delivered", "")
	if ok {
		t.Fatal("expected not ok")
	}
}
