# FitLoop — local dev helpers
.PHONY: up down api-ngrok-hint

# Postgres + Redis + API (port 8080). Point ngrok at 8080, not 3000.
up:
	docker compose up --build

down:
	docker compose down

api-ngrok-hint:
	@echo "1) make up   (or run the API on :8080 with .env loaded)"
	@echo "2) ngrok http 8080"
	@echo "3) Set Linq webhook URL to https://<your-ngrok>/webhook/linq"
