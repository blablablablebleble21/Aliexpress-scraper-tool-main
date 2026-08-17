from __future__ import annotations

import os

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from planner.app.models import PlanRequest, PlanResponse
from planner.app.service import PlannerError, PollinationsPlanner


def build_planner() -> PollinationsPlanner:
    return PollinationsPlanner(
        api_key=os.getenv("POLLINATIONS_API_KEY", ""),
        base_url=os.getenv("LLM_BASE_URL", "https://gen.pollinations.ai/v1"),
        model=os.getenv("LLM_MODEL", "mistral-small-3.2"),
        timeout=float(os.getenv("LLM_TIMEOUT_SECONDS", "30")),
        temperature=float(os.getenv("LLM_TEMPERATURE", "0.2")),
    )


def create_app(planner: PollinationsPlanner | None = None) -> FastAPI:
    app = FastAPI(title="Wishlist Topic Planner", version="2.0.0")
    app.state.planner = planner or build_planner()

    @app.exception_handler(PlannerError)
    async def planner_error_handler(_: Request, exc: PlannerError) -> JSONResponse:
        status = 503 if exc.code == "not_configured" else 502
        return JSONResponse(
            status_code=status,
            content={
                "detail": {
                    "code": exc.code,
                    "message": str(exc),
                    "retryable": exc.retryable,
                }
            },
        )

    @app.post("/v1/plan", response_model=PlanResponse)
    async def plan(request: PlanRequest) -> PlanResponse:
        return await app.state.planner.plan(request)

    @app.get("/healthz")
    async def health() -> dict[str, str]:
        return {"status": "ok"}

    @app.get("/readyz")
    async def ready() -> JSONResponse:
        configured = app.state.planner.configured
        return JSONResponse(
            {"ready": configured, "provider": "pollinations", "model": app.state.planner.model},
            status_code=200 if configured else 503,
        )

    return app


app = create_app()

