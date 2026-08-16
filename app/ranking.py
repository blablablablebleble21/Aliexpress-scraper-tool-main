from __future__ import annotations

import math

from app.models import Product


def rank_products(
    products: list[Product],
    *,
    limit: int = 3,
    max_price: float | None = None,
) -> list[Product]:
    """Favor proven demand and good ratings while strongly rewarding lower prices.

    The score is relative to the current AliExpress result set:
    42% order volume, 18% rating, and 40% affordability. Logarithmic order
    volume prevents a single viral listing from dominating every result.
    """
    candidates = [
        product
        for product in products
        if product.price > 0 and (max_price is None or product.price <= max_price)
    ]
    if not candidates:
        return []

    log_orders = [math.log1p(product.sold_count) for product in candidates]
    highest_orders = max(log_orders) or 1.0
    order_scores = [orders / highest_orders for orders in log_orders]
    rating_scores = [
        max(0.0, min(1.0, ((product.rating or 0.0) - 3.0) / 2.0))
        for product in candidates
    ]
    lowest_price = min(product.price for product in candidates)
    price_scores = [lowest_price / product.price for product in candidates]

    ranked = [
        product.with_score(
            100 * (0.42 * orders + 0.18 * rating + 0.40 * affordability)
        )
        for product, orders, rating, affordability in zip(
            candidates, order_scores, rating_scores, price_scores, strict=True
        )
    ]
    return sorted(
        ranked,
        key=lambda product: (-product.score, product.price, -product.sold_count),
    )[:limit]
