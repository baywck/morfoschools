"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  monitorExamAttempts,
  unlockExamAttempt,
  type MonitorAttempt,
} from "@/lib/modules-api";
import { useToast } from "@/components/ui/toast";
import { Skeleton } from "@/components/ui/skeleton";
import { RightPullSheet } from "@/components/ui/right-pull-sheet";
import { TextareaField } from "@/components/ui/textarea-field";
import { GradingSheet } from "./grading-sheet";
import {
  CheckCircle2,
  Clock,
  Lock,
  PenLine,
  RefreshCw,
  ShieldAlert,
  Unlock,
  Users,
} from "lucide-react";
import { cn } from "@/lib/cn";

const POLL_MS = 15000;

/**
 * Layar pengawasan. Polling 15 detik, bukan websocket: satu ruang ujian
 * berisi puluhan siswa, bukan ribuan, dan guru butuh "cukup baru", bukan
 * real-time sungguhan.
 */
export function MonitorPanel({ examId, examTitle }: { examId: string; examTitle: string }) {
  const { toast } = useToast();
  const [rows, setRows] = useState<MonitorAttempt[] | null>(null);
  const [forbidden, setForbidden] = useState(false);
  const [unlockTarget, setUnlockTarget] = useState<MonitorAttempt | null>(null);
  const [note, setNote] = useState("");
  const [unlocking, setUnlocking] = useState(false);
  const [gradeTarget, setGradeTarget] = useState<MonitorAttempt | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const firstLoad = useRef(true);

  const load = useCallback(async () => {
    const res = await monitorExamAttempts(examId);
    if (res.error) {
      if (firstLoad.current) {
        setForbidden(true);
        setRows([]);
      }
      firstLoad.current = false;
      return;
    }
    firstLoad.current = false;
    setRows(res.data!.attempts);
  }, [examId]);

  useEffect(() => {
    void load();
    const id = setInterval(() => void load(), POLL_MS);
    return () => clearInterval(id);
  }, [load]);

  // Sisa waktu diperbarui tiap detik tanpa menunggu polling berikutnya.
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);

  const stats = useMemo(() => {
    const list = rows ?? [];
    return {
      live: list.filter((r) => r.status === "in_progress" && !r.frozenAt).length,
      frozen: list.filter((r) => r.frozenAt).length,
      needsGrading: list.filter((r) => r.status === "submitted").length,
      done: list.filter((r) => r.status === "graded").length,
    };
  }, [rows]);

  async function unlock() {
    if (!unlockTarget) return;
    setUnlocking(true);
    const res = await unlockExamAttempt(unlockTarget.attemptId, note);
    setUnlocking(false);
    if (res.error) {
      toast({ tone: "error", title: "Gagal membuka", description: res.error.message });
      return;
    }
    toast({ tone: "success", title: `Ujian ${unlockTarget.studentName} dibuka kembali` });
    setUnlockTarget(null);
    setNote("");
    void load();
  }

  if (rows === null) {
    return <div className="space-y-2">{[1, 2, 3].map((i) => <Skeleton key={i} className="h-14 w-full" />)}</div>;
  }
  if (forbidden) {
    return (
      <div className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
        <ShieldAlert size={22} className="mb-2 text-[var(--muted-foreground)]" />
        <p className="text-[12px] font-semibold text-[var(--foreground)]">Kamu bukan pengawas ujian ini</p>
        <p className="mt-1 text-[11px] text-[var(--muted-foreground)]">
          Minta pemilik ujian menugaskanmu di tab Pengawas.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        <Stat label="Sedang ujian" value={stats.live} tone="brand" icon={<Users size={13} />} />
        <Stat label="Terkunci" value={stats.frozen} tone="danger" icon={<Lock size={13} />} />
        <Stat label="Perlu dinilai" value={stats.needsGrading} tone="warning" icon={<PenLine size={13} />} />
        <Stat label="Selesai" value={stats.done} tone="success" icon={<CheckCircle2 size={13} />} />
      </div>

      <div className="flex items-center justify-between">
        <p className="text-[11px] text-[var(--muted-foreground)]">
          {rows.length} peserta · diperbarui otomatis tiap 15 detik
        </p>
        <button
          type="button"
          onClick={() => void load()}
          className="inline-flex h-7 items-center gap-1.5 rounded-lg border border-[var(--border)] px-2 text-[11px] font-medium text-[var(--muted-foreground)] transition-colors hover:bg-[var(--muted)]"
        >
          <RefreshCw size={12} /> Muat ulang
        </button>
      </div>

      {rows.length === 0 ? (
        <div className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
          <Users size={22} className="mb-2 text-[var(--muted-foreground)]" />
          <p className="text-[12px] font-semibold text-[var(--foreground)]">Belum ada siswa yang memulai</p>
          <p className="mt-1 text-[11px] text-[var(--muted-foreground)]">Peserta muncul di sini begitu mereka menekan Mulai Ujian.</p>
        </div>
      ) : (
        <div className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
          <div className="divide-y divide-[var(--border)]">
            {rows.map((row) => (
              <AttemptRow
                key={row.attemptId}
                row={row}
                now={now}
                onUnlock={() => { setUnlockTarget(row); setNote(""); }}
                onGrade={() => setGradeTarget(row)}
              />
            ))}
          </div>
        </div>
      )}

      <RightPullSheet
        open={!!unlockTarget}
        title={`Buka kunci — ${unlockTarget?.studentName ?? ""}`}
        onClose={() => setUnlockTarget(null)}
      >
        <div className="space-y-3">
          <div className="rounded-xl border border-[var(--border)] bg-[var(--accent)] p-3">
            <p className="text-[11px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">Penjelasan siswa</p>
            <p className="mt-1 whitespace-pre-wrap text-[12px] leading-relaxed text-[var(--foreground)]">
              {unlockTarget?.unlockStatement || <span className="italic text-[var(--muted-foreground)]">Belum menulis penjelasan.</span>}
            </p>
            <p className="mt-2 border-t border-[var(--border)] pt-2 text-[11px] text-[var(--muted-foreground)]">
              {unlockTarget?.violationCount} pelanggaran tercatat.
            </p>
          </div>

          <TextareaField
            label="Catatan pengawas (berita acara)"
            rows={3}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            helperText="Tersimpan permanen sebagai catatan integritas ujian ini."
          />

          <p className="text-[11px] leading-relaxed text-[var(--muted-foreground)]">
            Setelah dibuka, sisa waktu siswa kembali seperti saat terkunci — waktu selama menunggu tidak dihitung.
            Hitungan pelanggarannya juga direset.
          </p>

          <div className="flex justify-end">
            <button
              type="button"
              onClick={() => void unlock()}
              disabled={unlocking}
              className="inline-flex h-9 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] disabled:opacity-50"
            >
              {unlocking
                ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" />
                : <Unlock size={14} />}
              Buka kunci
            </button>
          </div>
        </div>
      </RightPullSheet>

      {gradeTarget && (
        <GradingSheet
          attemptId={gradeTarget.attemptId}
          examTitle={examTitle}
          onClose={() => setGradeTarget(null)}
          onGraded={() => { setGradeTarget(null); void load(); }}
        />
      )}
    </div>
  );
}

