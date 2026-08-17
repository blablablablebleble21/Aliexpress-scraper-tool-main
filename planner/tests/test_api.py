import json

import httpx
from fastapi.testclient import TestClient

from planner.app.main import create_app
from planner.app.service import PollinationsPlanner


def test_health_and_plan_endpoint() -> None:
    async def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json={"choices": [{"message": {"content": json.dumps({
            "plans": [{"topic": "cycling", "essentials": [{
                "name": "Helmet", "search_query": "cycling helmet", "reason": "Protects the rider.", "priority": 1
            }]}]
        })}}]})

    planner = PollinationsPlanner(api_key="key", transport=httpx.MockTransport(handler))
    with TestClient(create_app(planner)) as client:
        assert client.get("/healthz").json() == {"status": "ok"}
        response = client.post("/v1/plan", json={"topics": ["cycling"], "essentials_per_topic": 3})
        assert response.status_code == 200
        assert response.json()["plans"][0]["essentials"][0]["name"] == "Helmet"

