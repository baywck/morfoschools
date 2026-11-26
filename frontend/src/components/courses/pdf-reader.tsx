"use client";

/**
 * PdfReader — in-portal PDF reader with read-through tracking. Renders pages
 * onto canvases in OUR scroll container (pdf.js), so unlike cross-origin
 * viewer iframes we can observe reading behaviour. A page counts as "read"
 * only after it has been visible for READ_SECONDS_PER_PAGE cumulative
 * seconds while the tab is focused — flick-scrolling to the bottom leaves
 * pages under the threshold, so rushing does not complete the lesson.
 * onComplete fires once when every page has been read.
 *
 * Memory: pages are laid out as fixed-height placeholders immediately, but
 * canvases render lazily near the viewport and are released again when
 * scrolled far away — peak memory stays at a handful of pages regardless of
 * document length.
 *
 * ponytail: fixed 4s/page heuristic, no per-lesson knob; make it configurable
 * on course_lessons when teachers actually ask for it.
 */

import { useEffect, useRef, useState } from "react";
import {
  BookOpenCheck,
  CheckCircle2,
  Minus,
  Plus,
  RotateCcw,
} from "lucide-react";
import { cn } from "@/lib/cn";

const READ_SECONDS_PER_PAGE = 4;
const MAX_PAGES = 500;
const RENDER_MARGIN = "900px 0px";

interface PdfReaderProps {
  /** Candidate URLs tried in order (auth proxy first, then direct). */
  sources: string[];
  onComplete: () => void;
  /** Called when no source could be rendered; parent should fall back. */
  onFallback: () => void;
  theater?: boolean;
}

