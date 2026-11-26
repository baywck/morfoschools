"use client";

import { useEffect, useState } from "react";
import { OctagonAlert } from "lucide-react";
import { cn } from "@/lib/cn";

/**
 * Hitung mundur yang berpatokan pada jam server. `clockOffsetMs` adalah
 * selisih (serverTime - jam browser) saat sesi dimuat, jadi jam perangkat
 * yang salah — atau sengaja dimundurkan — tidak menambah waktu ujian.
 * Nilai ini disegarkan setiap autosave.
 */
export function ExamTimer({
  deadlineAt,
  clockOffsetMs,
  paused,
  onExpire,
}: {
  deadlineAt: string | null;
  clockOffsetMs: number;
  paused: boolean;
  onExpire: () => void;
}) {
  const [remaining, setRemaining] = useState<number | null>(null);

  useEffect(() => {
    if (!deadlineAt) {
      setRemaining(null);
      return;
    }
    const deadline = new Date(deadlineAt).getTime();
    const tick = () => setRemaining(Math.max(0, deadline - (Date.now() + clockOffsetMs)));
    tick();
    if (paused) return;
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [deadlineAt, clockOffsetMs, paused]);

  // Habisnya waktu memicu submit sekali; server tetap penentu akhir, ini
  // hanya supaya siswa tidak menatap layar mati.
  useEffect(() => {
    if (remaining === 0 && !paused) onExpire();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [remaining === 0, paused]);

  if (remaining === null) {
    return (
      <span className="inline-flex px-1 text-[10px] font-bold uppercase tracking-[0.16em] text-[var(--muted-foreground)]">
        Tanpa batas waktu
      </span>
    );
  }

  const totalSeconds = Math.floor(remaining / 1000);
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  const urgent = totalSeconds <= 60;
  const warning = !urgent && totalSeconds <= 300;

  return (
    <span
      aria-live={urgent ? "assertive" : "off"}
      className={cn(
        "inline-flex items-center px-1 text-[24px] font-normal leading-none tabular-nums tracking-[0.08em] transition-colors [font-family:'Seven_Segment',ui-monospace,monospace] [font-variant-numeric:tabular-nums]",
        urgent
          ? "animate-pulse text-[var(--danger)]"
          : warning
            ? "animate-pulse text-[var(--warning)]"
            : "text-[var(--foreground)]",
        paused && "opacity-60",
      )}
      title={paused ? "Waktu dihentikan sementara" : undefined}
    >
      {(warning || urgent) && (
        <span className="mr-1 inline-flex h-[23px] w-[23px] mt-[-2px] shrink-0 items-center justify-center rounded-lg bg-black/40" aria-hidden="true">
          <OctagonAlert className="h-4 w-4" strokeWidth={2.5} />
        </span>
      )}
      {hours > 0 && `${String(hours).padStart(2, "0")}:`}
      {String(minutes).padStart(2, "0")}:{String(seconds).padStart(2, "0")}
    </span>
  );
}
