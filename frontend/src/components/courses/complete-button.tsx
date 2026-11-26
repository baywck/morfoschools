"use client";

/**
 * CompleteButton — LearnDash-style completion gate for one lesson.
 *  - manual: button always visible
 *  - timer: countdown of minViewMinutes runs per lesson mount, then the
 *    button appears
 *  - video_end: hidden until the parent flips videoEnded (from the player's
 *    ENDED event); parents without ended-detection should pass mode "manual"
 * ponytail: gates are client-side only — the backend trusts the complete
 * call; server-side view tracking is the upgrade path.
 */

import { useEffect, useState } from "react";
import { CheckCircle2, Clock, PlayCircle } from "lucide-react";
import type { LessonCompletionMode } from "@/lib/modules-api";

interface CompleteButtonProps {
  mode: LessonCompletionMode;
  minViewMinutes: number | null;
  videoEnded: boolean;
  readDone?: boolean;
  completed: boolean;
  saving: boolean;
  onComplete: () => void;
  dark?: boolean;
}

export function CompleteButton({
  mode,
  minViewMinutes,
  videoEnded,
  readDone = false,
  completed,
  saving,
  onComplete,
  dark = false,
}: CompleteButtonProps) {
  const [secondsLeft, setSecondsLeft] = useState(() =>
    mode === "timer" ? Math.max(1, minViewMinutes ?? 1) * 60 : 0,
  );

  useEffect(() => {
    if (mode !== "timer" || completed) return;
    setSecondsLeft(Math.max(1, minViewMinutes ?? 1) * 60);
    const t = setInterval(
      () => setSecondsLeft((s) => (s <= 1 ? 0 : s - 1)),
      1000,
    );
    return () => clearInterval(t);
  }, [mode, minViewMinutes, completed]);

  if (completed) {
    return (
      <span className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--success-soft)] px-3 text-[12px] font-semibold text-[var(--success)]">
        <CheckCircle2 size={14} /> Selesai
      </span>
    );
  }

  if (mode === "timer" && secondsLeft > 0) {
    const m = Math.floor(secondsLeft / 60);
    const s = secondsLeft % 60;
    return (
      <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--muted)] px-3 py-1.5 text-[12px] font-medium text-[var(--muted-foreground)]">
        <Clock size={14} /> Tombol selesai muncul dalam {m}:
        {String(s).padStart(2, "0")}
      </span>
    );
  }

  if (mode === "video_end" && !videoEnded) {
    return (
      <div
        className={
          dark
            ? "flex min-h-8 items-center gap-2.5 text-[12px] text-white/60"
            : "flex min-h-8 items-center gap-2.5 text-[12px] text-[var(--muted-foreground)]"
        }
      >
        <span
          className={
            dark
              ? "flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-white/10 text-white"
              : "flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-[var(--brand-soft)] text-[var(--brand)]"
          }
        >
          <PlayCircle size={14} />
        </span>
        <div>
          <p
            className={
              dark
                ? "font-semibold text-white"
                : "font-semibold text-[var(--foreground)]"
            }
          >
            Selesaikan video untuk melanjutkan
          </p>
          <p className="text-[11px]">
            Progres lesson tercatat otomatis saat video berakhir.
          </p>
        </div>
      </div>
    );
  }

  if (mode === "read_through" && !readDone) {
    return (
      <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--muted)] px-3 py-1.5 text-[12px] font-medium text-[var(--muted-foreground)]">
        <Clock size={14} /> Baca dokumen sampai halaman terakhir untuk menandai
        selesai
      </span>
    );
  }

  return (
    <button
      type="button"
      disabled={saving}
      onClick={onComplete}
      className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 py-1.5 text-[12px] font-semibold text-[var(--primary-foreground)] shadow-sm transition-all hover:opacity-90 active:scale-[0.97] disabled:opacity-50"
    >
      {saving ? (
        <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" />
      ) : (
        <CheckCircle2 size={14} />
      )}
      Tandai selesai
    </button>
  );
}
