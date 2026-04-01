package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/fitloop/api/internal/availability"
	"github.com/fitloop/api/internal/convo"
	"github.com/fitloop/api/internal/handoff"
	"github.com/fitloop/api/internal/lead"
	"github.com/fitloop/api/internal/linq"
	"github.com/fitloop/api/internal/llm"
	"github.com/fitloop/api/internal/rag"
)

func negativityThreshold() float64 {
	v := strings.TrimSpace(os.Getenv("ESCALATION_NEGATIVITY_THRESHOLD"))
	if v == "" {
		return 0.65
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0.65
	}
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func WebhookHandler(
	lq *linq.Client,
	ai *llm.Client,
	cs *convo.Store,
	le *lead.Engine,
	hs *handoff.Service,
	av *availability.Store,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in, ok := parseInboundWebhook(w, r, lq)
		if !ok {
			return
		}
		ctx := r.Context()
		log.Printf("[webhook] inbound from %s: %q", in.phone, in.text)

		customer, thread, ok := loadAndAppendInbound(ctx, in.phone, in.text, le, cs, w)
		if !ok {
			return
		}

		setAcquisitionOnFirstMessage(ctx, le, customer, thread, in.text)

		if isAIPaused(ctx, cs, in.phone, w) {
			return
		}

		sent := analyzeSentiment(ctx, ai, in.text)
		signal, score, groqEscalate := buildAndLogSignal(ctx, le, customer, in.text, sent)
		tagLastUserSentiment(ctx, cs, in.phone, thread, score, signal.Sentiment)

		highFrustrationNoAgent, shouldReturn := handleEscalation(
			ctx, hs, av, cs, customer, thread, in.phone, score, groqEscalate, signal, w,
		)
		if shouldReturn {
			return
		}

		sendAIReply(ctx, lq, ai, cs, customer, thread, in.phone, in.text, highFrustrationNoAgent)
		w.WriteHeader(http.StatusOK)
	}
}

type inboundInput struct {
	phone string
	text  string
}

func parseInboundWebhook(w http.ResponseWriter, r *http.Request, lq *linq.Client) (inboundInput, bool) {
	if !lq.ValidateSignature(r) {
		log.Printf("[webhook] invalid signature from %s", r.RemoteAddr)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return inboundInput{}, false
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return inboundInput{}, false
	}
	r.Body = io.NopCloser(bytes.NewBuffer(body))
	eventType := strings.TrimSpace(r.Header.Get("X-Webhook-Event"))
	if eventType == "" {
		var env struct {
			Type      string `json:"type"`
			EventType string `json:"event_type"`
		}
		_ = json.Unmarshal(body, &env)
		eventType = env.EventType
		if eventType == "" {
			eventType = env.Type
		}
	}
	ourLine := strings.TrimSpace(os.Getenv("LINQ_FROM_NUMBER"))
	phone, text, ok := linq.ParseInboundMessage(body, eventType, ourLine)
	if !ok {
		w.WriteHeader(http.StatusOK)
		return inboundInput{}, false
	}
	return inboundInput{phone: phone, text: text}, true
}

