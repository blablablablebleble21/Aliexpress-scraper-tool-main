from app.models import Product
from app.ranking import rank_products


def product(name: str, price: float, sold: int, rating: float) -> Product:
    return Product(name, f"https://example/{name}", None, price, "USD", sold, rating)


def test_ranking_balances_popularity_and_low_price() -> None:
    results = rank_products([
        product("expensive-popular", 50, 10_000, 4.9),
        product("value", 8, 7_000, 4.8),
        product("cheap-unproven", 2, 1, 3.2),
    ])
    assert results[0].title == "value"
    assert results[0].score > results[1].score


def test_ranking_respects_price_limit_and_count() -> None:
    results = rank_products([
        product("one", 5, 100, 4.5),
        product("two", 10, 200, 4.6),
        product("too-much", 30, 1_000, 4.9),
    ], limit=1, max_price=15)
    assert len(results) == 1
    assert results[0].price <= 15