export function PdfReader({
  sources,
  onComplete,
  onFallback,
  theater = false,
}: PdfReaderProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [status, setStatus] = useState<"loading" | "ready" | "error">(
    "loading",
  );
  const [numPages, setNumPages] = useState(0);
  const [readCount, setReadCount] = useState(0);
  const [zoom, setZoom] = useState(0.8);
  const dwellRef = useRef(new Map<number, number>());
  const readRef = useRef(new Set<number>());
  const doneRef = useRef(false);
  const onCompleteRef = useRef(onComplete);
  const onFallbackRef = useRef(onFallback);
  onCompleteRef.current = onComplete;
  onFallbackRef.current = onFallback;

  useEffect(() => {
    let cancelled = false;
    const cleanups: (() => void)[] = [];

    async function load() {
      const pdfjs = await import("pdfjs-dist");
      pdfjs.GlobalWorkerOptions.workerSrc = new URL(
        "pdfjs-dist/build/pdf.worker.min.mjs",
        import.meta.url,
      ).toString();

      let doc = null;
      for (const src of sources) {
        try {
          doc = await pdfjs.getDocument({ url: src, withCredentials: true })
            .promise;
          break;
        } catch {
          // try the next source
        }
      }
      if (cancelled) return;
      if (!doc) {
        setStatus("error");
        onFallbackRef.current();
        return;
      }
      const pdf = doc;

      const container = containerRef.current;
      if (!container) return;
      container.innerHTML = "";
      const total = Math.min(pdf.numPages, MAX_PAGES);
      setNumPages(total);

      const availableWidth = Math.max(320, container.clientWidth - 16);
      const width = Math.max(280, availableWidth * zoom);
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      const dwell = dwellRef.current;
      const read = readRef.current;
      setReadCount(read.size);
      const visible = new Set<number>();
      const wraps = new Map<number, HTMLDivElement>();
      const scales = new Map<number, number>();
      const rendered = new Map<number, HTMLCanvasElement>();
      const pending = new Set<number>();

      const dwellObserver = new IntersectionObserver(
        (entries) => {
          for (const e of entries) {
            const page = Number((e.target as HTMLElement).dataset.page);
            if (e.isIntersecting) visible.add(page);
            else visible.delete(page);
          }
        },
        // A tall page may never reach 35% visibility inside a desktop reader.
        // Any meaningful intersection enters the cumulative dwell tracker;
        // the 4-second gate still prevents flick-scroll completion.
        { root: container, threshold: 0.01 },
      );
      cleanups.push(() => dwellObserver.disconnect());

      // Serialize renders so fast scrolling can't fan out dozens of page
      // renders at once.
      let chain: Promise<void> = Promise.resolve();
      function queueRender(n: number) {
        if (rendered.has(n) || pending.has(n)) return;
        pending.add(n);
        chain = chain
          .then(async () => {
            if (cancelled || !pending.has(n)) return;
            const page = await pdf.getPage(n);
            if (cancelled || !pending.has(n)) return;
            const viewport = page.getViewport({ scale: scales.get(n) ?? 1 });
            const canvas = document.createElement("canvas");
            canvas.width = Math.floor(viewport.width * dpr);
            canvas.height = Math.floor(viewport.height * dpr);
            canvas.style.width = "100%";
            canvas.style.height = "100%";
            const ctx = canvas.getContext("2d")!;
            ctx.scale(dpr, dpr);
            await page.render({ canvasContext: ctx, viewport, canvas }).promise;
            if (cancelled || !pending.has(n)) return;
            const wrap = wraps.get(n);
            if (wrap) {
              wrap.replaceChildren(canvas);
              rendered.set(n, canvas);
            }
          })
          .catch(() => {})
          .finally(() => pending.delete(n));
      }
      function release(n: number) {
        pending.delete(n);
        const canvas = rendered.get(n);
        if (!canvas) return;
        canvas.width = 0; // frees the backing buffer immediately
        canvas.height = 0;
        canvas.remove();
        rendered.delete(n);
      }
      const renderObserver = new IntersectionObserver(
        (entries) => {
          for (const e of entries) {
            const page = Number((e.target as HTMLElement).dataset.page);
            if (e.isIntersecting) queueRender(page);
            else release(page);
          }
        },
        { root: container, rootMargin: RENDER_MARGIN },
      );
      cleanups.push(() => renderObserver.disconnect());

      // Metadata pass only: fixed-height placeholders so the scrollbar and
      // dwell tracking are correct from the start; pixels arrive lazily.
      for (let i = 1; i <= total; i++) {
        if (cancelled) return;
        const page = await pdf.getPage(i);
        const base = page.getViewport({ scale: 1 });
        const scale = width / base.width;
        scales.set(i, scale);
        const wrap = document.createElement("div");
        wrap.dataset.page = String(i);
        wrap.className = "mx-auto mb-2 bg-white shadow-sm";
        wrap.style.width = `${Math.floor(width)}px`;
        wrap.style.height = `${Math.floor(base.height * scale)}px`;
        container.appendChild(wrap);
        wraps.set(i, wrap);
        dwellObserver.observe(wrap);
        renderObserver.observe(wrap);
      }
      if (cancelled) return;
      setStatus("ready");

      const tick = setInterval(() => {
        if (document.visibilityState !== "visible") return;
        for (const p of visible) {
          const secs = (dwell.get(p) ?? 0) + 1;
          dwell.set(p, secs);
          if (secs >= READ_SECONDS_PER_PAGE && !read.has(p)) {
            read.add(p);
            setReadCount(read.size);
          }
        }
        if (read.size >= total && !doneRef.current) {
          doneRef.current = true;
          clearInterval(tick);
          onCompleteRef.current();
        }
      }, 1000);
      cleanups.push(() => clearInterval(tick));
    }

    void load();
    return () => {
      cancelled = true;
      for (const fn of cleanups) fn();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sources.join("|"), zoom]);

  if (status === "error") return null;
  const pct = numPages > 0 ? Math.round((readCount / numPages) * 100) : 0;
  const done = numPages > 0 && readCount >= numPages;

  return (
    <div
      className={cn(
        "overflow-hidden bg-[var(--card)]",
        theater
          ? "flex h-full flex-col"
          : "rounded-xl border border-[var(--border)]",
      )}
    >
      <div className="sticky top-0 z-20 flex min-h-11 shrink-0 items-center gap-2 bg-[var(--card)] px-3 py-1.5">
        {done ? (
          <CheckCircle2 size={14} className="shrink-0 text-[var(--success)]" />
        ) : (
          <BookOpenCheck
            size={14}
            className="shrink-0 text-[var(--muted-foreground)]"
          />
        )}
        <p className="min-w-0 flex-1 truncate text-[10px] font-medium text-[var(--foreground)] sm:text-[11px]">
          {status === "loading"
            ? "Memuat dokumen…"
            : done
              ? "Selesai dibaca"
              : `Terbaca ${readCount}/${numPages} halaman`}
        </p>
        <div className="flex shrink-0 items-center gap-0.5 rounded-lg bg-[var(--muted)] p-0.5">
          <button
            type="button"
            onClick={() =>
              setZoom((value) =>
                Math.max(0.5, Number((value - 0.1).toFixed(1))),
              )
            }
            disabled={zoom <= 0.5}
            title="Perkecil"
            className="flex h-7 w-7 items-center justify-center rounded-md text-[var(--muted-foreground)] hover:bg-[var(--card)] hover:text-[var(--foreground)] disabled:opacity-35"
          >
            <Minus size={13} />
          </button>
          <button
            type="button"
            onClick={() => setZoom(0.8)}
            title="Reset zoom"
            className="inline-flex h-7 min-w-10 items-center justify-center gap-1 rounded-md px-1 text-[10px] font-bold tabular-nums text-[var(--foreground)] hover:bg-[var(--card)] sm:min-w-12 sm:px-1.5"
          >
            <RotateCcw size={11} className="hidden sm:block" />{" "}
            {Math.round(zoom * 100)}%
          </button>
          <button
            type="button"
            onClick={() =>
              setZoom((value) =>
                Math.min(1.5, Number((value + 0.1).toFixed(1))),
              )
            }
            disabled={zoom >= 1.5}
            title="Perbesar"
            className="flex h-7 w-7 items-center justify-center rounded-md text-[var(--muted-foreground)] hover:bg-[var(--card)] hover:text-[var(--foreground)] disabled:opacity-35"
          >
            <Plus size={13} />
          </button>
        </div>
        <div
          className="absolute inset-x-0 bottom-0 h-px bg-[var(--border)]"
          aria-label={`Progres baca ${pct}%`}
        >
          <div
            className={cn(
              "h-full transition-[width] duration-500",
              done ? "bg-[var(--success)]" : "bg-[var(--foreground)]",
            )}
            style={{ width: `${pct}%` }}
          />
        </div>
      </div>
      <div
        ref={containerRef}
        className={cn(
          "overflow-auto bg-[var(--muted)] p-2",
          theater ? "min-h-0 flex-1" : "h-[70vh]",
        )}
      />
    </div>
  );
}
