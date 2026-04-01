package llm

import "testing"

func TestGroqChatRole(t *testing.T) {
	if groqChatRole("user") != "user" {
		t.Fatal()
	}
	if groqChatRole("assistant") != "assistant" {
		t.Fatal()
	}
	if groqChatRole("agent") != "assistant" {
		t.Fatal("agent must map to assistant for OpenAI-compatible chat API")
	}
	if groqChatRole("other") != "user" {
		t.Fatal()
	}
}
