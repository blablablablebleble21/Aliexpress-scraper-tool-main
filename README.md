<div align="center">

# Essential Wishlist

**Turn a goal into a practical, value-ranked AliExpress wishlist.**

[![React](https://img.shields.io/badge/React-19.2-61DAFB?logo=react&logoColor=17221c)](https://react.dev/)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Python](https://img.shields.io/badge/Python-3.12-3776AB?logo=python&logoColor=white)](https://www.python.org/)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](https://docs.docker.com/compose/)

</div>

Essential Wishlist accepts topics such as `weekend camping`, `home office`, or `USB-C charger`. An open-weight language model turns broad topics into concrete essentials, Go searches AliExpress concurrently, and the app ranks affordable, popular listings into an editable in-app wishlist.

> [!IMPORTANT]
> This project creates an in-app wishlist with links to AliExpress. It does not sign in, place orders, or write products into an AliExpress account. Always verify price, shipping, seller, and availability before buying.

## Highlights

- Live progress over reconnecting WebSockets.
- Automatic planning or a temporary debug review/edit step.
- Manual essentials fallback when the language-model provider is unavailable.
- Four global search workers with per-job cancellation and progress.
- Website HTML and optional official Affiliate API providers.
- Ten-minute search cache, simultaneous-query deduplication, and one website request per second.
- Value ranking based on sales, rating, and relative price.
- Partial wishlists when only some searches succeed.
- Three non-root production containers with one public port.

## Quick start

You need Docker Desktop or Docker Engine with the Compose plugin.

1. Create the local environment file:

   ```powershell
   Copy-Item .env.example .env
   ```

   On macOS or Linux, use `cp .env.example .env`.

2. For automatic topic planning, put a Pollinations API key in `.env`:

   ```dotenv
   POLLINATIONS_API_KEY=your_key_here
   ```

   Without a key, the stack still starts normally and the UI asks for manual essential-item queries.

3. Build and run everything:

   ```bash
   docker compose up --build
   ```

4. Open **http://localhost:8000**.

Check container health with:

```bash
docker compose ps
```

Stop the stack with:

```bash
docker compose down
```

[`compose.yaml`](compose.yaml) is canonical. [`docker.yml`](docker.yml) is a compatibility wrapper, so this also works:

```bash
docker compose -f docker.yml up --build
```

## How it works

```mermaid
flowchart LR
    U[Browser] -->|HTTP + WebSocket| N[React + Nginx :8000]
    N -->|/api and /ws| G[Go API]
    G -->|private HTTP| P[Python planner]
    P -->|OpenAI-compatible request| L[Pollinations]
    G -->|rate-limited searches| A[AliExpress website]
    G -. optional .-> F[AliExpress Affiliate API]
```

Only Nginx is published to the host. The Go API and Python planner communicate on Compose's private network.

1. React validates one to eight topics and creates a job.
2. Python asks Pollinations' OpenAI-compatible endpoint to expand broad topics into essentials. A specific product remains one essential.
3. In **Auto-run**, Go immediately searches each essential. In **Review plan**, the UI pauses so names, queries, and priorities can be edited.
4. Go searches with a cancellable four-worker pool, ranks matching products, and streams ordered progress events.
5. React groups the resulting wishlist by the original topic and essential need.

The planner defaults to the Apache-2.0 open-weight `mistral-small-3.2` model. Hosted inference availability and quota are controlled by Pollinations.

## Ranking

Products over the optional maximum price are removed before scoring. Remaining candidates receive:

| Signal | Weight | Calculation |
|---|---:|---|
| Sales popularity | 42% | Log-scaled against the most-sold candidate |
| Rating | 18% | Normalized from 3–5 stars |
| Relative affordability | 40% | Lowest candidate price divided by listing price |

```text
value score = 100 × (0.42 × popularity + 0.18 × rating + 0.40 × affordability)
```

The price component rewards meaningful savings while log-scaling prevents one viral listing from dominating every result.

## AliExpress providers

`ALIEXPRESS_PROVIDER=auto` selects the official Affiliate API when both `ALIEXPRESS_APP_KEY` and `ALIEXPRESS_APP_SECRET` are configured. Otherwise it uses the public website provider. If an automatic Affiliate API request fails, the hybrid provider falls back to the website.

The website provider deliberately does not bypass consent pages, CAPTCHAs, or traffic controls. Affected wishlist items receive an `external_action_required` error and an official AliExpress search link that can be opened in a normal browser.

Website markup changes over time. Parser failures are kept as partial item errors instead of discarding successful results from the same job.

## Job API

All application endpoints are available through port 8000:

| Method | Endpoint | Purpose |
|---|---|---|
| `POST` | `/api/v1/jobs` | Create a wishlist job |
| `GET` | `/api/v1/jobs/{id}` | Retrieve a reconnectable snapshot |
| `PUT` | `/api/v1/jobs/{id}/plan` | Approve/edit a plan or provide manual essentials |
| `DELETE` | `/api/v1/jobs/{id}` | Cancel planning or searches |
| `GET` | `/api/v1/providers/status` | Check planner and AliExpress readiness |
| `GET` | `/ws/v1/jobs/{id}` | Stream ordered job events |
| `GET` | `/healthz` | Go process liveness |
| `GET` | `/readyz` | Go service readiness |

Example job request:

```json
{
  "topics": ["weekend camping", "USB-C charger"],
  "max_price": 35,
  "essentials_per_topic": 5,
  "products_per_item": 3,
  "plan_mode": "review"
}
```

Jobs move through `queued`, `planning`, `awaiting_review`, `awaiting_input`, `searching`, and a terminal `completed`, `failed`, or `cancelled` state.

Each WebSocket message follows this envelope:

```json
{
  "version": 1,
  "job_id": "uuid",
  "sequence": 7,
  "type": "item.completed",
  "timestamp": "2026-08-17T12:00:00Z",
  "payload": {}
}
```

The exact REST and event contracts live in [`contracts/openapi.yaml`](contracts/openapi.yaml) and [`contracts/events.schema.json`](contracts/events.schema.json).

## Configuration

Copy [`.env.example`](.env.example) before changing defaults.

| Variable | Default | Description |
|---|---|---|
| `APP_PORT` | `8000` | Public frontend port |
| `POLLINATIONS_API_KEY` | empty | Enables automatic language-model planning |
| `LLM_BASE_URL` | `https://gen.pollinations.ai/v1` | OpenAI-compatible planner endpoint |
| `LLM_MODEL` | `mistral-small-3.2` | Hosted planning model |
| `LLM_TIMEOUT_SECONDS` | `30` | Planner request timeout |
| `LLM_TEMPERATURE` | `0.2` | Planner sampling temperature |
| `ALIEXPRESS_PROVIDER` | `auto` | `auto`, `website`, or `affiliate` |
| `ALIEXPRESS_APP_KEY` | empty | Optional Affiliate API key |
| `ALIEXPRESS_APP_SECRET` | empty | Optional Affiliate API secret |
| `ALIEXPRESS_TRACKING_ID` | empty | Optional Affiliate tracking ID |
| `TARGET_CURRENCY` | `USD` | Affiliate API target currency |
| `SHIP_TO_COUNTRY` | `US` | Affiliate API destination country |
| `REQUEST_TIMEOUT_SECONDS` | `20` | AliExpress website timeout |

Secrets are passed only to backend containers. Do not add `.env` to version control.

## Project structure

```text
.
├── api/                     # Go HTTP/WebSocket gateway and orchestrator
│   ├── cmd/server/
│   └── internal/
│       ├── contracts/       # Generated DTOs plus event envelope
│       ├── jobs/            # Concurrency-safe in-memory jobs
│       ├── orchestrator/    # Planning/search worker workflow
│       ├── planner/         # Python service client
│       ├── ranking/         # Value scoring
│       ├── search/          # Website and Affiliate providers
│       └── server/          # REST and WebSocket handlers
├── planner/                 # Python 3.12/Pydantic planning service
├── frontend/                # React 19.2 + TypeScript + Vite + Nginx
├── contracts/               # Shared OpenAPI and WebSocket schemas
├── compose.yaml             # Canonical three-service deployment
└── docker.yml               # Compatibility wrapper
```

## Development and tests

### Go API

```bash
cd api
go test ./...
go run ./cmd/server
```

### React frontend

```bash
cd frontend
npm ci
npm test
npm run build
npm run dev
```

Vite proxies `/api` and `/ws` to a Go service running on port 8081.

### Python planner

The Docker test target exactly matches the intended Python runtime:

```bash
docker build --target test -f planner/Dockerfile -t essential-wishlist-planner-test .
docker run --rm essential-wishlist-planner-test
```

For local development, install `planner/requirements-dev.txt` and run:

```bash
python -m pytest -q planner/tests
python -m uvicorn planner.app.main:app --reload --port 8001
```

Tests mock Pollinations and AliExpress unless a live runtime check is explicitly performed.

### Regenerate shared DTOs

After changing `contracts/openapi.yaml`, regenerate both consumers:

```bash
cd api
go generate ./internal/contracts

cd ../frontend
npm run generate:types
```

Commit the regenerated `api/internal/contracts/openapi.gen.go` and `frontend/src/api/schema.ts` files with the contract change.

## Runtime behavior and limits

- Jobs and wishlists are memory-only; a container restart clears them.
- Completed jobs are retained for 30 minutes, with storage capped at 100 jobs.
- The current deployment is intentionally single-instance. PostgreSQL, Redis, accounts, and cross-device history are deferred.
- Only the debug-mode preference is stored in browser local storage.
- Live provider success depends on credentials, quota, regional availability, and AliExpress traffic controls.

## Troubleshooting

### The planner is unavailable

Add `POLLINATIONS_API_KEY` to `.env` and recreate the stack. You can also continue immediately by entering manual essentials in the UI.

### AliExpress requests an interactive check

Open the official search link shown for the affected item or retry later. The project does not evade website protections.

### Port 8000 is already in use

Set `APP_PORT=8080` in `.env`, restart Compose, and open http://localhost:8080.

### A container is unhealthy

Inspect it with `docker compose ps` and `docker compose logs planner api frontend`.

## Responsible use

Use modest request rates and follow AliExpress's applicable terms and policies. The application does not collect AliExpress credentials, automate purchases, or retain product data beyond its short-lived in-memory job and search caches.
