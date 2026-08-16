from fastapi.testclient import TestClient

from app.aliexpress import AliExpressTrafficControl
from app.main import app
from app.models import Product


class StubAliExpress:
    base_url = "https://www.aliexpress.com"

    async def search(self, topic: str) -> list[Product]:
        return [
            Product(f"Popular {topic}", "https://example/1", None, 7.5, "USD", 4000, 4.8),
            Product(f"Costly {topic}", "https://example/2", None, 70, "USD", 5000, 4.9),
        ]

    async def probe(self) -> bool:
        return True

    async def close(self) -> None:
        pass

    def search_url(self, topic: str) -> str:
        return f"https://www.aliexpress.com/w/wholesale-{topic.replace(' ', '+')}.html"


def test_health_and_wishlist_flow() -> None:
    with TestClient(app) as client:
        app.state.aliexpress = StubAliExpress()
        assert client.get("/health").json() == {"status": "ok"}
        response = client.post("/wishlist", data={"topics": "charger, lamp", "items_per_topic": 1})
        assert response.status_code == 200
        assert "Popular charger" in response.text
        assert "Popular lamp" in response.text
        assert "Value" in response.text


def test_connectivity_endpoint() -> None:
    with TestClient(app) as client:
        app.state.aliexpress = StubAliExpress()
        response = client.get("/api/aliexpress/status")
        assert response.status_code == 200
        assert response.json()["connected"] is True


def test_traffic_control_error_links_to_official_search() -> None:
    class ControlledStub(StubAliExpress):
        async def search(self, topic: str) -> list[Product]:
            raise AliExpressTrafficControl("Interactive check required.")

    with TestClient(app) as client:
        app.state.aliexpress = ControlledStub()
        response = client.post("/wishlist", data={"topics": "camp stove"})
        assert response.status_code == 502
        assert "Interactive check required" in response.text
        assert "https://www.aliexpress.com/w/wholesale-camp+stove.html" in response.text
        assert "Open this search on AliExpress" in response.text