func loadAndAppendInbound(
	ctx context.Context,
	phone, text string,
	le *lead.Engine,
	cs *convo.Store,
	w http.ResponseWriter,
) (*lead.Customer, *convo.Thread, bool) {
	customer, err := le.GetOrCreateCustomer(ctx, phone)
	if err != nil {
		log.Printf("[webhook] get/create customer error: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return nil, nil, false
	}
	thread, err := cs.LoadThread(ctx, phone)
	if err != nil {
		log.Printf("[webhook] load thread error: %v", err)
		thread = &convo.Thread{}
	}
	thread.Append(convo.Message{Role: "user", Content: text})
	if err := cs.SaveThread(ctx, phone, thread); err != nil {
		log.Printf("[webhook] save thread error: %v", err)
	}
	return customer, thread, true
}

func setAcquisitionOnFirstMessage(ctx context.Context, le *lead.Engine, customer *lead.Customer, thread *convo.Thread, text string) {
	if len(thread.Messages) != 1 {
		return
	}
	src := lead.ExtractAcquisitionSource(text)
	if src == "" {
		src = strings.TrimSpace(os.Getenv("DEFAULT_ACQUISITION_SOURCE"))
	}
	if src == "" {
		return
	}
	if err := le.SetAcquisitionSourceIfEmpty(ctx, customer.ID, src); err != nil {
		log.Printf("[webhook] acquisition_source: %v", err)
	}
}

func isAIPaused(ctx context.Context, cs *convo.Store, phone string, w http.ResponseWriter) bool {
	paused, err := cs.IsAIPaused(ctx, phone)
	if err != nil {
		log.Printf("[webhook] ai_paused check: %v", err)
	}
	if paused {
		log.Printf("[webhook] AI paused for %s — skipping Groq/Linq reply", phone)
		w.WriteHeader(http.StatusOK)
		return true
	}
	return false
}

func analyzeSentiment(ctx context.Context, ai *llm.Client, text string) llm.SentimentResult {
	if strings.TrimSpace(os.Getenv("GROQ_API_KEY")) == "" {
		return llm.SentimentResult{Negativity: 0.35, Label: "neutral"}
	}
	sent, err := ai.AnalyzeSentiment(ctx, text)
	if err != nil {
		log.Printf("[webhook] sentiment error (fallback neutral): %v", err)
		return llm.SentimentResult{Negativity: 0.35, Label: "neutral"}
	}
	return sent
}

func buildAndLogSignal(
	ctx context.Context,
	le *lead.Engine,
	customer *lead.Customer,
	text string,
	sent llm.SentimentResult,
) (lead.Signal, float64, bool) {
	th := negativityThreshold()
	groqEscalate := sent.Negativity >= th
	signal := lead.ExtractSignal(text, *customer)
	switch strings.ToLower(strings.TrimSpace(sent.Label)) {
	case "positive", "neutral", "negative":
		signal.Sentiment = sent.Label
	default:
		if sent.Negativity >= 0.65 {
			signal.Sentiment = "negative"
		} else if sent.Negativity >= 0.35 {
			signal.Sentiment = "neutral"
		} else {
			signal.Sentiment = "positive"
		}
	}
	score := sent.Negativity
	if groqEscalate {
		signal.EscalateFlag = true
	}
	if err := le.LogSignal(ctx, customer.ID, signal, &score); err != nil {
		log.Printf("[webhook] log signal error: %v", err)
	}
	return signal, score, groqEscalate
}

func tagLastUserSentiment(ctx context.Context, cs *convo.Store, phone string, thread *convo.Thread, score float64, sentiment string) {
	if n := len(thread.Messages); n > 0 && thread.Messages[n-1].Role == "user" {
		thread.Messages[n-1].SentimentScore = &score
		thread.Messages[n-1].SentimentLabel = sentiment
		if err := cs.SaveThread(ctx, phone, thread); err != nil {
			log.Printf("[webhook] save thread (sentiment on user message): %v", err)
		}
	}
}

func handleEscalation(
	ctx context.Context,
	hs *handoff.Service,
	av *availability.Store,
	cs *convo.Store,
	customer *lead.Customer,
	thread *convo.Thread,
	phone string,
	score float64,
	groqEscalate bool,
	signal lead.Signal,
	w http.ResponseWriter,
) (highFrustrationNoAgent bool, shouldReturn bool) {
	shouldEscalate := groqEscalate || handoff.ShouldEscalate(signal, thread)
	if !shouldEscalate {
		return false, false
	}
	open, _ := hs.HasOpenHandoff(ctx, customer.ID)
	if open {
		log.Printf("[webhook] escalation requested but handoff already open for %s", phone)
		w.WriteHeader(http.StatusOK)
		return false, true
	}
	if !av.IsAvailable(ctx) {
		log.Printf("[webhook] escalation for %s but agent unavailable — continuing with AI (neg=%.2f)", phone, score)
		return true, false
	}
	trigger := "sentiment_threshold"
	if !groqEscalate {
		trigger = "keyword_or_funnel"
	}
	log.Printf("[webhook] escalating customer %s (trigger=%s, negativity=%.2f)", phone, trigger, score)
	if err := hs.Escalate(ctx, customer, trigger); err != nil {
		log.Printf("[webhook] escalate error (no thread line / no duplicate SMS): %v", err)
		w.WriteHeader(http.StatusOK)
		return false, true
	}
	thread.Append(convo.Message{Role: "assistant", Content: handoff.SoftEscalationMessage})
	if err := cs.SaveThread(ctx, phone, thread); err != nil {
		log.Printf("[webhook] save thread after escalation: %v", err)
	}
	w.WriteHeader(http.StatusOK)
	return false, true
}

func sendAIReply(
	ctx context.Context,
	lq *linq.Client,
	ai *llm.Client,
	cs *convo.Store,
	customer *lead.Customer,
	thread *convo.Thread,
	phone, text string,
	highFrustrationNoAgent bool,
) {
	if err := lq.SendTypingIndicator(ctx, phone); err != nil {
		log.Printf("[webhook] typing indicator error: %v", err)
	}
	productSnippets := rag.RetrieveProductSnippets(text, 4)
	productContext := strings.Join(productSnippets, "\n\n")
	truncated := thread.Truncated()
	var promptOpts *llm.PromptOpts
	if highFrustrationNoAgent {
		promptOpts = &llm.PromptOpts{HighFrustrationNoAgent: true}
	}
	reply, err := ai.Reply(ctx, llm.ReplyRequest{
		SystemPrompt: llm.FitLoopSystemPrompt(customer, promptOpts, productContext),
		Thread:       truncated,
	})
	if err != nil {
		log.Printf("[webhook] Groq Reply error (no SMS sent): %v", err)
		return
	}
	if err := lq.SendMessage(ctx, phone, reply); err != nil {
		log.Printf("[webhook] send message error: %v", err)
	}
	thread.Append(convo.Message{Role: "assistant", Content: reply})
	if err := cs.SaveThread(ctx, phone, thread); err != nil {
		log.Printf("[webhook] save thread (assistant) error: %v", err)
	}
}
