import { describe, expect, it } from "vitest";
import { stripHtmlPreview } from "./rendered-content";

describe("stripHtmlPreview", () => {
  it("decodes named HTML entities instead of showing them literally", () => {
    // The exact case reported: the accordion header rendered raw entity
    // codes because stripHtmlPreview stripped tags but never decoded
    // entities — this is plain JSX text, so the browser never gets a
    // chance to decode them itself the way RenderedContent/RichEditor do.
    const html = "<p>Bentuk sederhana dari 2<sup>3</sup> x 2<sup>4</sup> adalah&hellip;</p>";
    expect(stripHtmlPreview(html)).toBe("Bentuk sederhana dari 2 3 x 2 4 adalah…");
  });

  it("decodes numeric entities, decimal and hex", () => {
    expect(stripHtmlPreview("<p>A&#8217;B&#x2192;C</p>")).toBe("A’B→C");
  });

  it("leaves an unrecognized/malformed entity as literal text rather than guessing", () => {
    // "&frac;" alone (no numeric suffix) is not a real HTML5 entity — a
    // browser's parser leaves it untouched too (ambiguous ampersand rule).
    expect(stripHtmlPreview("<p>&frac;(A)/(B)</p>")).toBe("&frac;(A)/(B)");
  });

  it("still truncates long previews after decoding", () => {
    const html = `<p>${"x".repeat(200)}&hellip;</p>`;
    const result = stripHtmlPreview(html, 20);
    expect(result.length).toBe(20);
    expect(result.endsWith("…")).toBe(true);
  });

  it("passes plain (non-HTML) text through unchanged", () => {
    expect(stripHtmlPreview("Soal tanpa markup")).toBe("Soal tanpa markup");
  });
});
