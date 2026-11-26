"use client";

import { use, useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import {
  getMyExamLobby,
  startExamAttempt,
  type ExamAttempt,
  type ExamPolicy,
} from "@/lib/modules-api";
import { PageShell } from "@/components/layout/page-shell";
import { Skeleton } from "@/components/ui/skeleton";
import { useToast } from "@/components/ui/toast";
import {
  AlertTriangle,
  Award,
  Ban,
  CheckCircle2,
  ClipboardList,
  Clock,
  Copy,
  FileQuestion,
  Lock,
  Maximize,
  PlayCircle,
  ShieldAlert,
  ShieldCheck,
  Target,
} from "lucide-react";
import { cn } from "@/lib/cn";

interface PageProps {
  params: Promise<{ examId: string }>;
}

export default function ExamLobbyPage({ params }: PageProps) {
  const { examId } = use(params);
  const router = useRouter();
  const { toast } = useToast();

  const [exam, setExam] = useState<ExamPolicy | null>(null);
  const [attempts, setAttempts] = useState<ExamAttempt[]>([]);
  const [loading, setLoading] = useState(true);
  const [starting, setStarting] = useState(false);
  const [preflight, setPreflight] = useState({
    ready: false,
    stable: false,
    rules: false,
  });

  const load = useCallback(async () => {
    const res = await getMyExamLobby(examId);
    setLoading(false);
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal memuat ujian",
        description: res.error.message,
      });
      return;
    }
    setExam(res.data!.exam);
    setAttempts(res.data!.attempts);
  }, [examId, toast]);

  useEffect(() => {
    void load();
  }, [load]);

  const live = attempts.find((a) => a.status === "in_progress");
  const attemptsUsed = attempts.length;
  const preflightReady =
    live ||
    (!exam?.proctoringEnabled
      ? preflight.ready
      : preflight.ready && preflight.stable && preflight.rules);
  const canStart =
    !!exam && (!!live || attemptsUsed < exam.maxAttempts) && preflightReady;

  async function start() {
    if (!exam) return;
    setStarting(true);
    // Fullscreen HARUS diminta di dalam gesture klik ini — browser menolak
    // permintaan yang datang setelah navigasi.
    if (exam.proctoringEnabled && exam.requireFullscreen) {
      await document.documentElement.requestFullscreen().catch(() => {});
    }
    const res = await startExamAttempt(examId);
    setStarting(false);
    if (res.error) {
      toast({
        tone: "error",
        title: "Tidak bisa memulai",
        description: res.error.message,
      });
      return;
    }
    router.push(
      `/app/ujian/${examId}/kerjakan?attempt=${res.data!.attempt.id}`,
    );
  }

  if (loading) {
    return (
      <PageShell title="Ujian" back={{ href: "/app/ujian" }}>
        <div className="mx-auto max-w-5xl space-y-5">
          <Skeleton className="h-64 w-full rounded-[1.35rem]" />
          <div className="grid gap-4 lg:grid-cols-[1.25fr_0.75fr]">
            <Skeleton className="h-72 w-full rounded-[1.2rem]" />
            <Skeleton className="h-72 w-full rounded-[1.2rem]" />
          </div>
        </div>
      </PageShell>
    );
  }
  if (!exam) {
    return (
      <PageShell title="Ujian" back={{ href: "/app/ujian" }}>
        <div className="mx-auto flex min-h-[320px] max-w-2xl flex-col items-center justify-center rounded-[1.35rem] border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
          <Lock size={28} className="text-[var(--muted-foreground)]" />
          <p className="mt-3 text-[15px] font-bold text-[var(--foreground)]">
            Ujian tidak tersedia
          </p>
          <p className="mt-2 text-[12px] leading-relaxed text-[var(--muted-foreground)]">
            Ujian tidak ditemukan atau belum terbuka untukmu.
          </p>
        </div>
      </PageShell>
    );
  }

  const rules = activeRules(exam);
  const attemptPct =
    exam.maxAttempts > 0
      ? Math.min(100, Math.round((attemptsUsed / exam.maxAttempts) * 100))
      : 0;

  return (
    <PageShell title={exam.title} back={{ href: "/app/ujian" }}>
      <div className="mx-auto max-w-5xl space-y-5">
        <section className="border-b border-[var(--border)] pb-5">
          <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
            <div className="max-w-2xl">
              <p className="text-[10px] font-bold uppercase tracking-[0.14em] text-[var(--muted-foreground)]">Persiapan ujian</p>
              <h2 className="mt-2 text-xl font-black tracking-tight text-[var(--foreground)] sm:text-2xl">{exam.title}</h2>
              <p className="mt-2 text-[12px] leading-relaxed text-[var(--muted-foreground)]">
                {exam.description || "Periksa informasi dan aturan sebelum memulai pengerjaan."}
              </p>
            </div>
            <div className="w-full sm:w-56">
              <div className="flex items-center justify-between text-[11px]">
                <span className="font-medium text-[var(--muted-foreground)]">Kesempatan digunakan</span>
                <b className="tabular-nums text-[var(--foreground)]">{attemptsUsed}/{exam.maxAttempts}</b>
              </div>
              <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-[var(--muted)]">
                <div className="h-full rounded-full bg-[var(--brand)]" style={{ width: `${attemptPct}%` }} />
              </div>
              <p className="mt-2 text-[10px] text-[var(--muted-foreground)]">
                {live ? "Pengerjaan aktif dapat dilanjutkan." : canStart ? "Siap dimulai setelah pemeriksaan." : "Kesempatan telah habis."}
              </p>
            </div>
          </div>
        </section>

        <div className="grid gap-5 lg:grid-cols-[1.15fr_0.85fr]">
          <div className="space-y-5">
            <section className="grid grid-cols-2 overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)] sm:grid-cols-4 sm:divide-x sm:divide-[var(--border)]">
              <Fact
                icon={<FileQuestion size={15} />}
                label="Soal"
                value={`${exam.questionCount}`}
                tone="brand"
              />
              <Fact
                icon={<Clock size={15} />}
                label="Waktu"
                value={
                  exam.durationMinutes
                    ? `${exam.durationMinutes} menit`
                    : "Bebas"
                }
                tone="warning"
              />
              <Fact
                icon={<Target size={15} />}
                label="Nilai lulus"
                value={`${exam.passingScore}`}
                tone="success"
              />
              <Fact
                icon={<ShieldCheck size={15} />}
                label="Proctor"
                value={exam.proctoringEnabled ? "Aktif" : "Nonaktif"}
                tone="info"
              />
            </section>

            {rules.length > 0 && (
              <section className="rounded-xl border border-[var(--border)] bg-[var(--card)] p-5">
                <div className="mb-4 flex items-start gap-3">
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--warning-soft)] text-[var(--warning)]">
                    <ShieldAlert size={19} />
                  </div>
                  <div>
                    <h2 className="text-[15px] font-bold text-[var(--foreground)]">
                      Aturan ujian aktif
                    </h2>
                    <p className="mt-1 text-[12px] leading-relaxed text-[var(--muted-foreground)]">
                      Ikuti aturan ini agar pengerjaan tidak terkunci.
                    </p>
                  </div>
                </div>
                <ul className="grid gap-2">
                  {rules.map((rule) => (
                    <li
                      key={rule.text}
                      className="flex items-start gap-2.5 border-t border-[var(--border)] px-1 py-3 text-[12px] leading-relaxed text-[var(--foreground)] first:border-0"
                    >
                      <span className="mt-px text-[var(--warning)]">
                        {rule.icon}
                      </span>
                      <span>{rule.text}</span>
                    </li>
                  ))}
                </ul>
                {exam.maxViolations > 0 && (
                  <p className="mt-2 border-l-2 border-[var(--warning)] pl-3 text-[11px] leading-relaxed text-[var(--muted-foreground)]">
                    Setelah{" "}
                    <b className="font-semibold text-[var(--foreground)]">
                      {exam.maxViolations} pelanggaran
                    </b>
                    , ujianmu terkunci dan waktu berhenti sampai guru pengawas
                    membuka kembali.
                  </p>
                )}
              </section>
            )}
          </div>

          <aside className="space-y-5">
            <section className="rounded-xl border border-[var(--border)] bg-[var(--card)] p-5">
              <div className="mb-3 flex items-center justify-between gap-3">
                <div>
                  <h2 className="text-[15px] font-bold text-[var(--foreground)]">
                    Mulai pengerjaan
                  </h2>
                  <p className="mt-1 text-[12px] text-[var(--muted-foreground)]">
                    Masuk ke ruang ujian saat kamu sudah siap.
                  </p>
                </div>
              </div>
              {!live && (
                <div className="mb-4 space-y-1 border-y border-[var(--border)] py-2">
                  <PreflightCheck
                    checked={preflight.ready}
                    onChange={() =>
                      setPreflight((value) => ({
                        ...value,
                        ready: !value.ready,
                      }))
                    }
                    label="Saya sudah siap mengerjakan tanpa bantuan orang lain."
                  />
                  {exam.proctoringEnabled && (
                    <>
                      <PreflightCheck
                        checked={preflight.stable}
                        onChange={() =>
                          setPreflight((value) => ({
                            ...value,
                            stable: !value.stable,
                          }))
                        }
                        label="Koneksi, baterai, dan perangkat sudah aman."
                      />
                      <PreflightCheck
                        checked={preflight.rules}
                        onChange={() =>
                          setPreflight((value) => ({
                            ...value,
                            rules: !value.rules,
                          }))
                        }
                        label="Saya paham aturan fullscreen/tab/copy-paste dan konsekuensi pelanggaran."
                      />
                    </>
                  )}
                </div>
              )}
              <button
                type="button"
                onClick={() => void start()}
                disabled={starting || !canStart}
                className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[var(--primary)] text-[13px] font-bold text-[var(--primary-foreground)] transition-all hover:opacity-90 active:scale-[0.97] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {starting ? (
                  <span className="h-4 w-4 animate-spin rounded-full border-2 border-current border-r-transparent" />
                ) : (
                  <PlayCircle size={18} />
                )}
                {live ? "Lanjutkan Ujian" : "Mulai Ujian"}
              </button>
              {!live && !preflightReady && attemptsUsed < exam.maxAttempts && (
                <p className="mt-3 text-center text-[11px] text-[var(--muted-foreground)]">
                  Centang checklist kesiapan dulu sebelum mulai.
                </p>
              )}
              {attemptsUsed >= exam.maxAttempts && !live && (
                <p className="mt-3 text-center text-[11px] text-[var(--muted-foreground)]">
                  Kesempatan mengerjakan ujian ini sudah habis.
                </p>
              )}
            </section>

            {attempts.length > 0 && (
              <section className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
                <div className="border-b border-[var(--border)] bg-[var(--accent)] px-4 py-3">
                  <h2 className="text-[13px] font-bold text-[var(--foreground)]">
                    Riwayat pengerjaan
                  </h2>
                  <p className="mt-0.5 text-[11px] text-[var(--muted-foreground)]">
                    Attempt dan hasil terakhir.
                  </p>
                </div>
                <div className="divide-y divide-[var(--border)]">
                  {attempts.map((a) => (
                    <AttemptRow key={a.id} attempt={a} exam={exam} />
                  ))}
                </div>
              </section>
            )}
          </aside>
        </div>
      </div>
    </PageShell>
  );
}