function Stat({ label, value, tone, icon }: { label: string; value: number; tone: "brand" | "danger" | "warning" | "success"; icon: React.ReactNode }) {
  const tones = {
    brand: "bg-[var(--brand-soft)] text-[var(--brand)]",
    danger: "bg-[var(--danger-soft)] text-[var(--danger)]",
    warning: "bg-[var(--warning-soft)] text-[var(--warning)]",
    success: "bg-[var(--success-soft)] text-[var(--success)]",
  };
  return (
    <div className="rounded-xl border border-[var(--border)] bg-[var(--card)] p-3">
      <p className={cn("inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] font-semibold", tones[tone])}>
        {icon} {label}
      </p>
      <p className="mt-1.5 text-[20px] font-bold leading-none tabular-nums text-[var(--foreground)]">{value}</p>
    </div>
  );
}

function AttemptRow({
  row,
  now,
  onUnlock,
  onGrade,
}: {
  row: MonitorAttempt;
  now: number;
  onUnlock: () => void;
  onGrade: () => void;
}) {
  const frozen = !!row.frozenAt;
  return (
    <div className={cn("flex flex-wrap items-center gap-3 px-3 py-2.5", frozen && "bg-[var(--danger-soft)]/30")}>
      <div className="min-w-0 flex-1">
        <p className="flex items-center gap-1.5 truncate text-[12px] font-semibold text-[var(--foreground)]">
          {frozen && <Lock size={12} className="shrink-0 text-[var(--danger)]" />}
          {row.studentName}
          {row.attemptNo > 1 && <span className="text-[10px] font-normal text-[var(--muted-foreground)]">percobaan {row.attemptNo}</span>}
        </p>
        <p className="truncate text-[10px] text-[var(--muted-foreground)]">
          {[row.className, `${row.answeredCount} soal terjawab`].filter(Boolean).join(" · ")}
        </p>
        {frozen && row.unlockStatement && (
          <p className="mt-0.5 line-clamp-1 text-[10px] italic text-[var(--danger)]">“{row.unlockStatement}”</p>
        )}
      </div>

      {row.violationCount > 0 && (
        <span className="inline-flex items-center gap-1 rounded-md bg-[var(--warning-soft)] px-1.5 py-0.5 text-[10px] font-semibold tabular-nums text-[var(--warning)]">
          <ShieldAlert size={10} /> {row.violationCount}
        </span>
      )}

      <StatusCell row={row} now={now} />

      {frozen ? (
        <button
          type="button"
          onClick={onUnlock}
          className="inline-flex h-7 shrink-0 items-center gap-1 rounded-lg bg-[var(--danger)] px-2.5 text-[11px] font-semibold text-white transition-opacity hover:opacity-90"
        >
          <Unlock size={12} /> Buka
        </button>
      ) : row.status !== "in_progress" ? (
        <button
          type="button"
          onClick={onGrade}
          className={cn(
            "inline-flex h-7 shrink-0 items-center gap-1 rounded-lg px-2.5 text-[11px] font-semibold transition-colors",
            row.pendingManualCount > 0
              ? "bg-[var(--primary)] text-[var(--primary-foreground)] hover:opacity-90"
              : "border border-[var(--border)] text-[var(--foreground)] hover:bg-[var(--muted)]",
          )}
        >
          <PenLine size={12} /> {row.pendingManualCount > 0 ? `Nilai (${row.pendingManualCount})` : "Lihat"}
        </button>
      ) : (
        <span className="w-[52px]" aria-hidden />
      )}
    </div>
  );
}

