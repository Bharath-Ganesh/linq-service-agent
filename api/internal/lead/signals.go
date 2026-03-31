package lead

import "strings"

// Customer is a FitLoop customer profile.
type Customer struct {
	ID              string
	Phone           string
	Name            string
	SizePrefs       string
	StyleProfile    string
	PurchaseHistory string
	CurrentSignals  string
}

// IntentStage represents where a customer is in the purchase funnel.
type IntentStage string

const (
	StageAwareness     IntentStage = "awareness"
	StageConsideration IntentStage = "consideration"
	StageDecision      IntentStage = "decision"
	StageRetention     IntentStage = "retention"
	StageRisk          IntentStage = "risk"
)

// Signal is the structured lead signal extracted from a single inbound message.
type Signal struct {
	Stage        IntentStage
	Category     string   // e.g. "size_inquiry", "price_objection", "complaint"
	Products     []string
	SizeHints    []string
	Sentiment    string // "positive" | "neutral" | "negative"
	EscalateFlag bool
}

var escalationPhrases = []string{
	"bad experience", "last time", "never again", "disappointed",
	"speak to someone", "real person", "manager", "refund",
	"speak to a person", "talk to a human",
	// Explicit requests ("escalat" matches escalate, escalated, escalation)
	"escalat",
	"representative", "supervisor",
}

// ExtractSignal performs keyword-based intent and escalation detection.
func ExtractSignal(text string, _ Customer) Signal {
	lower := strings.ToLower(text)
	sig := Signal{Stage: StageAwareness, Sentiment: "neutral"}

	// Size inquiry
	if containsAny(lower, []string{"run small", "run large", "size", "fit", "sizing", "measurements"}) {
		sig.Category = "size_inquiry"
		sig.Stage = StageConsideration
	}

	// Price hesitation / objection
	if containsAny(lower, []string{"not sure", "worth it", "expensive", "cheaper", "think about", "maybe", "too much"}) {
		sig.Category = "price_objection"
		sig.Stage = StageDecision
	}

	// Positive purchase intent — overrides hesitation if both present
	if containsAny(lower, []string{"add to cart", "buy", "order", "want", "love it", "perfect", "sold", "checkout"}) {
		sig.Category = "purchase_intent"
		sig.Stage = StageDecision
		sig.Sentiment = "positive"
	}

	// Escalation signals — take highest priority
	for _, phrase := range escalationPhrases {
		if strings.Contains(lower, phrase) {
			sig.EscalateFlag = true
			sig.Stage = StageRisk
			sig.Sentiment = "negative"
			sig.Category = "escalation"
			break
		}
	}

	return sig
}

func containsAny(s string, phrases []string) bool {
	for _, p := range phrases {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}
