from pathlib import Path

from app.aliexpress import _is_traffic_control, parse_search_html


def test_parses_public_listing_cards() -> None:
    page = (Path(__file__).parent / "fixtures" / "search.html").read_text()
    products = parse_search_html(page)
    assert len(products) == 2
    assert products[0].title == "Compact USB-C charger"
    assert products[0].price == 8.50
    assert products[0].sold_count == 2300
    assert products[0].rating == 4.8
    assert products[0].url == "https://www.aliexpress.com/item/1001.html"


def test_parses_current_localized_search_card() -> None:
    page = """
    <a class="search-card-item" href="https://www.aliexpress.com/ssr/deals?productIds=9001:77">
      <img src="//img.example/9001.jpg" alt="מטען מהיר">
      <div title="Fast GaN charger">Fast GaN charger</div>
      <span>₪ 3 . 3</span><span>4.9</span><span>5,000+ נמכרו</span>
    </a>
    """
    products = parse_search_html(page)
    assert len(products) == 1
    assert products[0].title == "Fast GaN charger"
    assert products[0].price == 3.3
    assert products[0].currency == "ILS"
    assert products[0].sold_count == 5000
    assert products[0].rating == 4.9


def test_detects_aliexpress_traffic_control_page() -> None:
    assert _is_traffic_control("<script>location='/_____tmd_____/punish'</script>")
    assert _is_traffic_control("Please complete the CAPTCHA")
    assert not _is_traffic_control("<main>ordinary product results</main>")
