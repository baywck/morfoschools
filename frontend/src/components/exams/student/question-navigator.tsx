"use client";

import { Flag } from "lucide-react";
import { cn } from "@/lib/cn";
import { normalizeEscapedHtml, RenderedContent } from "@/components/ui/rendered-content";

export interface NavigatorItem {
  questionId: string;
  number: number;
  answered: boolean;
  flagged: boolean;
}

/**
 * Peta soal. Satu-satunya cara siswa melihat sekaligus apa yang sudah
 * dijawab, apa yang ditandai untuk ditinjau, dan seberapa jauh lagi.
 */
export function QuestionNavigator({
  items,
  currentIndex,
  onJump,
  excerpts,
  className,
  tone = "dark",
}: {
  items: NavigatorItem[];
  currentIndex: number;
  onJump: (index: number) => void;
  excerpts?: string[];
  className?: string;
  tone?: "dark" | "light";
}) {
  const answered = items.filter((i) => i.answered).length;
  const flagged = items.filter((i) => i.flagged).length;

  const dark = tone === "dark";

  return (
    <div className={cn("flex min-h-0 flex-col border-t p-2.5", dark ? "border-white/15" : "border-[var(--border)]", className)}>
      {excerpts && (
        <div className={cn("mb-2 flex shrink-0 items-center justify-between border-b pl-2.5 pb-2.5", dark ? "border-white/10" : "border-[var(--border)]")}>
          <p className={cn("text-[10px] font-semibold", dark ? "text-white" : "text-[var(--foreground)]")}>{answered} dari {items.length} terjawab</p>
          <div className={cn("h-1.5 w-20 overflow-hidden rounded-full", dark ? "bg-white/10" : "bg-[var(--muted)]")}>
            <div className="h-full rounded-full bg-[var(--brand)] transition-[width] duration-300" style={{ width: `${items.length ? (answered / items.length) * 100 : 0}%` }} />
          </div>
        </div>
      )}
      <div className={cn("min-h-0 flex-1 overflow-y-auto", excerpts ? "space-y-1.5 pr-1" : "grid content-start grid-cols-5 gap-1.5 sm:grid-cols-8")}>
        {items.map((item, index) => {
          const current = index === currentIndex;
          return (
            <button
              key={item.questionId}
              type="button"
              onClick={() => onJump(index)}
              aria-label={`Soal ${item.number}${item.answered ? ", sudah dijawab" : ", belum dijawab"}${item.flagged ? ", ditandai" : ""}`}
              aria-current={current ? "true" : undefined}
              className={cn(
                "relative transition-all active:scale-[0.98]",
                excerpts
                  ? "group flex w-full items-center gap-3 rounded-xl px-2.5 py-2.5 text-left"
                  : "flex h-8 items-center justify-center rounded-lg text-[11px] font-semibold tabular-nums",
                current
                  ? dark
                    ? "border-[var(--brand)] bg-[var(--brand-soft)] text-black/75 shadow-none"
                    : "border-[var(--primary)] bg-[var(--primary)] text-[var(--primary-foreground)] shadow-sm"
                  : item.flagged
                    ? dark
                      ? "border border-[var(--warning)]/35 bg-[var(--warning)]/10 text-white hover:bg-[var(--warning)]/15"
                      : "border border-[var(--warning)]/30 bg-[var(--warning-soft)] text-[var(--foreground)] shadow-sm hover:border-[var(--warning)]/50"
                    : dark
                      ? "border border-transparent bg-black/10 text-white/75 hover:border-white/10 hover:bg-white/10 hover:text-white"
                      : "border border-transparent text-[var(--muted-foreground)] hover:bg-[var(--muted)] hover:text-[var(--foreground)]",
              )}
            >
              <span className={cn("flex shrink-0 items-center justify-center rounded-lg text-[11px] font-bold tabular-nums", excerpts ? "h-8 w-8" : "h-full w-full", current && "bg-[var(--brand)] text-white", item.answered && !current && "bg-[var(--brand)] text-white", !item.answered && !current && (dark ? "bg-white/10 text-white" : "bg-[var(--muted)]"))}>
                {item.number}
              </span>
              {excerpts && (
                <span className="min-w-0 flex-1">
                  {excerpts[index] ? (
                    <span className="block h-4 overflow-hidden text-[11px] font-semibold leading-4">
                      <RenderedContent
                        html={normalizeEscapedHtml(excerpts[index])}
                        className="line-clamp-1 text-[11px] leading-4 [&_p]:m-0 [&_p]:inline [&_.katex]:text-[1em] [&_.katex-display]:m-0 [&_.katex-display]:inline-block"
                      />
                    </span>
                  ) : (
                    <span className="block truncate text-[11px] font-semibold leading-tight">Soal {item.number}</span>
                  )}
                  <span className={cn("mt-1 flex items-center gap-1.5 text-[9px] font-medium", current ? (dark ? "text-black/75" : "text-[var(--brand-strong)]") : (dark ? "text-white/55" : "text-[var(--muted-foreground)]"))}>
                    <i className={cn("h-1.5 w-1.5 rounded-full", current ? "bg-[var(--brand)]" : item.answered ? "bg-[var(--success)]" : dark ? "bg-white/30" : "bg-[var(--border-strong)]")} />
                    {current ? "Soal aktif" : item.answered ? "Sudah dijawab" : "Belum dijawab"}
                  </span>
                </span>
              )}
              {item.flagged && (
                <span className={cn("flex h-6 w-6 shrink-0 items-center justify-center rounded-lg border shadow-sm", current && !dark ? "border-white/20 bg-white/15 text-white" : "border-[var(--warning)]/25 bg-[var(--warning-soft)] text-[var(--warning)]")} title="Ditandai untuk ditinjau">
                  <Flag size={11} fill="currentColor" strokeWidth={2.5} />
                </span>
              )}
            </button>
          );
        })}
      </div>

      <div className={cn("mt-2.5 flex shrink-0 flex-wrap gap-x-3 gap-y-1 border-t px-3 pt-2.5 text-[10px]", dark ? "border-white/10 text-[var(--shell-muted)]" : "border-[var(--border)] text-[var(--muted-foreground)]")}>
        <span className="inline-flex items-center gap-1"><i className="h-2.5 w-2.5 rounded bg-[var(--brand)]" /> Terjawab</span>
        <span className="inline-flex items-center gap-1"><i className={cn("h-2.5 w-2.5 rounded", dark ? "bg-white/10" : "bg-[var(--muted)]")} /> Kosong</span>
        {flagged > 0 && (
          <span className="inline-flex items-center gap-1.5 rounded-md bg-[var(--warning-soft)] px-1.5 py-0.5 font-semibold text-[var(--warning)]"><Flag size={9} fill="currentColor" /> Ditinjau {flagged}</span>
        )}
      </div>
    </div>
  );
}
