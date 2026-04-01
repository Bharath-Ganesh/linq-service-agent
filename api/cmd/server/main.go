package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/fitloop/api/internal/availability"
	"github.com/fitloop/api/internal/convo"
	"github.com/fitloop/api/internal/db"
	"github.com/fitloop/api/internal/handoff"
	"github.com/fitloop/api/internal/lead"
	"github.com/fitloop/api/internal/linq"
	"github.com/fitloop/api/internal/llm"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func main() {
	pool := db.Connect(os.Getenv("DATABASE_URL"))
	defer pool.Close()

	migrationsDir := migrationsDirPath()
	db.RunMigrations(pool, migrationsDir)

	linqClient := linq.NewClient(
		os.Getenv("LINQ_API_TOKEN"),
		os.Getenv("LINQ_FROM_NUMBER"),
	)
	aiClient := llm.NewClient(
		os.Getenv("GROQ_API_KEY"),
		os.Getenv("GROQ_MODEL"),
	)
	convoStore := convo.NewStore(pool)
	leadEngine := lead.NewEngine(pool)
	handoffSvc := handoff.NewService(pool, linqClient, convoStore)
	availStore := availability.New(os.Getenv("REDIS_URL"))

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	dashboardURL := os.Getenv("DASHBOARD_URL")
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

	registerRoutes(r, serverDeps{
		linqClient: linqClient,
		aiClient:   aiClient,
		convoStore: convoStore,
		leadEngine: leadEngine,
		handoffSvc: handoffSvc,
		availStore: availStore,
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("✅ FitLoop API listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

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

func migrationsDirPath() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "migrations")
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	_, filename, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(filename), "..", "..", "migrations")
}
