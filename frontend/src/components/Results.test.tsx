import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Results } from "./Results";

describe("Results", () => {
  it("renders grouped products and preserves partial failures", () => {
    render(<Results results={[
      {
        topic: "camping", essential: { id: "tent", name: "Tent", search_query: "tent", reason: "Shelter", priority: 1 },
        products: [{ title: "Value tent", url: "https://example.test/tent", image_url: null, price: 12, currency: "USD", sold_count: 2300, rating: 4.8, score: 91 }],
      },
      {
        topic: "camping", essential: { id: "lamp", name: "Lamp", search_query: "lamp", reason: "Light", priority: 2 },
        products: [], error: "AliExpress requested a traffic check", error_code: "external_action_required", search_url: "https://example.test/search",
      },
    ]} />);
    expect(screen.getByRole("heading", { name: "camping" })).toBeInTheDocument();
    expect(screen.getByText("Value tent")).toBeInTheDocument();
    expect(screen.getByText(/traffic check/i)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /open search/i })).toHaveAttribute("href", "https://example.test/search");
  });
});
