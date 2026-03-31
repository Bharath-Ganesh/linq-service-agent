package rag

import (
	"strings"
	"testing"
)

func TestRetrieveProductSnippets_LatestLifestyle(t *testing.T) {
	snips := RetrieveProductSnippets("Show me latest lifestyle products", 4)
	if len(snips) == 0 {
		t.Fatalf("expected snippets, got none")
	}
	joined := strings.Join(snips, "\n")
	if !strings.Contains(joined, "Prada Downtown") {
		t.Fatalf("expected Prada Downtown snippet, got: %s", joined)
	}
}

func TestRetrieveProductSnippets_Footwear(t *testing.T) {
	snips := RetrieveProductSnippets("Footwear", 3)
	if len(snips) == 0 {
		t.Fatalf("expected snippets, got none")
	}
	joined := strings.Join(snips, "\n")
	if !(strings.Contains(joined, "ASICS GT-4000") || strings.Contains(joined, "Primus Sport IV")) {
		t.Fatalf("expected a footwear snippet, got: %s", joined)
	}
}

