from __future__ import annotations

import asyncio
import os
import re
from contextlib import asynccontextmanager
from pathlib import Path

from fastapi import FastAPI, Form, Request
from fastapi.responses import HTMLResponse, JSONResponse
from fastapi.staticfiles import StaticFiles
from fastapi.templating import Jinja2Templates

from app.aliexpress import AliExpressClient, AliExpressError
from app.models import WishlistSection
from app.ranking import rank_products


ROOT = Path(__file__).resolve().parent.parent
MAX_TOPICS = int(os.getenv("MAX_TOPICS", "8"))


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.aliexpress = AliExpressClient(
        base_url=os.getenv("ALIEXPRESS_BASE_URL", "https://www.aliexpress.com"),
        timeout=float(os.getenv("REQUEST_TIMEOUT_SECONDS", "20")),
    )
    try:
        yield
    finally:
        await app.state.aliexpress.close()


app = FastAPI(title="AliExpress Essential Wishlist", version="1.0.0", lifespan=lifespan)
app.mount("/static", StaticFiles(directory=ROOT / "static"), name="static")
templates = Jinja2Templates(directory=ROOT / "templates")


def _topics(raw: str) -> list[str]:
    values = [" ".join(value.split()) for value in re.split(r"[,\n]+", raw)]
    unique = list(dict.fromkeys(value for value in values if value))
    return unique[:MAX_TOPICS]


@app.get("/", response_class=HTMLResponse)
async def index(request: Request) -> HTMLResponse:
    return templates.TemplateResponse(request, "index.html", {"sections": [], "topics": ""})


@app.post("/wishlist", response_class=HTMLResponse)
async def wishlist(
    request: Request,
    topics: str = Form(...),
    max_price: float | None = Form(default=None),
    items_per_topic: int = Form(default=3),
) -> HTMLResponse:
    selected_topics = _topics(topics)
    errors: list[dict[str, str | None]] = []
    if not selected_topics:
        errors.append({"message": "Enter at least one item or topic.", "search_url": None})
    if max_price is not None and max_price <= 0:
        errors.append({"message": "The maximum price must be greater than zero.", "search_url": None})
    items_per_topic = min(max(items_per_topic, 1), 5)

    sections: list[WishlistSection] = []
    if not errors:
        results = await asyncio.gather(
            *(request.app.state.aliexpress.search(topic) for topic in selected_topics),
            return_exceptions=True,
        )
        for topic, result in zip(selected_topics, results, strict=True):
            if isinstance(result, Exception):
                message = str(result) if isinstance(result, AliExpressError) else "Unexpected search error."
                errors.append(
                    {
                        "message": f"{topic}: {message}",
                        "search_url": request.app.state.aliexpress.search_url(topic),
                    }
                )
                continue
            ranked = rank_products(result, limit=items_per_topic, max_price=max_price)
            if ranked:
                sections.append(WishlistSection(topic=topic, products=ranked))
            else:
                errors.append(
                    {
                        "message": f"{topic}: no listings matched the price limit.",
                        "search_url": request.app.state.aliexpress.search_url(topic),
                    }
                )

    return templates.TemplateResponse(
        request,
        "index.html",
        {
            "sections": sections,
            "topics": topics,
            "max_price": max_price,
            "items_per_topic": items_per_topic,
            "errors": errors,
        },
        status_code=200 if sections or not errors else 502,
    )


@app.get("/health")
async def health() -> dict[str, str]:
    return {"status": "ok"}


@app.get("/api/aliexpress/status")
async def aliexpress_status(request: Request) -> JSONResponse:
    connected = await request.app.state.aliexpress.probe()
    return JSONResponse(
        {"connected": connected, "site": request.app.state.aliexpress.base_url},
        status_code=200 if connected else 503,
    )
