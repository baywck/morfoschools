export const MIN_CHAT_WIDTH = 300;
export const MAX_CHAT_WIDTH = 720;
export const DEFAULT_CHAT_WIDTH = 360;
export const CHAT_WIDTH_STORAGE_KEY = "morfoschools:ai-chat-width";

/**
 * Constrain the AI chat panel width so it stays usable and never swallows the
 * viewport.
 *
 * The upper bound is the smaller of MAX_CHAT_WIDTH and 60% of the window. On a
 * narrow window that percentage can itself land below MIN_CHAT_WIDTH, so the
 * ceiling is floored at the minimum — otherwise the clamp would invert and
 * force the panel *below* its usable width.
 */
export function clampChatWidth(px: number, viewportWidth: number): number {
  const ceiling = Math.max(
    MIN_CHAT_WIDTH,
    Math.min(MAX_CHAT_WIDTH, Math.round(viewportWidth * 0.6)),
  );
  const requested = Number.isFinite(px) ? Math.round(px) : DEFAULT_CHAT_WIDTH;
  return Math.min(Math.max(requested, MIN_CHAT_WIDTH), ceiling);
}
