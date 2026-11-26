import { describe, expect, it } from "vitest";
import { titleForPath } from "./active-page-title";

const EXAM_A = "/app/exams/aaaa-1111/setup";
const EXAM_B = "/app/exams/bbbb-2222/setup";

describe("titleForPath", () => {
  it("returns the title for the route it was published from", () => {
    expect(titleForPath({ title: "Ulangan SPLTV", pathname: EXAM_A }, EXAM_A)).toBe(
      "Ulangan SPLTV",
    );
  });

  it("withholds a title published from a different route", () => {
    // The regression this guards: during navigation the URL updates before the
    // new page's PageShell mounts, so the badge would caption exam B with
    // exam A's title for a frame.
    expect(titleForPath({ title: "Ulangan SPLTV", pathname: EXAM_A }, EXAM_B)).toBe("");
  });

  it("returns empty before anything has been published", () => {
    expect(titleForPath({ title: "", pathname: "" }, EXAM_A)).toBe("");
  });
});
