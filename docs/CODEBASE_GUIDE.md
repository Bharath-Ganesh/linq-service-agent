# FitLoop Codebase Guide

This doc explains how the project is organized, how data flows, and where to change things.

## 1) High-Level Architecture

FitLoop has two apps:

- `api/` (Go): webhook ingestion, AI orchestration, lead tracking, handoffs, product RAG
- `dashboard/` (Next.js): lead inbox, handoff queue, analytics, products, ops visibility

Infra in local dev:

- Postgres: persistent customer/lead/handoff/conversation metadata
- Redis: availability toggle + follow-up scheduler
- Linq: inbound/outbound messaging transport
- Groq LLM: response generation + sentiment scoring

## 2) End-to-End Message Flow

1. Customer sends text to Linq number.
2. Linq calls `POST /webhook/linq`.
3. API verifies signature, parses inbound payload, loads thread/customer.
4. API computes sentiment + lead signal.
5. If handoff is needed and agent is available: open handoff + pause AI.
6. Else generate AI reply (with product context from RAG) and send via Linq.
7. Dashboard reads from API endpoints (`/api/leads`, `/api/handoffs`, etc.).

## 3) Project Structure

```text
fitloop/
├── api/
│   ├── cmd/
│   │   ├── server/            # main API server + routes + webhook handler
│   │   └── genqr/             # QR generator for starter SMS payload
│   ├── data/
│   │   └── products.json      # demo product catalog used by RAG
│   ├── internal/
│   │   ├── availability/      # agent on-duty state (Redis/env-backed)
│   │   ├── claude/            # Groq chat/sentiment clients + system prompt
│   │   ├── convo/             # thread persistence + ai_paused flag
│   │   ├── db/                # Postgres connection + migrations bootstrap
│   │   ├── handoff/           # handoff lifecycle + SLA timestamp
│   │   ├── lead/              # lead extraction, list, analytics, attribution
│   │   ├── linq/              # Linq API client + webhook payload parser
│   │   ├── phone/             # E.164 phone normalization utilities
│   │   ├── rag/               # product retrieval from embedded catalog
│   │   └── scheduler/         # delayed follow-up queue
│   └── migrations/            # SQL schema evolution
├── dashboard/
│   ├── app/                   # routes (overview, leads, handoffs, products, start)
│   ├── components/            # reusable UI blocks
│   └── lib/                   # API client functions + TS types
├── docker-compose.yml
├── .env.example
└── README.md
```

## 4) Key Backend Files

- `api/cmd/server/main.go`
  - boots services and mounts all HTTP routes
  - includes `/api/ops/status` for demo diagnostics
- `api/cmd/server/webhook.go`
  - core inbound handler
  - sentiment + escalation logic
  - AI reply generation and outbound send
- `api/internal/linq/webhook_parse.go`
  - parses different Linq payload versions into `(phone, text)`
- `api/internal/claude/prompt.go`
  - assistant persona, tone, grounding behavior
- `api/internal/rag/products.go`
  - product retrieval, snippet building, link resolution
- `api/internal/handoff/service.go`
  - creates/resolves handoffs, fetches queue rows, tracks first response SLA
- `api/internal/convo/store.go`
  - loads/saves conversation threads + AI pause state
- `api/internal/lead/engine.go`
  - lead list endpoints, analytics, latest signal, acquisition source persistence

## 5) Key Dashboard Files

- `dashboard/app/(dashboard)/page.tsx` - overview
- `dashboard/app/(dashboard)/leads/page.tsx` - lead list
- `dashboard/app/(dashboard)/leads/[id]/page.tsx` - conversation detail
- `dashboard/app/(dashboard)/handoffs/page.tsx` - handoff inbox
- `dashboard/app/products/page.tsx` + `products/[id]/page.tsx` - demo catalog pages
- `dashboard/lib/api.ts` - all API fetch wrappers
- `dashboard/lib/types.ts` - shared UI contracts

## 6) Data Model (Conceptual)

Primary entities:

- `customers`: phone + profile + attribution source
- `conversations`: thread JSON + `ai_paused`
- `lead_signals`: stage/sentiment/escalation snapshots over time
- `handoffs`: open/resolved agent work items + first agent reply timestamp

The dashboard mostly renders API-shaped rows; it does not query DB directly.

## 7) Configuration and Environment

Most important variables:

- Linq: `LINQ_API_TOKEN`, `LINQ_FROM_NUMBER`, `LINQ_WEBHOOK_SECRET`
- LLM: `GROQ_API_KEY`, optional `GROQ_MODEL`
- App: `API_SECRET`, `DASHBOARD_URL`
- Behavior: `ESCALATION_NEGATIVITY_THRESHOLD`, `DEFAULT_ACQUISITION_SOURCE`
- RAG links: `FITLOOP_PRODUCTS_BASE_URL` (optional override)

Use `.env.example` as the template and copy to `.env`.

## 8) Common Debug Checklist

If inbound replies stop:

1. Check ngrok/live webhook URL (`GET /webhook/linq` should respond).
2. Verify Linq webhook secret matches `LINQ_WEBHOOK_SECRET`.
3. Check handoff state (`/api/handoffs`) and agent availability.
4. Check `/api/ops/status`:
   - `openHandoffs`
   - `agentAvailable`
   - `testInboundByPhone` latest timestamp

If outbound works but inbound does not, the issue is almost always webhook routing/signature.

## 9) Where To Extend Next

- Better product retrieval (embeddings + vector search)
- Auto-release handoffs after idle time
- Multi-tenant brand configs (prompt + catalog per brand)
- Add tests around webhook happy path and parser variants