function PreflightCheck({
  checked,
  onChange,
  label,
}: {
  checked: boolean;
  onChange: () => void;
  label: string;
}) {
  return (
    <button
      type="button"
      onClick={onChange}
      className="flex w-full items-start gap-2 rounded-xl px-2 py-2 text-left transition-colors hover:bg-[var(--muted)]"
    >
      <span
        className={cn(
          "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-lg border",
          checked
            ? "border-[var(--success)] bg-[var(--success-soft)] text-[var(--success)]"
            : "border-[var(--border-strong)] bg-[var(--card)] text-transparent",
        )}
      >
        <CheckCircle2 size={13} />
      </span>
      <span className="text-[12px] font-medium leading-relaxed text-[var(--foreground)]">
        {label}
      </span>
    </button>
  );
}

function Fact({
  icon,
  label,
  value,
  tone,
}: {
  icon: React.ReactNode;
  label: string;
  value: string;
  tone: "brand" | "warning" | "success" | "info";
}) {
  const tones = {
    brand: "bg-[var(--brand-soft)] text-[var(--brand)]",
    warning: "bg-[var(--warning-soft)] text-[var(--warning)]",
    success: "bg-[var(--success-soft)] text-[var(--success)]",
    info: "bg-[var(--info-soft)] text-[var(--info)]",
  };
  return (
    <div className="flex min-h-20 items-center gap-3 px-4 py-3 max-sm:border-b max-sm:border-[var(--border)]">
      <span className={cn("flex h-8 w-8 shrink-0 items-center justify-center rounded-lg", tones[tone])}>{icon}</span>
      <span className="min-w-0">
        <span className="block text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">{label}</span>
        <span className="mt-0.5 block text-[13px] font-bold tabular-nums text-[var(--foreground)]">{value}</span>
      </span>
    </div>
  );
}

