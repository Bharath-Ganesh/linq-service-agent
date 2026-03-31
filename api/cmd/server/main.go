package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fitloop/api/internal/availability"
	"github.com/fitloop/api/internal/claude"
	"github.com/fitloop/api/internal/convo"
	"github.com/fitloop/api/internal/db"
	"github.com/fitloop/api/internal/handoff"
	"github.com/fitloop/api/internal/lead"
	"github.com/fitloop/api/internal/linq"
	"github.com/fitloop/api/internal/phone"
	"github.com/fitloop/api/internal/rag"
	"github.com/fitloop/api/internal/scheduler"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func main() {
	// --- Database ---
	pool := db.Connect(os.Getenv("DATABASE_URL"))
	defer pool.Close()

	migrationsDir := migrationsDirPath()
	db.RunMigrations(pool, migrationsDir)

	// --- Services ---
	linqClient := linq.NewClient(
		os.Getenv("LINQ_API_TOKEN"),
		os.Getenv("LINQ_FROM_NUMBER"),
	)
	aiClient := claude.NewClient(
		os.Getenv("GROQ_API_KEY"),
		os.Getenv("GROQ_MODEL"),
	)
	convoStore := convo.NewStore(pool)
	leadEngine := lead.NewEngine(pool)
	handoffSvc := handoff.NewService(pool, linqClient, convoStore)
	sched := scheduler.NewScheduler(os.Getenv("REDIS_URL"))
	availStore := availability.New(os.Getenv("REDIS_URL"))

	// --- Router ---
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	dashboardURL := os.Getenv("DASHBOARD_URL")
	if dashboardURL == "" {
		dashboardURL = "http://localhost:3000"
	}
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{dashboardURL, "http://localhost:3000"},
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "OPTIONS"},
		AllowedHeaders: []string{
			"Authorization",
			"Content-Type",
			"X-Webhook-Signature",
			"X-Webhook-Timestamp",
			"X-Webhook-Event",
			"X-Webhook-Subscription-ID",
		},
	}))

	// Public liveness endpoint.
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "fitloop-api"})
	})

	// --- Routes ---

	// Linq webhook endpoint.
	r.Get("/webhook/linq", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("FitLoop: Linq webhook URL is correct. This route expects POST from Linq.\n"))
	})
	r.Post("/webhook/linq", WebhookHandler(linqClient, aiClient, convoStore, leadEngine, handoffSvc, sched, availStore))

	// Dashboard API
	r.Route("/api", func(r chi.Router) {
		r.Use(BearerAuthMiddleware)

		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "fitloop-api"})
		})

		// Send an outbound message and persist it on the thread.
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
			if _, err := leadEngine.GetOrCreateCustomer(ctx, to); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if err := linqClient.SendMessage(ctx, to, body.Message); err != nil {
				http.Error(w, fmt.Sprintf("send failed: %v", err), http.StatusInternalServerError)
				return
			}
			thread, err := convoStore.LoadThread(ctx, to)
			if err != nil {
				log.Printf("[messages/send] load thread: %v", err)
				thread = &convo.Thread{}
			}
			thread.Append(convo.Message{Role: "assistant", Content: body.Message})
			if err := convoStore.SaveThread(ctx, to, thread); err != nil {
				log.Printf("[messages/send] save thread: %v", err)
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "to": to})
		})

		// Leads
		r.Get("/leads", func(w http.ResponseWriter, r *http.Request) {
			leads, err := leadEngine.ListLeads(r.Context(), r.URL.Query().Get("stage"), r.URL.Query().Get("sentiment"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, leads)
		})

		r.Get("/leads/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			messages, err := convoStore.GetMessages(r.Context(), id)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			out := map[string]any{"messages": messages}
			if insight, err := leadEngine.LatestSignalForCustomer(r.Context(), id); err != nil {
				log.Printf("[api] latest signal: %v", err)
			} else if insight != nil {
				out["latestSignal"] = insight
			}
			if src, err := leadEngine.CustomerAcquisitionSource(r.Context(), id); err != nil {
				log.Printf("[api] acquisition_source: %v", err)
			} else if src != "" {
				out["acquisitionSource"] = src
			}
			writeJSON(w, http.StatusOK, out)
		})

		// Demo product catalog.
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

		// Analytics
		r.Get("/analytics/summary", func(w http.ResponseWriter, r *http.Request) {
			summary, err := leadEngine.AnalyticsSummary(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, summary)
		})

		r.Get("/analytics/funnel", func(w http.ResponseWriter, r *http.Request) {
			funnel, err := leadEngine.FunnelBreakdown(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, funnel)
		})

		// Agent availability toggle.
		r.Get("/agent/availability", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			writeJSON(w, http.StatusOK, map[string]any{
				"available": availStore.IsAvailable(ctx),
				"persisted": availStore.RedisConfigured(),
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
			if err := availStore.SetAvailable(r.Context(), body.Available); err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"available": body.Available,
				"persisted": true,
			})
		})

		// Quick diagnostics endpoint.
		r.Get("/ops/status", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			openHandoffs, err := handoffSvc.OpenCount(ctx)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			agentAvail := availStore.IsAvailable(ctx)
			linqFrom := strings.TrimSpace(os.Getenv("LINQ_FROM_NUMBER"))
			ngrokHint := strings.TrimSpace(os.Getenv("DASHBOARD_URL"))

			phones := []string{"+12179794568", "+12066798154"}
			inbound := map[string]any{}
			for _, p := range phones {
				ts, err := convoStore.LatestInboundAtByPhone(ctx, p)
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

		// Handoffs / agent inbox
		r.Get("/handoffs", func(w http.ResponseWriter, r *http.Request) {
			rows, err := handoffSvc.ListOpen(r.Context())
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
			phone, _, err := handoffSvc.LookupOpen(ctx, handoffID)
			if err != nil {
				http.Error(w, "handoff not found or already resolved", http.StatusNotFound)
				return
			}
			if err := linqClient.SendMessage(ctx, phone, body.Message); err != nil {
				http.Error(w, fmt.Sprintf("send failed: %v", err), http.StatusInternalServerError)
				return
			}
			thread, err := convoStore.LoadThread(ctx, phone)
			if err != nil {
				log.Printf("[handoffs/reply] load thread: %v", err)
				thread = &convo.Thread{}
			}
			thread.Append(convo.Message{Role: "agent", Content: body.Message})
			if err := convoStore.SaveThread(ctx, phone, thread); err != nil {
				log.Printf("[handoffs/reply] save thread: %v", err)
			}
			if err := handoffSvc.RecordFirstAgentReply(ctx, handoffID); err != nil {
				log.Printf("[handoffs/reply] first agent reply timestamp: %v", err)
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
		})

		r.Post("/handoffs/{id}/resolve", func(w http.ResponseWriter, r *http.Request) {
			handoffID := chi.URLParam(r, "id")
			if err := handoffSvc.Resolve(r.Context(), handoffID); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "resolved"})
		})
	})

	// --- Start ---
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("✅ FitLoop API listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

// BearerAuthMiddleware validates the API_SECRET Bearer token.
func BearerAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret := os.Getenv("API_SECRET")
		if secret == "" {
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+secret {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// migrationsDirPath resolves the migrations folder for both Docker and go run.
func migrationsDirPath() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "migrations")
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	_, filename, _, _ := runtime.Caller(0)
	// api/cmd/server -> ../../migrations
	return filepath.Join(filepath.Dir(filename), "..", "..", "migrations")
}
