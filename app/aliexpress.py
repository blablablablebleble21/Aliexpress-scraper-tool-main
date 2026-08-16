from __future__ import annotations

import html
import asyncio
import json
import re
import time
from collections.abc import Iterator
from typing import Any
from urllib.parse import quote_plus, urljoin

import httpx
from bs4 import BeautifulSoup, Tag

from app.models import Product


class AliExpressError(RuntimeError):
    """A public AliExpress page could not provide usable product data."""


class AliExpressTrafficControl(AliExpressError):
    """AliExpress asked the visitor to complete a consent or anti-bot check."""


_PRICE_RE = re.compile(
    r"(?P<symbol>US\s*\$|\$|₪|€|£)\s*(?P<amount>[\d,]+(?:\s*\.\s*\d+)?)",
    re.IGNORECASE,
)
_SOLD_RE = re.compile(
    r"([\d,.]+)\s*([KMB]?)\+?\s*(?:sold|orders?|נמכרו)", re.IGNORECASE
)
_RATING_RE = re.compile(r"(?<![\d.])([0-5]\.\d)(?!\d)", re.IGNORECASE)
_ITEM_URL_RE = re.compile(r"/item/(\d+)\.html")
_PRODUCT_ID_RE = re.compile(r"(?:productIds=|x_object_id(?::|%3A))(\d+)", re.IGNORECASE)
_CURRENCY_CODES = {"$": "USD", "US$": "USD", "₪": "ILS", "€": "EUR", "£": "GBP"}


def _is_traffic_control(page: str) -> bool:
    lowered = page.lower()
    return "_____tmd_____/punish" in lowered or "captcha" in lowered


def _number(value: str) -> float:
    return float(value.replace(",", "").replace(" ", ""))


def _compact_number(number: str, suffix: str = "") -> int:
    multiplier = {"": 1, "K": 1_000, "M": 1_000_000, "B": 1_000_000_000}
    return int(_number(number) * multiplier.get(suffix.upper(), 1))


def _image_url(tag: Tag) -> str | None:
    image = tag.find("img")
    if not isinstance(image, Tag):
        return None
    source = image.get("src") or image.get("data-src") or image.get("data-lazy-src")
    if not isinstance(source, str) or not source.strip():
        return None
    return "https:" + source if source.startswith("//") else source


def _title(tag: Tag) -> str:
    candidates = [tag.get("title"), tag.get("aria-label")]
    titled = tag.find(attrs={"title": True})
    if isinstance(titled, Tag):
        candidates.append(titled.get("title"))
    image = tag.find("img")
    if isinstance(image, Tag):
        candidates.append(image.get("alt"))
    for candidate in candidates:
        if isinstance(candidate, str) and len(candidate.strip()) > 3:
            return " ".join(candidate.split())
    return " ".join(tag.get_text(" ", strip=True).split())


def parse_search_html(page: str, base_url: str = "https://www.aliexpress.com") -> list[Product]:
    """Extract public listing-card data without executing page JavaScript."""
    soup = BeautifulSoup(page, "html.parser")
    products: list[Product] = []
    seen: set[str] = set()

    for anchor in soup.find_all("a", href=True):
        if not isinstance(anchor, Tag):
            continue
        href = anchor.get("href")
        if not isinstance(href, str):
            continue
        match = _ITEM_URL_RE.search(href) or _PRODUCT_ID_RE.search(href)
        is_search_card = "search-card-item" in (anchor.get("class") or [])
        if (not match and not is_search_card) or href in seen:
            continue
        card_text = " ".join(anchor.get_text(" ", strip=True).split())
        price_match = _PRICE_RE.search(card_text)
        title = _title(anchor)
        if not price_match or not title:
            continue
        sold_match = _SOLD_RE.search(card_text)
        # Remove currency amounts before looking for a decimal rating; otherwise
        # a price such as $4.25 could be mistaken for a 4.2-star score.
        rating_match = _RATING_RE.search(_PRICE_RE.sub("", card_text))
        symbol = "".join(price_match.group("symbol").upper().split())
        seen.add(href)
        products.append(
            Product(
                title=html.unescape(title)[:300],
                url=urljoin(base_url, href),
                image_url=_image_url(anchor),
                price=_number(price_match.group("amount")),
                currency=_CURRENCY_CODES.get(symbol, symbol),
                sold_count=(
                    _compact_number(sold_match.group(1), sold_match.group(2))
                    if sold_match
                    else 0
                ),
                rating=(float(rating_match.group(1)) if rating_match else None),
            )
        )

    if products:
        return products
    return _parse_embedded_json(soup, base_url)