/** Hanya aturan yang benar-benar aktif yang ditampilkan — janji yang akurat. */
function activeRules(exam: ExamPolicy) {
  if (!exam.proctoringEnabled) return [];
  const rules: { icon: React.ReactNode; text: string }[] = [];
  if (exam.requireFullscreen) {
    rules.push({
      icon: <Maximize size={13} />,
      text: "Ujian berjalan dalam layar penuh. Keluar dari layar penuh dihitung sebagai pelanggaran.",
    });
  }
  if (exam.blockTabSwitch) {
    rules.push({
      icon: <AlertTriangle size={13} />,
      text: "Jangan berpindah tab atau aplikasi lain selama mengerjakan.",
    });
  }
  if (exam.blockCopyPaste) {
    rules.push({
      icon: <Copy size={13} />,
      text: "Menyalin dan menempel teks dinonaktifkan.",
    });
  }
  if (exam.maxViolations === 0) {
    rules.push({
      icon: <Ban size={13} />,
      text: "Pelanggaran dicatat dan dilaporkan ke guru, tetapi ujian tidak akan dihentikan.",
    });
  }
  return rules;
}

function AttemptRow({
  attempt,
  exam,
}: {
  attempt: ExamAttempt;
  exam: ExamPolicy;
}) {
  const showScore =
    exam.showResultImmediately &&
    attempt.status === "graded" &&
    attempt.score !== null;
  return (
    <div className="flex items-center gap-3 px-4 py-3">
      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-[var(--muted)] text-[11px] font-bold tabular-nums text-[var(--muted-foreground)]">
        {attempt.attemptNo}
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-[12px] font-semibold text-[var(--foreground)]">
          {attemptLabel(attempt)}
        </p>
        <p className="mt-0.5 text-[10px] text-[var(--muted-foreground)]">
          {new Date(attempt.startedAt).toLocaleString("id-ID", {
            dateStyle: "medium",
            timeStyle: "short",
          })}
          {attempt.violationCount > 0 &&
            ` · ${attempt.violationCount} pelanggaran`}
        </p>
      </div>
      {showScore && (
        <span
          className={cn(
            "inline-flex items-center gap-1 text-[14px] font-black tabular-nums",
            attempt.passed ? "text-[var(--success)]" : "text-[var(--danger)]",
          )}
        >
          <Award size={14} /> {Math.round(attempt.score!)}
        </span>
      )}
      {attempt.status === "graded" &&
        (attempt.passed ? (
          <CheckCircle2 size={16} className="text-[var(--success)]" />
        ) : (
          <span className="rounded-full bg-[var(--danger-soft)] px-2 py-1 text-[10px] font-bold text-[var(--danger)]">
            Belum lulus
          </span>
        ))}
      {attempt.frozenAt && <Lock size={15} className="text-[var(--danger)]" />}
    </div>
  );
}

function attemptLabel(attempt: ExamAttempt) {
  if (attempt.frozenAt) return "Terkunci — menunggu guru pengawas";
  switch (attempt.status) {
    case "in_progress":
      return "Sedang dikerjakan";
    case "submitted":
      return "Menunggu penilaian guru";
    case "graded":
      return attempt.autoSubmitted ? "Selesai (waktu habis)" : "Selesai";
    default:
      return attempt.status;
  }
}
