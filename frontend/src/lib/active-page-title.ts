"use client";

import { useSyncExternalStore } from "react";

/**
 * Publishes the title of the entity currently on screen so chrome outside the
 * page (the AI chat panel's scope badge) can name it.
 *
 * PageShell already receives that title on every detail page, so this reuses
 * it instead of re-fetching the entity just to render a label.
 *
 * The pathname is stored alongside it: during navigation the new route lands
 * before the new page's PageShell mounts, and without this check the badge
 * would briefly caption the new page with the previous entity's title.
 */
export type ActivePage = { title: string; pathname: string };

/**
 * A published title only describes the route it was published from. Returning
 * it for any other route is how the badge ends up captioning a new page with
 * the previous entity's name.
 */
export function titleForPath(active: ActivePage, pathname: string): string {
  return active.pathname === pathname ? active.title : "";
}

let current: ActivePage = { title: "", pathname: "" };
const listeners = new Set<() => void>();

export function setActivePageTitle(title: string, pathname: string) {
  const next = { title: title.trim(), pathname };
  if (next.title === current.title && next.pathname === current.pathname) return;
  current = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

const serverSnapshot: ActivePage = { title: "", pathname: "" };

/** Returns the active title only when it belongs to the current route. */
export function useActivePageTitle(pathname: string): string {
  const active = useSyncExternalStore(
    subscribe,
    () => current,
    () => serverSnapshot,
  );
  return titleForPath(active, pathname);
}
