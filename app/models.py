from __future__ import annotations

from dataclasses import dataclass, replace


@dataclass(frozen=True, slots=True)
class Product:
    title: str
    url: str
    image_url: str | None
    price: float
    currency: str
    sold_count: int = 0
    rating: float | None = None
    score: float = 0.0

    def with_score(self, score: float) -> "Product":
        return replace(self, score=round(score, 3))


@dataclass(frozen=True, slots=True)
class WishlistSection:
    topic: str
    products: list[Product]

