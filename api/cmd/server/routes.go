package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/fitloop/api/internal/availability"
	"github.com/fitloop/api/internal/convo"
	"github.com/fitloop/api/internal/handoff"
	"github.com/fitloop/api/internal/lead"
	"github.com/fitloop/api/internal/linq"
	"github.com/fitloop/api/internal/llm"
	"github.com/fitloop/api/internal/phone"
	"github.com/fitloop/api/internal/rag"
	"github.com/go-chi/chi/v5"
)

type serverDeps struct {
	linqClient *linq.Client
	aiClient   *llm.Client
	convoStore *convo.Store
	leadEngine *lead.Engine
	handoffSvc *handoff.Service
	availStore *availability.Store
}

func registerRoutes(r chi.Router, d serverDeps) {
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "fitloop-api"})
	})

	r.Get("/webhook/linq", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("FitLoop: Linq webhook URL is correct. This route expects POST from Linq.\n"))
	})
	r.Post("/webhook/linq", WebhookHandler(
		d.linqClient, d.aiClient, d.convoStore, d.leadEngine, d.handoffSvc, d.availStore,
	))

	r.Route("/api", func(r chi.Router) {
		r.Use(BearerAuthMiddleware)

		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "fitloop-api"})
		})

		r.Post("/messages/send", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				To      string `json:"to"`
				Message string `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			to := phone.ToE164(body.To)
			if to == "" || body.Message == "" {
				http.Error(w, "to and message required", http.StatusBadRequest)
				return
			}
			ctx := r.Context()
			if _, err := d.leadEngine.GetOrCreateCustomer(ctx, to); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if err := d.linqClient.SendMessage(ctx, to, body.Message); err != nil {
				http.Error(w, fmt.Sprintf("send failed: %v", err), http.StatusInternalServerError)
				return
			}
			thread, err := d.convoStore.LoadThread(ctx, to)
			if err != nil {
				log.Printf("[messages/send] load thread: %v", err)
				thread = &convo.Thread{}
			}
			thread.Append(convo.Message{Role: "assistant", Content: body.Message})
			if err := d.convoStore.SaveThread(ctx, to, thread); err != nil {
				log.Printf("[messages/send] save thread: %v", err)
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "to": to})
		})

		r.Get("/leads", func(w http.ResponseWriter, r *http.Request) {
			leads, err := d.leadEngine.ListLeads(r.Context(), r.URL.Query().Get("stage"), r.URL.Query().Get("sentiment"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, leads)
		})

		r.Get("/leads/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			messages, err := d.convoStore.GetMessages(r.Context(), id)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			out := map[string]any{"messages": messages}
			if insight, err := d.leadEngine.LatestSignalForCustomer(r.Context(), id); err != nil {
				log.Printf("[api] latest signal: %v", err)
			} else if insight != nil {
				out["latestSignal"] = insight
			}
			if src, err := d.leadEngine.CustomerAcquisitionSource(r.Context(), id); err != nil {
				log.Printf("[api] acquisition_source: %v", err)
			} else if src != "" {
				out["acquisitionSource"] = src
			}
			writeJSON(w, http.StatusOK, out)
		})

		r.Get("/products", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, rag.ListProducts())
		})
		r.Get("/products/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			p, ok := rag.GetProductByID(id)
			if !ok {
				http.Error(w, "product not found", http.StatusNotFound)
				return
			}
			writeJSON(w, http.StatusOK, p)
		})

		r.Get("/analytics/summary", func(w http.ResponseWriter, r *http.Request) {
			summary, err := d.leadEngine.AnalyticsSummary(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, summary)
		})

		r.Get("/analytics/funnel", func(w http.ResponseWriter, r *http.Request) {
			funnel, err := d.leadEngine.FunnelBreakdown(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, funnel)
		})

		r.Get("/agent/availability", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			writeJSON(w, http.StatusOK, map[string]any{
				"available": d.availStore.IsAvailable(ctx),
				"persisted": d.availStore.RedisConfigured(),
			})
		})
		r.Put("/agent/availability", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Available bool `json:"available"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			ctx := r.Context()
			if err := d.availStore.SetAvailable(ctx, body.Available); err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			riskOpened := 0
			if body.Available {
				riskOpened = openRiskBacklogForAvailableAgent(ctx, d)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"available":          body.Available,
				"persisted":          true,
				"riskHandoffsOpened": riskOpened,
			})
		})

		r.Get("/ops/status", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			openHandoffs, err := d.handoffSvc.OpenCount(ctx)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			agentAvail := d.availStore.IsAvailable(ctx)
			linqFrom := strings.TrimSpace(os.Getenv("LINQ_FROM_NUMBER"))
			ngrokHint := strings.TrimSpace(os.Getenv("DASHBOARD_URL"))
			phones := []string{"+12179794568", "+12066798154"}
			inbound := map[string]any{}
			for _, p := range phones {
				ts, err := d.convoStore.LatestInboundAtByPhone(ctx, p)
				if err != nil {
					inbound[p] = map[string]any{"error": err.Error()}
					continue
				}
				var ageSec *int64
				var iso *string
				if ts != nil {
					v := ts.UTC().Format(time.RFC3339)
					iso = &v
					n := int64(time.Since(*ts).Seconds())
					ageSec = &n
				}
				inbound[p] = map[string]any{
					"latestInboundAt":   iso,
					"inboundAgeSeconds": ageSec,
				}
			}

			writeJSON(w, http.StatusOK, map[string]any{
				"status":             "ok",
				"agentAvailable":     agentAvail,
				"openHandoffs":       openHandoffs,
				"linqFromNumber":     linqFrom,
				"dashboardURL":       ngrokHint,
				"testInboundByPhone": inbound,
			})
		})

		r.Get("/handoffs", func(w http.ResponseWriter, r *http.Request) {
			_ = openRiskBacklogForAvailableAgent(r.Context(), d)
			rows, err := d.handoffSvc.ListOpen(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, rows)
		})

		r.Post("/handoffs/{id}/reply", func(w http.ResponseWriter, r *http.Request) {
			handoffID := chi.URLParam(r, "id")
			var body struct {
				Message string `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if strings.TrimSpace(body.Message) == "" {
				http.Error(w, "message required", http.StatusBadRequest)
				return
			}
			ctx := r.Context()
			phone, _, err := d.handoffSvc.LookupOpen(ctx, handoffID)
			if err != nil {
				http.Error(w, "handoff not found or already resolved", http.StatusNotFound)
				return
			}
			if err := d.linqClient.SendMessage(ctx, phone, body.Message); err != nil {
				http.Error(w, fmt.Sprintf("send failed: %v", err), http.StatusInternalServerError)
				return
			}
			thread, err := d.convoStore.LoadThread(ctx, phone)
			if err != nil {
				log.Printf("[handoffs/reply] load thread: %v", err)
				thread = &convo.Thread{}
			}
			thread.Append(convo.Message{Role: "agent", Content: body.Message})
			if err := d.convoStore.SaveThread(ctx, phone, thread); err != nil {
				log.Printf("[handoffs/reply] save thread: %v", err)
			}
			if err := d.handoffSvc.RecordFirstAgentReply(ctx, handoffID); err != nil {
				log.Printf("[handoffs/reply] first agent reply timestamp: %v", err)
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
		})

		r.Post("/handoffs/{id}/resolve", func(w http.ResponseWriter, r *http.Request) {
			handoffID := chi.URLParam(r, "id")
			ctx := r.Context()
			customerID, fresh, err := d.handoffSvc.Resolve(ctx, handoffID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if fresh {
				nu := 0.35
				reset := lead.Signal{
					Stage:        lead.StageAwareness,
					Category:     "handoff_resolved",
					Sentiment:    "neutral",
					EscalateFlag: false,
				}
				if err := d.leadEngine.LogSignal(ctx, customerID, reset, &nu); err != nil {
					log.Printf("[handoffs/resolve] lead funnel reset signal: %v", err)
				}
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "resolved"})
		})
	})
}

func openRiskBacklogForAvailableAgent(ctx context.Context, d serverDeps) int {
	if !d.availStore.IsAvailable(ctx) {
		return 0
	}
	customers, err := d.leadEngine.ListCustomersLatestRiskWithoutOpenHandoff(ctx)
	if err != nil {
		log.Printf("[api] risk backlog: list: %v", err)
		return 0
	}
	opened := 0
	for i := range customers {
		cust := customers[i]
		open, _ := d.handoffSvc.HasOpenHandoff(ctx, cust.ID)
		if open {
			continue
		}
		if err := d.handoffSvc.Escalate(ctx, &cust, "risk_backlog_on_agent_available"); err != nil {
			log.Printf("[api] risk backlog escalate %s: %v", cust.ID, err)
			continue
		}
		opened++
	}
	if opened > 0 {
		log.Printf("[api] risk backlog: opened %d handoff(s)", opened)
	}
	return opened
}
