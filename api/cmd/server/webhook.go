package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/fitloop/api/internal/availability"
	"github.com/fitloop/api/internal/claude"
	"github.com/fitloop/api/internal/convo"
	"github.com/fitloop/api/internal/handoff"
	"github.com/fitloop/api/internal/lead"
	"github.com/fitloop/api/internal/linq"
	"github.com/fitloop/api/internal/rag"
	"github.com/fitloop/api/internal/scheduler"
)

func negativityThreshold() float64 {
	v := strings.TrimSpace(os.Getenv("ESCALATION_NEGATIVITY_THRESHOLD"))
	if v == "" {
		// Groq negativity 0–1; 0.65+ matches strong frustration. (0.72 missed scores like 0.70.)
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

// WebhookHandler returns the HTTP handler for inbound Linq webhook events.
func WebhookHandler(
	lq *linq.Client,
	ai *claude.Client,
	cs *convo.Store,
	le *lead.Engine,
	hs *handoff.Service,
	sc *scheduler.Scheduler,
	av *availability.Store,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !lq.ValidateSignature(r) {
			log.Printf("[webhook] invalid signature from %s", r.RemoteAddr)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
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
			return
		}

		ctx := r.Context()
		log.Printf("[webhook] inbound from %s: %q", phone, text)

		customer, err := le.GetOrCreateCustomer(ctx, phone)
		if err != nil {
			log.Printf("[webhook] get/create customer error: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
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

		// First message only: save acquisition source from [Tag] or default env.
		if len(thread.Messages) == 1 {
			src := lead.ExtractAcquisitionSource(text)
			if src == "" {
				src = strings.TrimSpace(os.Getenv("DEFAULT_ACQUISITION_SOURCE"))
			}
			if src != "" {
				if err := le.SetAcquisitionSourceIfEmpty(ctx, customer.ID, src); err != nil {
					log.Printf("[webhook] acquisition_source: %v", err)
				}
			}
		}

		paused, err := cs.IsAIPaused(ctx, phone)
		if err != nil {
			log.Printf("[webhook] ai_paused check: %v", err)
		}
		if paused {
			log.Printf("[webhook] AI paused for %s — skipping Groq/Linq reply", phone)
			w.WriteHeader(http.StatusOK)
			return
		}

		var sent claude.SentimentResult
		if strings.TrimSpace(os.Getenv("GROQ_API_KEY")) != "" {
			sent, err = ai.AnalyzeSentiment(ctx, text)
			if err != nil {
				log.Printf("[webhook] sentiment error (fallback neutral): %v", err)
				sent = claude.SentimentResult{Negativity: 0.35, Label: "neutral"}
			}
		} else {
			sent = claude.SentimentResult{Negativity: 0.35, Label: "neutral"}
		}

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

		// Attach sentiment details to the latest user message for the dashboard.
		if n := len(thread.Messages); n > 0 && thread.Messages[n-1].Role == "user" {
			thread.Messages[n-1].SentimentScore = &score
			thread.Messages[n-1].SentimentLabel = signal.Sentiment
			if err := cs.SaveThread(ctx, phone, thread); err != nil {
				log.Printf("[webhook] save thread (sentiment on user message): %v", err)
			}
		}

		shouldEscalate := groqEscalate || handoff.ShouldEscalate(signal, thread)
		highFrustrationNoAgent := false
		if shouldEscalate {
			open, _ := hs.HasOpenHandoff(ctx, customer.ID)
			if open {
				log.Printf("[webhook] escalation requested but handoff already open for %s", phone)
				w.WriteHeader(http.StatusOK)
				return
			}
			agentReady := av.IsAvailable(ctx)
			if !agentReady {
				log.Printf("[webhook] escalation for %s but agent unavailable — continuing with AI (neg=%.2f)", phone, score)
				highFrustrationNoAgent = true
			} else {
				trigger := "sentiment_threshold"
				if groqEscalate {
					trigger = "sentiment_threshold"
				} else {
					trigger = "keyword_or_funnel"
				}
				log.Printf("[webhook] escalating customer %s (trigger=%s, negativity=%.2f)", phone, trigger, score)
				if err := hs.Escalate(ctx, customer, trigger); err != nil {
					log.Printf("[webhook] escalate error (no thread line / no duplicate SMS): %v", err)
					w.WriteHeader(http.StatusOK)
					return
				}
				thread.Append(convo.Message{Role: "assistant", Content: handoff.SoftEscalationMessage})
				if err := cs.SaveThread(ctx, phone, thread); err != nil {
					log.Printf("[webhook] save thread after escalation: %v", err)
				}
				w.WriteHeader(http.StatusOK)
				return
			}
		}

		if err := lq.SendTypingIndicator(ctx, phone); err != nil {
			log.Printf("[webhook] typing indicator error: %v", err)
		}

		// Pull product snippets to ground recommendations.
		productSnippets := rag.RetrieveProductSnippets(text, 4)
		productContext := strings.Join(productSnippets, "\n\n")

		truncated := thread.Truncated()
		var promptOpts *claude.PromptOpts
		if highFrustrationNoAgent {
			promptOpts = &claude.PromptOpts{HighFrustrationNoAgent: true}
		}
		reply, err := ai.Reply(ctx, claude.ReplyRequest{
			SystemPrompt: claude.FitLoopSystemPrompt(customer, promptOpts, productContext),
			Thread:       truncated,
		})
		if err != nil {
			// Skip generic fallback SMS on transient model errors.
			log.Printf("[webhook] Groq Reply error (no SMS sent): %v", err)
			w.WriteHeader(http.StatusOK)
			return
		}

		if err := lq.SendMessage(ctx, phone, reply); err != nil {
			log.Printf("[webhook] send message error: %v", err)
		}

		thread.Append(convo.Message{Role: "assistant", Content: reply})
		if err := cs.SaveThread(ctx, phone, thread); err != nil {
			log.Printf("[webhook] save thread (assistant) error: %v", err)
		}

		sc.MaybeQueue(ctx, customer, signal)

		w.WriteHeader(http.StatusOK)
	}
}
