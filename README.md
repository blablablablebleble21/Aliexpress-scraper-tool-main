<div align="center">

# AliExpress Essential Wishlist

**Turn a shopping topic into a short, value-focused AliExpress wishlist.**

[![Python](https://img.shields.io/badge/Python-3.12-3776AB?logo=python&logoColor=white)](https://www.python.org/)
[![FastAPI](https://img.shields.io/badge/FastAPI-0.116-009688?logo=fastapi&logoColor=white)](https://fastapi.tiangolo.com/)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](https://docs.docker.com/compose/)

</div>

Enter products or topics such as `USB-C charger`, `camping stove`, or `desk organization`. The app reads public AliExpress search results, compares price and popularity signals, and returns a compact wishlist of promising options.

> [!IMPORTANT]
> Prices, shipping, availability, and listing details can change. Always verify the product on AliExpress before purchasing. This project does not place orders.

## What it does

- Accepts up to eight comma- or line-separated shopping topics.
- Retrieves public product listings directly from the AliExpress website.
- Extracts product title, image, price, currency, order count, rating, and link.
- Selects between one and five products for each topic.
- Supports an optional maximum listing price.
- Ranks products by popularity, rating, and relative affordability.
- Opens every result on AliExpress for final verification.
- Runs as a small, non-root Docker container with a built-in health check.

## Quick start

You need [Docker Desktop](https://www.docker.com/products/docker-desktop/) or Docker Engine with the Compose plugin.

```bash
docker compose up -d --build
```

Open **<http://localhost:8000>**, enter one or more topics, and select **Create wishlist**.

Check the service:

```bash
docker compose ps
```

View logs:

```bash
docker compose logs -f wishlist
```

Stop and remove the container:

```bash
docker compose down
```

### Use another port

PowerShell:

```powershell
$env:APP_PORT = 8080
docker compose up -d
```

macOS or Linux:

```bash
APP_PORT=8080 docker compose up -d
```

Then open <http://localhost:8080>.

## Using the wishlist builder

1. Enter specific products, categories, or shopping topics. Separate multiple entries with commas or new lines.
2. Optionally set a maximum price. The value uses the currency returned by AliExpress for the container's region.
3. Choose how many results to keep for each topic.
4. Select **Create wishlist**.
5. Review the score, price, order count, and original AliExpress listing before buying.

Example input:

```text
65W USB-C charger
compact travel umbrella
cable organizer
```

## How ranking works

Products are scored within each topic's current search results:

| Signal | Weight | Calculation |
|---|---:|---|
| Order popularity | 42% | Log-scaled against the most-ordered candidate |
| Customer rating | 18% | Rating normalized from 3–5 stars |
| Affordability | 40% | Lowest candidate price divided by product price |

The final score is:

```text
value score = 100 × (0.42 × popularity + 0.18 × rating + 0.40 × affordability)
```

Log-scaling prevents a single viral listing from overwhelming every other option, while the affordability component strongly penalizes large price increases. Products above the user's price limit are removed before scoring.

## How it connects to AliExpress

The server uses a persistent first-party web session and visits public AliExpress pages. Requests are serialized, spaced apart, and cached for ten minutes to avoid bursty traffic.

AliExpress can return a regional consent page or interactive traffic check. The app intentionally does not bypass these controls. When this happens, it displays a clear message and provides the exact official AliExpress search link so the check can be completed in a normal browser.

## Service endpoints

| Endpoint | Method | Purpose |
|---|---|---|
| `/` | `GET` | Wishlist form and results page |
| `/wishlist` | `POST` | Searches and ranks submitted topics |
| `/health` | `GET` | Local container health check |
| `/api/aliexpress/status` | `GET` | Tests whether the public AliExpress website is reachable |

## Configuration

The Compose file includes sensible defaults:

| Variable | Default | Description |
|---|---|---|
| `APP_PORT` | `8000` | Port exposed on the host |
| `ALIEXPRESS_BASE_URL` | `https://www.aliexpress.com` | Public AliExpress website base URL |
| `REQUEST_TIMEOUT_SECONDS` | `20` | Website request timeout |
| `MAX_TOPICS` | `8` | Maximum topics accepted per submission |

`APP_PORT` is read by Docker Compose. The other variables are passed to the application container in [`compose.yaml`](compose.yaml). The existing [`docker.yml`](docker.yml) remains available for commands that explicitly use `-f docker.yml`.

## Project structure

```text
.
├── app/
│   ├── aliexpress.py   # Website session and listing extraction
│   ├── main.py         # FastAPI routes and wishlist workflow
│   ├── models.py       # Product and wishlist data models
│   └── ranking.py      # Value-scoring algorithm
├── static/             # Application styling
├── templates/          # Server-rendered interface
├── tests/              # Parser, ranking, and web-flow tests
├── Dockerfile
├── compose.yaml
├── docker.yml              # Compatibility Compose file
└── requirements.txt
```

## Local development

### Windows PowerShell

```powershell
py -m venv .venv
.\.venv\Scripts\python -m pip install -r requirements-dev.txt
.\.venv\Scripts\python -m pytest -q
.\.venv\Scripts\python -m uvicorn app.main:app --reload
```

### macOS or Linux

```bash
python3 -m venv .venv
.venv/bin/python -m pip install -r requirements-dev.txt
.venv/bin/python -m pytest -q
.venv/bin/python -m uvicorn app.main:app --reload
```

The automated tests use representative saved markup and a stub website client. They do not send scraping requests to AliExpress during the test run.

## Troubleshooting

### Docker is installed but the container will not start

Make sure Docker Desktop or the Docker daemon is running, then inspect the logs:

```bash
docker compose logs wishlist
```

### Port 8000 is already in use

Set `APP_PORT` to another port as shown in [Use another port](#use-another-port).

### AliExpress asks for an interactive check

This is an AliExpress website control, not a container health failure. Use the official search link shown by the app, retry later, or run the app from a network where AliExpress permits public search access. The project does not attempt to evade CAPTCHAs or other website protections.

### The wishlist contains no items below the price limit

Increase or remove the maximum price. Remember that the input uses the listing currency returned for the container's region, which may not be USD.

## Responsible use

Use the tool at a modest rate and follow AliExpress's applicable terms and policies. The application reads public listing information, keeps only a short in-memory cache, does not collect account credentials, and does not automate purchases.
