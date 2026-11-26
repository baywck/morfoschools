// Morfosis — AppShell (dark shell + floating content card + AI chat push)
"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { usePathname, useRouter } from "next/navigation";
import { GripVertical } from "lucide-react";
import { Sidebar, type NavItem } from "@/components/layout/sidebar";
import { Topbar } from "@/components/layout/topbar";
import { MobileNav } from "@/components/layout/mobile-nav";
import { AiChatPanel } from "@/components/layout/ai-chat-panel";
import { cn } from "@/lib/cn";
import {
  CHAT_WIDTH_STORAGE_KEY,
  DEFAULT_CHAT_WIDTH,
  MAX_CHAT_WIDTH,
  MIN_CHAT_WIDTH,
  clampChatWidth as clampToViewport,
} from "@/lib/chat-panel-width";
import { useAuth } from "@/lib/auth-provider";

type AppShellProps = {
  children: ReactNode;
  navigation: NavItem[];
  brand?: ReactNode;
};

const RESIZE_STEP = 24;
const CHAT_OPEN_STORAGE_KEY = "morfoschools:ai-chat-open";

const clampChatWidth = (px: number) => clampToViewport(px, window.innerWidth);

export function AppShell({ children, navigation, brand }: AppShellProps) {
  const [aiChatOpen, setAiChatOpen] = useState(false);
  // Width lives here rather than in AiChatPanel because the main area's right
  // padding has to track it too; both read the --ai-chat-width variable set
  // on the root below.
  const [chatWidth, setChatWidth] = useState(DEFAULT_CHAT_WIDTH);
  const [resizing, setResizing] = useState(false);
  const router = useRouter();
  const pathname = usePathname();
  const { session } = useAuth();
  const isStudent = session?.roles.includes("student") ?? false;
  const isStaffish =
    session?.roles.some((role) =>
      [
        "master_admin",
        "platform_admin",
        "school_admin",
        "academic_admin",
        "teacher",
        "staff",
      ].includes(role),
    ) ?? false;
  const studentOnly = isStudent && !isStaffish;
  // The lesson reader renders its own fixed 380px rail outside the card for
  // every role, so the space has to be reserved for every role too — gating
  // this on studentOnly left the rail overlapping the lesson for teachers and
  // admins previewing a course.
  const learningReaderOpen = /^\/app\/learn\/[^/]+$/.test(pathname);
  const examMode = /^\/app\/ujian\/[^/]+\/kerjakan$/.test(pathname);
  const aiAvailable = !studentOnly && !examMode;

  // Restore after mount, not in useState: localStorage is unavailable during
  // SSR and reading it in the initial render would desync hydration. Same
  // approach ThemeProvider uses for the stored theme.
  useEffect(() => {
    const saved = Number(localStorage.getItem(CHAT_WIDTH_STORAGE_KEY));
    if (Number.isFinite(saved) && saved > 0)
      setChatWidth(clampChatWidth(saved));
    if (aiAvailable && localStorage.getItem(CHAT_OPEN_STORAGE_KEY) === "1")
      setAiChatOpen(true);
  }, []);

  // Keep the panel open across reloads and any navigation that remounts the
  // shell — reopening it by hand on every page change is the annoyance here.
  const setChatOpen = useCallback((next: boolean) => {
    setAiChatOpen(next);
    localStorage.setItem(CHAT_OPEN_STORAGE_KEY, next ? "1" : "0");
  }, []);

  // A window that shrinks below the stored width would otherwise leave the
  // panel wider than the viewport allows.
  useEffect(() => {
    function reclamp() {
      setChatWidth((current) => clampChatWidth(current));
    }
    window.addEventListener("resize", reclamp);
    return () => window.removeEventListener("resize", reclamp);
  }, []);

  // Pointer capture keeps move events coming to the handle, but the browser
  // will still select text under the cursor without this.
  useEffect(() => {
    if (!resizing) return;
    const { body } = document;
    const previousUserSelect = body.style.userSelect;
    const previousCursor = body.style.cursor;
    body.style.userSelect = "none";
    body.style.cursor = "col-resize";
    return () => {
      body.style.userSelect = previousUserSelect;
      body.style.cursor = previousCursor;
    };
  }, [resizing]);

  const persistChatWidth = useCallback((width: number) => {
    localStorage.setItem(CHAT_WIDTH_STORAGE_KEY, String(width));
  }, []);

  const nudgeChatWidth = useCallback(
    (deltaPx: number) => {
      setChatWidth((current) => {
        const next = clampChatWidth(current + deltaPx);
        persistChatWidth(next);
        return next;
      });
    },
    [persistChatWidth],
  );

  // Listen for inline-magic 'open AI panel' requests from anywhere in
  // the app. Inline-magic actions on cards dispatch this event so the
  // sidebar opens (if closed) and the user sees the AI response land.
  useEffect(() => {
    function openPanel() {
      setChatOpen(true);
    }
    window.addEventListener("morfoschools:open-ai-panel", openPanel);
    return () =>
      window.removeEventListener("morfoschools:open-ai-panel", openPanel);
  }, [setChatOpen]);

  // Global listener: when any mutation happens (AI or manual), refresh server data.
  // Pages that fetch data client-side also listen to this event independently.
  useEffect(() => {
    function handleDataChanged() {
      router.refresh();
    }
    window.addEventListener("morfoschools:data-changed", handleDataChanged);
    return () =>
      window.removeEventListener(
        "morfoschools:data-changed",
        handleDataChanged,
      );
  }, [router]);

  if (examMode) {
    return <div className="h-screen overflow-y-auto bg-[var(--shell)]">{children}</div>;
  }

  return (
    <div
      className="h-screen overflow-hidden bg-[var(--shell)]"
      style={
        {
          "--ai-chat-width": `${chatWidth}px`,
          // How far the AI panel intrudes from the right edge right now.
          // Page-level fixed rails (the lesson reader) anchor to this so they
          // land beside the panel instead of underneath it.
          "--ai-panel-offset":
            aiAvailable && aiChatOpen ? `${chatWidth}px` : "0px",
        } as React.CSSProperties
      }
    >
      {/* Desktop sidebar */}
      <Sidebar navigation={navigation} brand={brand} />

      {/* Main area — shrinks when AI chat is open */}
      <div
        className={cn(
          "relative flex h-screen flex-col md:pl-[var(--sidebar-width)]",
          // The transition would make the layout lag a frame behind the pointer,
          // so it is dropped for the duration of a drag.
          !resizing && "transition-all duration-300",
          aiAvailable && aiChatOpen && "md:pr-[var(--ai-chat-width)]",
          // Two `pr-` utilities would collide rather than add up, so the
          // both-open case gets its own summed value.
          learningReaderOpen &&
            (aiAvailable && aiChatOpen
              ? "xl:pr-[calc(var(--ai-chat-width)+380px)]"
              : "xl:pr-[380px]"),
        )}
      >
        {/* Topbar — in dark shell */}
        <Topbar
          onToggleAiChat={
            aiAvailable ? () => setChatOpen(!aiChatOpen) : undefined
          }
          aiChatOpen={aiChatOpen}
        />

        {/* Content — floating white card */}
        <div className="flex-1 min-h-0 px-2 pb-[4.5rem] md:p-0 md:pb-2.5 md:pr-2.5">
          <div className="relative flex h-full flex-col bg-[var(--background)] rounded-2xl shadow-[0_-2px_20px_rgba(0,0,0,0.08)] md:rounded-xl md:border md:border-[var(--border)] md:shadow-[0_20px_60px_rgba(0,0,0,0.08)]">
            <main className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden rounded-[inherit]">
              {children}
            </main>
          </div>
        </div>
      </div>

      {/* Mobile bottom nav */}
      <MobileNav navigation={navigation} />

      {/* Resize handle — desktop only, since the panel is a full-screen
          overlay on mobile and has no edge to drag. */}
      {aiAvailable && aiChatOpen && (
        <div
          role="separator"
          aria-orientation="vertical"
          aria-label="Ubah lebar panel AI"
          aria-valuenow={chatWidth}
          aria-valuemin={MIN_CHAT_WIDTH}
          aria-valuemax={MAX_CHAT_WIDTH}
          tabIndex={0}
          onPointerDown={(e) => {
            e.preventDefault();
            e.currentTarget.setPointerCapture(e.pointerId);
            setResizing(true);
          }}
          onPointerMove={(e) => {
            if (!resizing) return;
            // Panel is right-anchored, so its width is the gap from the
            // pointer to the right edge of the window.
            setChatWidth(clampChatWidth(window.innerWidth - e.clientX));
          }}
          onPointerUp={(e) => {
            if (!resizing) return;
            e.currentTarget.releasePointerCapture(e.pointerId);
            setResizing(false);
            persistChatWidth(chatWidth);
          }}
          onKeyDown={(e) => {
            if (e.key === "ArrowLeft") {
              e.preventDefault();
              nudgeChatWidth(RESIZE_STEP);
            } else if (e.key === "ArrowRight") {
              e.preventDefault();
              nudgeChatWidth(-RESIZE_STEP);
            }
          }}
          title="Geser untuk mengubah lebar panel"
          // Sits on the white card's right edge, not on the panel boundary:
          // the content wrapper's md:pr-2.5 puts that edge 0.625rem further
          // left. Centring here straddles the card — half over the card, half
          // over the shell — and leaves the panel/shell seam visually
          // uninterrupted.
          style={{ right: "calc(var(--ai-chat-width) + 0.625rem)" }}
          className={cn(
            // w-4/-mr-2 centres the strip on that edge and keeps the whole
            // grip pill grabbable. No seam line: the chat panel is meant to
            // read as continuous with the shell background.
            "group fixed inset-y-0 z-[60] hidden w-4 -mr-2 cursor-col-resize touch-none md:block",
            "focus-visible:outline-none",
          )}
        >
          {/* Grip pill — now the only affordance, so it stays visible at rest
              and carries the hover/focus/drag feedback on its own. Borrows the
              card's own background/border tokens so it reads as edge chrome on
              the white half and still stands out against the shell half. */}
          <span
            aria-hidden="true"
            className={cn(
              "pointer-events-none absolute left-1/2 top-1/2 flex h-9 w-3.5 -translate-x-1/2 -translate-y-1/2",
              "items-center justify-center rounded-full border shadow-sm transition-colors",
              resizing
                ? "border-[var(--brand)] bg-[var(--brand)] text-white"
                : cn(
                    "border-[var(--border)] bg-[var(--background)] text-[var(--muted-foreground)]",
                    "group-hover:border-[var(--brand)] group-hover:text-[var(--brand)]",
                    "group-focus-visible:border-[var(--brand)] group-focus-visible:text-[var(--brand)]",
                  ),
            )}
          >
            <GripVertical className="h-3 w-3" strokeWidth={2.5} />
          </span>
        </div>
      )}

      {/* AI Chat Panel — fixed right, pushes content via padding */}
      {aiAvailable && (
        <AiChatPanel open={aiChatOpen} onClose={() => setChatOpen(false)} />
      )}
    </div>
  );
}
