import { describe, expect, it } from "vitest";
import { parseTopics } from "./topics";

describe("parseTopics", () => {
  it("splits, cleans, and deduplicates topics", () => {
    expect(parseTopics(" camping, USB-C charger\nCamping ")).toEqual(["camping", "USB-C charger"]);
  });
});

