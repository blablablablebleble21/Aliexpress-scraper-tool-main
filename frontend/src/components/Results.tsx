import type { WishlistItem } from "../api/generated";

export function Results({ results }: { results: WishlistItem[] }) {
  if (!results.length) return null;
  const topics = [...new Set(results.map((item) => item.topic))];
  return <section className="results" aria-labelledby="results-heading">
    <div className="section-heading"><div><p className="eyebrow">RANKED PICKS</p><h2 id="results-heading">Your essentials wishlist</h2></div><span>{results.length} essentials</span></div>
    {topics.map((topic) => <div className="topic-group" key={topic}>
      <h3>{topic}</h3>
      {results.filter((item) => item.topic === topic).map((item) => <div className="essential-result" key={item.essential.id}>
        <div className="essential-title"><div><strong>{item.essential.name}</strong><p>{item.essential.reason}</p></div><span>Priority {item.essential.priority}</span></div>
        {item.error && <div className="result-error"><span>{item.error}</span>{item.search_url && <a href={item.search_url} target="_blank" rel="noreferrer">Open search ↗</a>}</div>}
        <div className="product-grid">
          {item.products.map((product) => <article className="product-card" key={product.url}>
            {product.image_url ? <img src={product.image_url} alt="" loading="lazy" referrerPolicy="no-referrer" /> : <div className="image-placeholder">No image</div>}
            <div className="product-body">
              <div className="price-row"><strong>{product.currency} {product.price.toFixed(2)}</strong><span>{product.sold_count.toLocaleString()} sold</span></div>
              <h4>{product.title}</h4>
              <div className="product-footer"><span>Value {Math.round(product.score)}/100</span><a href={product.url} target="_blank" rel="noreferrer">View product ↗</a></div>
            </div>
          </article>)}
        </div>
      </div>)}
    </div>)}
  </section>;
}

