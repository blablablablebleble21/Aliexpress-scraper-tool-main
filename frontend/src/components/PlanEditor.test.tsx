import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { PlanEditor } from "./PlanEditor";

describe("PlanEditor", () => {
  it("supports manual essentials fallback", () => {
    const submit = vi.fn().mockResolvedValue(undefined);
    render(<PlanEditor topics={["camping"]} plans={[]} manual busy={false} onSubmit={submit} />);
    expect(screen.getByText(/language model is unavailable/i)).toBeInTheDocument();
    fireEvent.change(screen.getByPlaceholderText("Essential item"), { target: { value: "Tent" } });
    fireEvent.change(screen.getByPlaceholderText("Generic product search"), { target: { value: "lightweight tent" } });
    fireEvent.click(screen.getByRole("button", { name: /approve and search/i }));
    expect(submit).toHaveBeenCalledOnce();
  });

  it("allows a generated search query to be reviewed and edited", () => {
    const submit = vi.fn().mockResolvedValue(undefined);
    render(<PlanEditor topics={["travel"]} plans={[{ topic: "travel", essentials: [{ id: "one", name: "Adapter", search_query: "travel adapter", reason: "Powers devices", priority: 1 }] }]} manual={false} busy={false} onSubmit={submit} />);
    fireEvent.change(screen.getByDisplayValue("travel adapter"), { target: { value: "universal travel adapter USB C" } });
    fireEvent.click(screen.getByRole("button", { name: /approve and search/i }));
    expect(submit.mock.calls[0][0][0].essentials[0].search_query).toBe("universal travel adapter USB C");
  });
});
