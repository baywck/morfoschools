import { describe, expect, it } from "vitest";
import {
  DEFAULT_CHAT_WIDTH,
  MAX_CHAT_WIDTH,
  MIN_CHAT_WIDTH,
  clampChatWidth,
} from "./chat-panel-width";

const WIDE = 1920;

describe("clampChatWidth", () => {
  it("keeps a comfortable width untouched", () => {
    expect(clampChatWidth(480, WIDE)).toBe(480);
  });

  it("holds the floor and the ceiling", () => {
    expect(clampChatWidth(50, WIDE)).toBe(MIN_CHAT_WIDTH);
    expect(clampChatWidth(5000, WIDE)).toBe(MAX_CHAT_WIDTH);
  });

  it("never lets the panel take more than 60% of the viewport", () => {
    // 60% of 1000 is 600, well under MAX, so the viewport rule is what binds.
    expect(clampChatWidth(700, 1000)).toBe(600);
  });

  it("still returns a usable width when 60% of the viewport is below the minimum", () => {
    // The regression this guards: 60% of 400 is 240, under MIN_CHAT_WIDTH. A
    // naive clamp would invert (min applied after max) and squeeze the panel
    // to 240px, narrower than it is ever allowed to be.
    expect(clampChatWidth(360, 400)).toBe(MIN_CHAT_WIDTH);
    expect(clampChatWidth(100, 400)).toBe(MIN_CHAT_WIDTH);
  });

  it("falls back to the default rather than propagating NaN", () => {
    // Guards a corrupt localStorage value reaching the CSS variable.
    expect(clampChatWidth(Number.NaN, WIDE)).toBe(DEFAULT_CHAT_WIDTH);
  });

  it("returns whole pixels", () => {
    expect(Number.isInteger(clampChatWidth(432.7, WIDE))).toBe(true);
  });
});
