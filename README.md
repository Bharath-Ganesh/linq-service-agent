# FitLoop Concierge+

Linq-powered iMessage shopping assistant for FitLoop.


## What It Does

- Handles inbound SMS/iMessage via Linq webhook
- Detects sentiment and optionally hands off to a human agent
- Tracks leads, stages, and handoffs in Postgres
- Shows live ops in a Next.js dashboard
- Recommends products from a lightweight RAG catalog

## Tech Stack

- Backend: Go (`api/`)  
  Receives Linq webhooks, validates signatures, runs sentiment + reply logic, manages handoffs, writes conversation/lead data, and exposes `/api/*` endpoints used by the dashboard.
- Frontend: Next.js (`dashboard/`)  
  Operator UI for leads, conversations, handoffs, analytics, products, and quick operational checks.
- Database: Postgres  
  Stores customers, conversation metadata, lead signals, handoffs, attribution, and SLA timestamps.
- Cache: Redis  
  Stores agent availability state.
- Messaging: Linq  
  Delivers inbound iMessage/SMS events to the webhook and sends outbound replies from the API.
- AI: Groq  
  Generates assistant replies and sentiment scores used in escalation/handoff decisions.
- Local infra: Docker Compose + ngrok  
  Runs services locally and exposes a public webhook URL for Linq during development/demo.

## Architecture
```mermaid
flowchart TD
    A[Customer taps NFC] --> B[Linq API]
    B --> C[Go API webhook.go]
    C --> D[Lead captured — Postgres]
    C --> E[Groq sentiment score]
    C --> F[RAG pipeline]
    E --> G{score >= 0.65?}
    G -->|yes| H[Agent handoff — AI paused]
    G -->|no| I[AI reply — RAG grounded]
    H --> J[Dashboard]
    I --> J
    D --> J
```

## Prerequisites

- Docker Desktop 4.0+ (or Docker Engine 24+) with Docker Compose v2
- ngrok CLI v3+ (with an active ngrok account)
- Linq account (API token, webhook secret, sending number)
- Groq API key
- Go 1.25+ (only needed if running API outside Docker)
- Node.js 20+ (only needed if running dashboard outside Docker)

## Setup

1. Create env file:

```bash
cp .env.example .env
```

2. Fill in required values in `.env`:

- `LINQ_API_TOKEN`
- `LINQ_FROM_NUMBER`
- `LINQ_WEBHOOK_SECRET`
- `GROQ_API_KEY`

3. Start services:

```bash
docker compose up --build
```

## Run (Local)

Open:

- Dashboard: `http://localhost:3000`
- API health: `http://localhost:8080/health`

## Webhook Setup (Local)

Run ngrok against the API port (`8080`):

```bash
ngrok http 8080
```

Set Linq webhook URL to:

`https://<your-ngrok-domain>/webhook/linq`

Verify quickly:

- `GET /webhook/linq` should return a plain-text confirmation message.

## Config (YAML)

QR generation and configurable messages are configured from YAML:

```bash
cp config/genqr.example.yaml config/genqr.yaml
go run ./api/cmd/genqr -config config/genqr.yaml
```

## Project Structure

```text
fitloop/
├── api/
│   ├── cmd/
│   │   ├── server/            # HTTP API + Linq webhook
│   │   └── genqr/             # QR generator for SMS start flow
│   ├── internal/
│   │   ├── llm/               # LLM layer (chat + sentiment + prompts; Groq-backed today)
│   │   ├── convo/             # Conversation storage (thread + ai_paused)
│   │   ├── handoff/           # Agent handoff workflow + SLA fields
│   │   ├── lead/              # Lead extraction, analytics, attribution
│   │   ├── linq/              # Linq client + webhook parser
│   │   ├── rag/               # Embedded product catalog retrieval
│   │   └── availability/      # Agent availability (Redis-backed)
│   └── migrations/            # Postgres schema migrations
├── dashboard/
│   ├── app/                   # Next.js routes (leads, handoffs, products)
│   ├── components/            # UI components
│   └── lib/                   # API clients and types
├── docker-compose.yml
└── Makefile
```

## API Endpoints (Common)

- `GET /health` - API liveness
- `GET /webhook/linq` - webhook URL check
- `GET /api/ops/status` - demo readiness snapshot (auth required)
- `GET /api/leads` - lead list
- `GET /api/handoffs` - open handoffs
- `GET /api/products` - demo product catalog
- `POST /api/messages/send` - outbound test send

## Environment Variables

- Use `.env.example` as the template.
- `DASHBOARD_URL` should be public in live demos (for clickable product links in messages).
- `DEFAULT_ACQUISITION_SOURCE` can tag first-touch source if message has no `[Tag]`.

## Troubleshooting

- Outbound works, inbound does not:
  - Check ngrok is online
  - Check Linq webhook URL points to current ngrok domain
  - Check `LINQ_WEBHOOK_SECRET` matches Linq dashboard
- No AI replies:
  - Check `/api/handoffs` for open handoff
  - Check `/api/agent/availability`
- Use `/api/ops/status` as a quick health dashboard.

## Copyright

@Bharath Ganesh

