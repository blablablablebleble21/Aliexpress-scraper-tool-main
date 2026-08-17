import json

import httpx
import pytest

from planner.app.models import PlanRequest
from planner.app.service import PlannerError, PollinationsPlanner, build_prompt


def completion(content: str) -> httpx.Response:
    return httpx.Response(
        200,
        json={"choices": [{"message": {"content": content}}]},
    )


def test_prompt_explains_specific_and_broad_topics() -> None:
    prompt = build_prompt(PlanRequest(topics=["camping", "USB-C cable"], essentials_per_topic=4))
    assert "broad topic" in prompt
    assert "already-specific" in prompt
    assert "up to 4" in prompt


def test_valid_structured_plan() -> None:
    async def handler(request: httpx.Request) -> httpx.Response:
        assert request.headers["authorization"] == "Bearer test-key"
        return completion(json.dumps({
            "plans": [{
                "topic": "camping",
                "essentials": [{
                    "name": "Tent",
                    "search_query": "lightweight two person tent",
                    "reason": "Provides shelter.",
                    "priority": 1,
                }],
            }],
        }))

    planner = PollinationsPlanner(api_key="test-key", transport=httpx.MockTransport(handler))
    result = __import__("asyncio").run(planner.plan(PlanRequest(topics=["camping"])))
    assert result.plans[0].essentials[0].name == "Tent"


def test_invalid_output_is_retried_once() -> None:
    calls = 0

    async def handler(_: httpx.Request) -> httpx.Response:
        nonlocal calls
        calls += 1
        if calls == 1:
            return completion("not-json")
        return completion(json.dumps({
            "plans": [{
                "topic": "charger",
                "essentials": [{
                    "name": "Charger",
                    "search_query": "65W USB C charger",
                    "reason": "Charges devices.",
                    "priority": 1,
                }],
            }],
        }))

    planner = PollinationsPlanner(api_key="test-key", transport=httpx.MockTransport(handler))
    __import__("asyncio").run(planner.plan(PlanRequest(topics=["charger"])))
    assert calls == 2


def test_timeout_becomes_typed_error() -> None:
    async def handler(_: httpx.Request) -> httpx.Response:
        raise httpx.ReadTimeout("slow")

    planner = PollinationsPlanner(api_key="test-key", transport=httpx.MockTransport(handler))
    with pytest.raises(PlannerError, match="timed out"):
        __import__("asyncio").run(planner.plan(PlanRequest(topics=["travel"])))


def test_rate_limit_becomes_typed_error() -> None:
    async def handler(request: httpx.Request) -> httpx.Response:
        return httpx.Response(429, request=request)

    planner = PollinationsPlanner(api_key="test-key", transport=httpx.MockTransport(handler))
    with pytest.raises(PlannerError) as caught:
        __import__("asyncio").run(planner.plan(PlanRequest(topics=["travel"])))
    assert caught.value.code == "rate_limited"
    assert caught.value.retryable is True


def test_missing_key_is_not_retryable() -> None:
    planner = PollinationsPlanner(api_key="")
    with pytest.raises(PlannerError) as caught:
        __import__("asyncio").run(planner.plan(PlanRequest(topics=["travel"])))
    assert caught.value.code == "not_configured"
    assert caught.value.retryable is False