def _walk(value: Any) -> Iterator[dict[str, Any]]:
    if isinstance(value, dict):
        yield value
        for child in value.values():
            yield from _walk(child)
    elif isinstance(value, list):
        for child in value:
            yield from _walk(child)


def _first(mapping: dict[str, Any], keys: tuple[str, ...]) -> Any:
    for key in keys:
        value = mapping.get(key)
        if value not in (None, ""):
            return value
    return None


def _parse_embedded_json(soup: BeautifulSoup, base_url: str) -> list[Product]:
    products: list[Product] = []
    seen: set[str] = set()
    for script in soup.find_all("script"):
        raw = script.string
        if not raw or not raw.lstrip().startswith(("{", "[")):
            continue
        try:
            payload = json.loads(raw)
        except json.JSONDecodeError:
            continue
        for node in _walk(payload):
            product_id = _first(node, ("productId", "itemId", "product_id", "item_id"))
            title = _first(node, ("title", "productTitle", "subject"))
            price = _first(node, ("price", "salePrice", "minPrice"))
            if isinstance(price, dict):
                price = _first(price, ("minPrice", "value", "formattedPrice"))
            price_match = re.search(r"[\d,.]+", str(price or ""))
            if not product_id or not title or not price_match or str(product_id) in seen:
                continue
            sold = str(_first(node, ("tradeDesc", "sold", "orders", "saleVolume")) or "")
            sold_match = re.search(r"([\d,.]+)\s*([KMB]?)", sold, re.IGNORECASE)
            rating = _first(node, ("starRating", "rating", "averageStar"))
            image = _first(node, ("imageUrl", "image", "productImage"))
            item_url = _first(node, ("productDetailUrl", "url", "productUrl"))
            item_url = str(item_url or f"/item/{product_id}.html")
            seen.add(str(product_id))
            products.append(
                Product(
                    title=str(title)[:300],
                    url=urljoin(base_url, item_url),
                    image_url=str(image) if image else None,
                    price=_number(price_match.group()),
                    currency="USD",
                    sold_count=(
                        _compact_number(sold_match.group(1), sold_match.group(2))
                        if sold_match
                        else 0
                    ),
                    rating=float(rating) if rating is not None else None,
                )
            )
    return products


class AliExpressClient:
    def __init__(self, *, base_url: str, timeout: float = 20.0) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout
        self.headers = {
            "Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
            "Accept-Language": "en-US,en;q=0.8",
            "User-Agent": (
                "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 "
                "(KHTML, like Gecko) Chrome/124.0 Safari/537.36"
            ),
        }
        self._lock = asyncio.Lock()
        self._last_request = 0.0
        self._cache: dict[str, tuple[float, list[Product]]] = {}
        self._primed = False
        self._client = httpx.AsyncClient(
            headers=self.headers,
            follow_redirects=True,
            timeout=self.timeout,
        )

    async def close(self) -> None:
        await self._client.aclose()

    async def _get(self, url: str) -> httpx.Response:
        async with self._lock:
            await asyncio.sleep(max(0.0, 1.0 - (time.monotonic() - self._last_request)))
            try:
                response = await self._client.get(url)
                response.raise_for_status()
                return response
            except httpx.HTTPError as exc:
                raise AliExpressError(f"AliExpress request failed: {exc}") from exc
            finally:
                self._last_request = time.monotonic()

    def search_url(self, topic: str) -> str:
        return f"{self.base_url}/w/wholesale-{quote_plus(topic)}.html"

    async def search(self, topic: str) -> list[Product]:
        cache_key = topic.casefold().strip()
        cached = self._cache.get(cache_key)
        if cached and time.monotonic() - cached[0] < 600:
            return cached[1]
        if not self._primed:
            landing = await self._get(self.base_url)
            if _is_traffic_control(landing.text):
                raise AliExpressTrafficControl(
                    "AliExpress is requesting an interactive traffic check from this network."
                )
            self._primed = True
        response = await self._get(self.search_url(topic))

        if _is_traffic_control(response.text):
            raise AliExpressTrafficControl(
                "AliExpress is requesting an interactive traffic check from this network."
            )

        products = parse_search_html(response.text, self.base_url)
        if not products:
            raise AliExpressError(
                "AliExpress returned no readable listings. The site may be requesting "
                "regional consent or a CAPTCHA; try again later or from another network."
            )
        if len(self._cache) >= 50:
            self._cache.pop(next(iter(self._cache)))
        self._cache[cache_key] = (time.monotonic(), products)
        return products

    async def probe(self) -> bool:
        try:
            response = await self._get(self.base_url)
            connected = response.status_code < 500 and not _is_traffic_control(response.text)
            if connected:
                self._primed = True
            return connected
        except AliExpressError:
            return False