function StatusCell({ row, now }: { row: MonitorAttempt; now: number }) {
  if (row.frozenAt) {
    return <span className="shrink-0 text-[11px] font-semibold text-[var(--danger)]">Terkunci</span>;
  }
  if (row.status === "in_progress") {
    if (!row.deadlineAt) {
      return <span className="shrink-0 text-[11px] text-[var(--muted-foreground)]">Berjalan</span>;
    }
    const left = Math.max(0, new Date(row.deadlineAt).getTime() - now);
    const minutes = Math.floor(left / 60000);
    const seconds = Math.floor((left % 60000) / 1000);
    return (
      <span className={cn(
        "inline-flex shrink-0 items-center gap-1 text-[11px] font-semibold tabular-nums",
        left < 300000 ? "text-[var(--warning)]" : "text-[var(--muted-foreground)]",
      )}>
        <Clock size={11} /> {minutes}:{String(seconds).padStart(2, "0")}
      </span>
    );
  }
  if (row.status === "submitted") {
    return <span className="shrink-0 text-[11px] font-medium text-[var(--info)]">Perlu dinilai</span>;
  }
  return (
    <span className={cn("shrink-0 text-[12px] font-bold tabular-nums", row.passed ? "text-[var(--success)]" : "text-[var(--danger)]")}>
      {row.score !== null ? Math.round(row.score) : "—"}
    </span>
  );
}
