from __future__ import annotations

import json
from typing import Any

import httpx
from pydantic import ValidationError

from planner.app.models import ModelPayload, PlanRequest, PlanResponse


class PlannerError(RuntimeError):
    def __init__(self, message: str, *, code: str = "provider_error", retryable: bool = True):
        super().__init__(message)
        self.code = code
        self.retryable = retryable


def build_prompt(request: PlanRequest) -> str:
    topics = json.dumps(request.topics, ensure_ascii=False)
    return f"""Create a practical shopping plan for these user topics: {topics}.

For a broad topic, return up to {request.essentials_per_topic} genuinely essential items needed for that activity or goal. For an already-specific product request, return exactly that product as one essential. Do not add luxury, decorative, duplicate, unsafe, or unrelated products.

For every essential provide:
- name: concise human label
- search_query: concise English AliExpress product search query with useful generic specifications, no brands unless the user supplied one
- reason: one short sentence explaining why it is essential
- priority: integer 1 (highest) through 5 (lowest)

Return JSON only with this shape:
{{"plans":[{{"topic":"original topic","essentials":[{{"name":"...","search_query":"...","reason":"...","priority":1}}]}}]}}
Preserve every original topic exactly and do not include additional top-level keys."""


def _strip_fence(content: str) -> str:
    text = content.strip()
    if text.startswith("```"):
        lines = text.splitlines()
        if lines and lines[0].startswith("```"):
            lines = lines[1:]
        if lines and lines[-1].strip() == "```":
            lines = lines[:-1]
        text = "\n".join(lines).strip()
    return text


class PollinationsPlanner:
    def __init__(
        self,
        *,
        api_key: str,
        base_url: str = "https://gen.pollinations.ai/v1",
        model: str = "mistral-small-3.2",
        timeout: float = 30.0,
        temperature: float = 0.2,
        transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        self.api_key = api_key.strip()
        self.base_url = base_url.rstrip("/")
        self.model = model
        self.timeout = timeout
        self.temperature = temperature
        self.transport = transport

    @property
    def configured(self) -> bool:
        return bool(self.api_key)

    async def plan(self, request: PlanRequest) -> PlanResponse:
        if not self.configured:
            raise PlannerError(
                "POLLINATIONS_API_KEY is not configured.",
                code="not_configured",
                retryable=False,
            )

        messages: list[dict[str, str]] = [
            {
                "role": "system",
                "content": "You are a careful shopping planner. Return strictly valid JSON.",
            },
            {"role": "user", "content": build_prompt(request)},
        ]
        last_error = "invalid structured output"
        for attempt in range(2):
            if attempt:
                messages.append(
                    {
                        "role": "user",
                        "content": (
                            "Your prior response was invalid. Return only JSON matching the exact "
                            f"requested schema. Validation error: {last_error}"
                        ),
                    }
                )
            content = await self._completion(messages)
            messages.append({"role": "assistant", "content": content})
            try:
                payload = ModelPayload.model_validate_json(_strip_fence(content))
                self._validate_coverage(request, payload)
                trimmed = [
                    plan.model_copy(
                        update={"essentials": plan.essentials[: request.essentials_per_topic]}
                    )
                    for plan in payload.plans
                ]
                return PlanResponse(plans=trimmed, model=self.model)
            except (ValidationError, ValueError) as exc:
                last_error = str(exc)[:500]
        raise PlannerError(
            "The language model returned invalid structured output twice.",
            code="invalid_model_output",
        )

    async def _completion(self, messages: list[dict[str, str]]) -> str:
        body: dict[str, Any] = {
            "model": self.model,
            "messages": messages,
            "temperature": self.temperature,
            "response_format": {"type": "json_object"},
        }
        try:
            async with httpx.AsyncClient(
                timeout=self.timeout,
                transport=self.transport,
            ) as client:
                response = await client.post(
                    f"{self.base_url}/chat/completions",
                    headers={"Authorization": f"Bearer {self.api_key}"},
                    json=body,
                )
                response.raise_for_status()
                data = response.json()
                return str(data["choices"][0]["message"]["content"])
        except httpx.TimeoutException as exc:
            raise PlannerError("The language-model request timed out.") from exc
        except httpx.HTTPStatusError as exc:
            status = exc.response.status_code
            if status == 429:
                raise PlannerError(
                    "The language-model provider rate limit was reached.",
                    code="rate_limited",
                ) from exc
            if status in {401, 403}:
                raise PlannerError(
                    "The language-model provider rejected the API credentials.",
                    code="authentication_failed",
                    retryable=False,
                ) from exc
            raise PlannerError(
                f"The language-model provider returned HTTP {status}."
            ) from exc
        except (httpx.HTTPError, KeyError, TypeError, ValueError) as exc:
            raise PlannerError(f"The language-model provider request failed: {exc}") from exc

    @staticmethod
    def _validate_coverage(request: PlanRequest, payload: ModelPayload) -> None:
        expected = request.topics
        actual = [plan.topic for plan in payload.plans]
        if actual != expected:
            raise ValueError("the response must preserve every topic in its original order")
