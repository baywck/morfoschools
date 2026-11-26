"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import {
  getAttemptSession,
  pollAttemptState,
  reportAttemptEvents,
  saveAttemptResponses,
  sendUnlockStatement,
  submitAttempt,
  type AttemptSession,
  type ExamAttempt,
  type PaperQuestion,
  type StudentResponse,
} from "@/lib/modules-api";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/lib/auth-provider";
import { RenderedContent } from "@/components/ui/rendered-content";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { ExamTimer } from "./exam-timer";
import { QuestionNavigator, type NavigatorItem } from "./question-navigator";
import { FrozenOverlay, ViolationOverlay } from "./attempt-overlays";
import { useProctorGuard } from "./use-proctor-guard";
import { AlertTriangle, Check, ChevronLeft, ChevronRight, Flag, LayoutGrid, LayoutList, ShieldAlert, X } from "lucide-react";
import { cn } from "@/lib/cn";

const AUTOSAVE_DEBOUNCE_MS = 3000;
const FROZEN_POLL_MS = 10000;

type AnswerMap = Record<string, StudentResponse>;

/** Satu soal beserta konteks stimulus yang menaunginya, sudah diratakan. */
interface FlatQuestion {
  question: PaperQuestion;
  sectionTitle: string;
  stimulusTitle?: string | null;
  stimulusBody?: string | null;
}

function emptyResponse(questionId: string): StudentResponse {
  return { questionId, answer: null, selectedOptionIds: [], flagged: false };
}

function isAnswered(r: StudentResponse | undefined) {
  if (!r) return false;
  return (r.answer !== null && r.answer.trim() !== "") || r.selectedOptionIds.length > 0;
}

export function ExamRunner({ attemptId }: { attemptId: string }) {
  const router = useRouter();
  const { toast } = useToast();
  const { session: authSession } = useAuth();

  const [session, setSession] = useState<AttemptSession | null>(null);
  const [attempt, setAttempt] = useState<ExamAttempt | null>(null);
  const [answers, setAnswers] = useState<AnswerMap>({});
  const [index, setIndex] = useState(0);
  const [clockOffsetMs, setClockOffsetMs] = useState(0);
  const [saveState, setSaveState] = useState<"idle" | "saving" | "saved" | "error">("idle");
  const [showViolation, setShowViolation] = useState(false);
  const [statementSent, setStatementSent] = useState(false);
  const [confirmSubmit, setConfirmSubmit] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [navOpen, setNavOpen] = useState(false);

  // Antrean tulis dipegang di ref supaya autosave selalu melihat jawaban
  // terbaru tanpa memicu render ulang setiap ketikan.
  const dirty = useRef<Set<string>>(new Set());
  const answersRef = useRef<AnswerMap>({});
  answersRef.current = answers;
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const submittedRef = useRef(false);

  const frozen = !!attempt?.frozenAt;
  const closed = !!attempt && attempt.status !== "in_progress";

  const flat: FlatQuestion[] = useMemo(() => {
    const out: FlatQuestion[] = [];
    for (const section of session?.paper.sections ?? []) {
      for (const group of section.groups) {
        for (const question of group.questions) {
          out.push({
            question,
            sectionTitle: section.title,
            stimulusTitle: group.stimulusTitle,
            stimulusBody: group.stimulusBody,
          });
        }
      }
    }
    return out;
  }, [session]);

  const applyAttempt = useCallback((next: ExamAttempt) => {
    setAttempt((prev) => {
      // Pembekuan baru memunculkan layar beku; pembukaan oleh pengawas
      // mengosongkan kembali status pernyataan untuk siklus berikutnya.
      if (prev?.frozenAt && !next.frozenAt) setStatementSent(false);
      return next;
    });
  }, []);

  const load = useCallback(async () => {
    const res = await getAttemptSession(attemptId);
    if (res.error) {
      toast({ tone: "error", title: "Gagal memuat ujian", description: res.error.message });
      router.replace("/app/ujian");
      return;
    }
    const data = res.data!;
    setSession(data);
    setAttempt(data.attempt);
    setStatementSent(!!data.attempt.unlockStatement);
    setClockOffsetMs(new Date(data.serverTime).getTime() - Date.now());
    const map: AnswerMap = {};
    for (const r of data.responses) map[r.questionId] = r;
    setAnswers(map);
  }, [attemptId, router, toast]);

  useEffect(() => {
    void load();
  }, [load]);

  // --- Autosave -----------------------------------------------------------

  const flush = useCallback(async () => {
    if (dirty.current.size === 0) return;
    const batch = [...dirty.current].map((id) => answersRef.current[id] ?? emptyResponse(id));
    dirty.current.clear();
    setSaveState("saving");
    const res = await saveAttemptResponses(attemptId, batch);
    if (res.error) {
      // Kembalikan ke antrean supaya percobaan berikutnya menyertakannya lagi.
      for (const r of batch) dirty.current.add(r.questionId);
      setSaveState("error");
      return;
    }
    setSaveState("saved");
    setClockOffsetMs(new Date(res.data!.serverTime).getTime() - Date.now());
    applyAttempt(res.data!.attempt);
  }, [attemptId, applyAttempt]);

  const scheduleSave = useCallback(() => {
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = setTimeout(() => void flush(), AUTOSAVE_DEBOUNCE_MS);
  }, [flush]);

  const setAnswer = useCallback(
    (questionId: string, patch: Partial<StudentResponse>) => {
      setAnswers((prev) => ({
        ...prev,
        [questionId]: { ...(prev[questionId] ?? emptyResponse(questionId)), ...patch },
      }));
      dirty.current.add(questionId);
      setSaveState("idle");
      scheduleSave();
    },
    [scheduleSave],
  );

  // Pindah soal selalu menyimpan lebih dulu: batas paling alami untuk
  // memastikan tidak ada jawaban yang menggantung di memori.
  const goTo = useCallback(
    (next: number) => {
      if (next < 0 || next >= flat.length) return;
      if (saveTimer.current) clearTimeout(saveTimer.current);
      void flush();
      setIndex(next);
      setNavOpen(false);
    },
    [flat.length, flush],
  );

  // Simpan sisa antrean saat tab ditutup. sendBeacon tidak dipakai karena
  // endpoint-nya butuh CSRF; keepalive pada fetch biasa sudah cukup di sini.
  useEffect(() => {
    const onHide = () => {
      if (dirty.current.size > 0) void flush();
    };
    document.addEventListener("visibilitychange", onHide);
    return () => document.removeEventListener("visibilitychange", onHide);
  }, [flush]);

  // --- Anti-cheat ---------------------------------------------------------

  const handleViolations = useCallback(
    async (events: { type: string; detail?: string }[]) => {
      const res = await reportAttemptEvents(attemptId, events);
      if (res.error) return;
      const next = res.data!.attempt;
      applyAttempt(next);
      // Layar beku menggantikan peringatan; jangan tumpuk keduanya.
      if (!next.frozenAt && next.status === "in_progress") setShowViolation(true);
    },
    [attemptId, applyAttempt],
  );

  const { requestFullscreen } = useProctorGuard({
    policy: session?.policy ?? null,
    active: !!session && !frozen && !closed,
    onViolations: handleViolations,
  });

  // Selama beku, tanyakan status ke server sampai pengawas membuka.
  useEffect(() => {
    if (!frozen) return;
    const id = setInterval(async () => {
      const res = await pollAttemptState(attemptId);
      if (!res.error) applyAttempt(res.data!.attempt);
    }, FROZEN_POLL_MS);
    return () => clearInterval(id);
  }, [frozen, attemptId, applyAttempt]);

  // --- Submit -------------------------------------------------------------

  const doSubmit = useCallback(
    async (auto: boolean) => {
      if (submittedRef.current) return;
      submittedRef.current = true;
      setSubmitting(true);
      if (saveTimer.current) clearTimeout(saveTimer.current);
      await flush();
      const res = await submitAttempt(attemptId, auto);
      setSubmitting(false);
      if (res.error) {
        submittedRef.current = false;
        toast({ tone: "error", title: "Gagal mengumpulkan", description: res.error.message });
        return;
      }
      if (document.fullscreenElement) await document.exitFullscreen().catch(() => {});
      toast({
        tone: "success",
        title: auto ? "Waktu habis — ujian dikumpulkan" : "Ujian dikumpulkan",
      });
      router.replace(`/app/ujian/${attempt?.examId ?? ""}`);
    },
    [attemptId, attempt?.examId, flush, router, toast],
  );

  if (!session || !attempt) {
    return (
      <div className="mx-auto max-w-3xl space-y-3 p-6">
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  const policy = session.policy;
  const current = flat[index];
  const navItems: NavigatorItem[] = flat.map((f) => ({
    questionId: f.question.id,
    number: f.question.number,
    answered: isAnswered(answers[f.question.id]),
    flagged: !!answers[f.question.id]?.flagged,
  }));
  const unanswered = navItems.filter((i) => !i.answered).length;
  const flaggedCount = navItems.filter((i) => i.flagged).length;
  const progress = flat.length ? ((index + 1) / flat.length) * 100 : 0;
  const tenant = authSession?.effectiveTenant;
  const fallbackLogo = "/light.webp";

  return (
    <div className="min-h-screen bg-[var(--shell)] px-3 py-3 sm:px-5 sm:py-5 lg:h-screen lg:overflow-hidden lg:px-8">
      <div className="mx-auto grid max-w-[1240px] items-start lg:h-full lg:min-h-0 lg:grid-cols-[minmax(0,1fr)_320px] lg:items-stretch bg-black rounded-[24px] shadow-[0_24px_80px_rgba(0,0,0,0.22)]">
        <section className="flex min-h-[calc(100vh-4.5rem)] flex-col overflow-hidden rounded-[24px] border border-white/10 bg-[var(--card)] shadow-[0_24px_80px_rgba(0,0,0,0.22)] sm:min-h-[calc(100vh-5.5rem)] lg:h-full lg:min-h-0">
          <header className="relative grid min-h-[76px] grid-cols-[1fr_auto_1fr] items-center gap-x-3 gap-y-2 px-5 py-3 sm:px-7">
            <div className="flex min-w-0 items-center gap-3">
              <span className="flex h-10 w-10 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-[var(--border)] bg-white p-1.5 shadow-sm">
                <img src={tenant?.logoUrl || fallbackLogo} alt={tenant?.name ? `Logo ${tenant.name}` : "Morfoschools"} className="h-full w-full object-contain [filter:none]" />
              </span>
              <div className="hidden min-w-0 sm:block">
                <p className="truncate text-[12px] font-bold text-[var(--foreground)]">{tenant?.name || "Morfoschools"}</p>
                <p className="truncate text-[10px] text-[var(--muted-foreground)]">{session.examTitle}</p>
              </div>
            </div>

            <div className="justify-self-center">
              <ExamTimer deadlineAt={attempt.deadlineAt} clockOffsetMs={clockOffsetMs} paused={frozen || closed} onExpire={() => void doSubmit(true)} />
            </div>

            <div className="flex min-w-0 items-center justify-end gap-2">
              {policy.proctoringEnabled && policy.maxViolations > 0 && attempt.violationCount > 0 && (
                <span className="hidden items-center gap-1 rounded-lg bg-[var(--warning-soft)] px-2 py-1 text-[11px] font-semibold text-[var(--warning)] sm:inline-flex" title="Pelanggaran tercatat">
                  <ShieldAlert size={12} /> {attempt.violationCount}/{policy.maxViolations}
                </span>
              )}
              <div className="flex min-w-0 items-center rounded-xl border border-[var(--border)] bg-[var(--background)] p-1 md:gap-2 md:py-1 md:pl-1 md:pr-2.5" title={authSession?.user.displayName}>
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--brand)] text-[11px] font-bold text-white">
                  {authSession?.user.displayName?.charAt(0) || "?"}
                </span>
                <span className="hidden min-w-0 text-left md:block">
                  <span className="block max-w-28 truncate text-[11px] font-bold leading-tight text-[var(--foreground)]">{authSession?.user.displayName || "Siswa"}</span>
                  <span className="mt-0.5 block max-w-28 truncate text-[9px] leading-tight text-[var(--muted-foreground)]">{session.className || "Kelas belum diatur"}</span>
                </span>
              </div>
            </div>

          </header>

          <div className="h-1 w-full bg-[var(--muted)]" aria-label={`Soal ${index + 1} dari ${flat.length}`}>
            <div className="h-full bg-[var(--brand)] transition-[width] duration-500" style={{ width: `${progress}%` }} />
          </div>

            <div className="col-span-3 min-w-0 text-center sm:hidden border-b border-[var(--border)] py-3 mt-0.5">
              <p className="truncate text-[12px] font-bold text-[var(--foreground)]">{tenant?.name || "Morfoschools"}</p>
              <p className="truncate text-[10px] text-[var(--muted-foreground)]">{session.examTitle}</p>
            </div>

          <main className="min-w-0 flex-1 overflow-y-auto p-5 sm:p-7 lg:p-9">
          {current && (
            <article>
              {current.stimulusBody && (
                <section className="mb-5 rounded-xl border border-[var(--border)] bg-[var(--accent)] p-4">
                  {current.stimulusTitle && (
                    <h2 className="mb-1.5 text-[12px] font-bold uppercase tracking-wide text-[var(--muted-foreground)]">
                      {current.stimulusTitle}
                    </h2>
                  )}
                  <RenderedContent html={current.stimulusBody} className="text-[13px] leading-relaxed" />
                </section>
              )}

              <div className="mb-3 flex items-start justify-between gap-3">
                <div className="flex items-baseline gap-2">
                  <span className="flex h-6 min-w-6 items-center justify-center rounded-lg bg-[var(--brand-soft)] px-1.5 text-[12px] font-bold tabular-nums text-[var(--brand)]">
                    {current.question.number}
                  </span>
                  <span className="text-[11px] text-[var(--muted-foreground)]">{current.question.points} poin</span>
                </div>
                <div className="flex items-center gap-2">
                  <SaveIndicator state={saveState} />
                  <button
                    type="button"
                    onClick={() => setAnswer(current.question.id, { flagged: !answers[current.question.id]?.flagged })}
                    className={cn(
                      "inline-flex h-7 items-center gap-1.5 rounded-lg border px-2 text-[11px] font-medium transition-colors",
                      answers[current.question.id]?.flagged
                        ? "border-[var(--warning)] bg-[var(--warning-soft)] text-[var(--warning)]"
                        : "border-[var(--border)] text-[var(--muted-foreground)] hover:bg-[var(--muted)]",
                    )}
                  >
                    <Flag size={12} fill={answers[current.question.id]?.flagged ? "currentColor" : "none"} />
                    {answers[current.question.id]?.flagged ? "Ditandai" : "Tandai"}
                  </button>
                </div>
              </div>

              <RenderedContent html={current.question.content} className="text-[14px] leading-relaxed" />

              <div className="mt-5">
                <AnswerInput
                  question={current.question}
                  value={answers[current.question.id] ?? emptyResponse(current.question.id)}
                  disabled={frozen || closed}
                  onChange={(patch) => setAnswer(current.question.id, patch)}
                />
              </div>

              <footer className="mt-8 flex items-center justify-between gap-2 border-t border-[var(--border)] pt-5">
                <button
                  type="button"
                  onClick={() => goTo(index - 1)}
                  disabled={index === 0}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[var(--border)] px-3 text-[12px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)] disabled:opacity-40"
                >
                  <ChevronLeft size={15} /> Sebelumnya
                </button>

                <button
                  type="button"
                  onClick={() => setNavOpen(true)}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[var(--border)] px-3 text-[12px] font-medium text-[var(--foreground)] lg:hidden"
                >
                  <LayoutList size={15} /> {navItems.filter((i) => i.answered).length}/{flat.length}
                </button>

                {index === flat.length - 1 ? (
                  <button
                    type="button"
                    onClick={() => setConfirmSubmit(true)}
                    className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] transition-all hover:opacity-90 active:scale-[0.97]"
                  >
                    <Check size={15} /> Selesai
                  </button>
                ) : (
                  <button
                    type="button"
                    onClick={() => goTo(index + 1)}
                    className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] transition-all hover:opacity-90 active:scale-[0.97]"
                  >
                    Berikutnya <ChevronRight size={15} />
                  </button>
                )}
              </footer>
            </article>
          )}
          </main>
        </section>

        <button
          type="button"
          onClick={() => setConfirmCancel(true)}
          className="inline-flex h-12 w-full items-center justify-center gap-1.5 rounded-b-[24px] border border-t-0 border-white/10 text-[11px] font-semibold text-[var(--shell-muted)] transition-all hover:bg-[var(--danger)]/10 hover:text-[var(--danger)] active:scale-[0.99] lg:hidden"
        >
          <X size={13} /> Batalkan ujian
        </button>

        <aside className="hidden min-h-0 w-full lg:flex lg:h-full lg:flex-col">
          <div className="flex min-h-0 w-full flex-1 flex-col">
            <div className="flex h-[76px] shrink-0 items-center justify-between gap-3 px-3 text-white">
              <div className="min-w-0">
                <p className="text-[9px] font-bold uppercase tracking-[0.16em] text-[var(--shell-muted)]">Navigasi ujian</p>
                <div className="mt-1 flex items-center gap-2">
                  <h2 className="text-[14px] font-bold tracking-tight">Daftar soal</h2>
                  <span className="rounded-full bg-white/10 px-2 py-0.5 text-[9px] font-semibold tabular-nums text-white">{index + 1}/{flat.length}</span>
                </div>
              </div>
              <button type="button" onClick={() => setConfirmSubmit(true)} disabled={submitting} className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-xl border border-[var(--brand)] bg-[var(--brand)] px-3.5 text-[11px] font-bold text-white shadow-[0_6px_18px_var(--field-ring)] ring-1 ring-white/15 transition-all hover:bg-[var(--brand-strong)] hover:border-[var(--brand-strong)] active:scale-[0.97] disabled:cursor-not-allowed disabled:opacity-50">
                {submitting ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-white border-r-transparent" /> : <Check size={13} strokeWidth={2.5} />} Kumpulkan
              </button>
            </div>
            <div className="min-h-0 w-full flex-1">
              <QuestionNavigator
                items={navItems}
                currentIndex={index}
                onJump={goTo}
                excerpts={flat.map((item) => item.question.content)}
                className="h-full"
              />
            </div>
            <button type="button" onClick={() => setConfirmCancel(true)} className="inline-flex h-10 shrink-0 items-center justify-center gap-1.5 rounded-b-[25px] border border-white/10 text-[11px] font-semibold text-[var(--shell-muted)] transition-all hover:border-[var(--danger)]/40 hover:bg-[var(--danger)]/10 hover:text-[var(--danger)] active:scale-[0.98]">
              <X size={13} /> Batalkan ujian
            </button>
          </div>
        </aside>
      </div>

      {navOpen && (
        <div className="fixed inset-0 z-40 flex items-end bg-black/40 lg:hidden" onClick={() => setNavOpen(false)}>
          <div className="flex max-h-[82vh] w-full flex-col rounded-t-2xl bg-black px-0 py-3 text-white shadow-[0_-24px_80px_rgba(0,0,0,0.28)]" onClick={(e) => e.stopPropagation()}>
            <div className="mb-2 flex shrink-0 items-center justify-between px-4 pt-1.5">
              <div>
                <p className="text-[10px] font-bold uppercase tracking-[0.14em] text-[var(--shell-muted)]">Navigasi ujian</p>
                <h2 className="text-[14px] font-bold text-white">Daftar soal</h2>
              </div>
              <button type="button" onClick={() => setNavOpen(false)} aria-label="Tutup peta soal" className="rounded-lg p-1 text-[var(--shell-muted)] transition-colors hover:bg-white/10 hover:text-white">
                <X size={16} />
              </button>
            </div>
            <QuestionNavigator
              items={navItems}
              currentIndex={index}
              onJump={goTo}
              excerpts={flat.map((item) => item.question.content)}
              tone="dark"
              className="min-h-0 flex-1"
            />
          </div>
        </div>
      )}

      {frozen && (
        <FrozenOverlay
          violationCount={attempt.violationCount}
          statementSent={statementSent}
          onSendStatement={async (statement) => {
            const res = await sendUnlockStatement(attemptId, statement);
            if (res.error) {
              toast({ tone: "error", title: "Gagal mengirim", description: res.error.message });
              return;
            }
            setStatementSent(true);
          }}
        />
      )}

      {showViolation && !frozen && (
        <ViolationOverlay
          violationCount={attempt.violationCount}
          maxViolations={policy.maxViolations}
          needsFullscreen={policy.requireFullscreen && !document.fullscreenElement}
          onResume={() => {
            setShowViolation(false);
            if (policy.requireFullscreen) void requestFullscreen();
          }}
        />
      )}

      <ConfirmDialog
        open={confirmCancel}
        title="Batalkan ujian?"
        description="Jawaban yang sudah tersimpan tetap tercatat, tetapi kamu akan keluar dari mode ujian. Kamu dapat melanjutkan lagi selama waktu ujian masih tersedia."
        confirmLabel="Ya, batalkan"
        destructive
        onConfirm={() => router.replace(`/app/ujian/${attempt.examId}`)}
        onCancel={() => setConfirmCancel(false)}
      />

      <ConfirmDialog
        open={confirmSubmit}
        title="Kumpulkan ujian?"
        description={
          unanswered > 0
            ? `Masih ada ${unanswered} soal belum dijawab${flaggedCount > 0 ? ` dan ${flaggedCount} soal ditandai untuk ditinjau` : ""}. Setelah dikumpulkan kamu tidak bisa mengubah jawaban lagi.`
            : "Semua soal sudah dijawab. Setelah dikumpulkan kamu tidak bisa mengubah jawaban lagi."
        }
        confirmLabel="Kumpulkan"
        loading={submitting}
        onConfirm={() => void doSubmit(false)}
        onCancel={() => setConfirmSubmit(false)}
      />
    </div>
  );
}

function SaveIndicator({ state }: { state: "idle" | "saving" | "saved" | "error" }) {
  if (state === "idle") return null;
  if (state === "error") {
    return (
      <span className="inline-flex items-center gap-1 rounded-lg bg-[var(--danger-soft)] px-2 py-1 text-[11px] font-medium text-[var(--danger)]" title="Akan dicoba lagi otomatis">
        <AlertTriangle size={12} /> <span className="hidden sm:inline">Gagal simpan</span>
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-1 text-[11px] text-[var(--muted-foreground)]">
      {state === "saving"
        ? <><span className="h-3 w-3 animate-spin rounded-full border-2 border-current border-r-transparent" /> <span className="hidden sm:inline">Menyimpan</span></>
        : <><Check size={12} className="text-[var(--success)]" /> <span className="hidden sm:inline">Tersimpan</span></>}
    </span>
  );
}

/** Bentuk input mengikuti tipe soal; correctCount > 1 berarti boleh pilih lebih dari satu. */
function AnswerInput({
  question,
  value,
  disabled,
  onChange,
}: {
  question: PaperQuestion;
  value: StudentResponse;
  disabled: boolean;
  onChange: (patch: Partial<StudentResponse>) => void;
}) {
  const options = question.options ?? [];

  if (options.length === 0) {
    const long = question.questionType === "essay";
    return (
      <textarea
        value={value.answer ?? ""}
        disabled={disabled}
        rows={long ? 10 : 3}
        placeholder={long ? "Tulis jawabanmu di sini…" : "Jawaban singkat"}
        onChange={(e) => onChange({ answer: e.target.value })}
        className="w-full resize-y rounded-xl border border-[var(--field-border)] bg-[var(--field-bg)] px-3 py-2.5 text-[13px] leading-relaxed text-[var(--foreground)] outline-none transition-colors focus:border-[var(--field-focus)] focus:ring-2 focus:ring-[var(--field-ring)] disabled:opacity-60"
      />
    );
  }

  const multi = question.correctCount > 1;
  const selected = new Set(value.selectedOptionIds);

  return (
    <div className="space-y-2.5">
      {multi && (
        <p className="text-[11px] font-medium text-[var(--muted-foreground)]">
          Pilih {question.correctCount} jawaban.
        </p>
      )}
      {options.map((option, i) => {
        const isSelected = selected.has(option.id);
        return (
          <button
            key={option.id}
            type="button"
            disabled={disabled}
            aria-pressed={isSelected}
            onClick={() => {
              if (multi) {
                const next = new Set(selected);
                if (next.has(option.id)) next.delete(option.id);
                else next.add(option.id);
                onChange({ selectedOptionIds: [...next] });
              } else {
                // Mengetuk pilihan yang sama membatalkannya — siswa harus bisa
                // mengosongkan jawaban relative flex h-7 w-7 shrink-0 items-center justify-center text-[11px] font-extrabold transition-all duration-200 rounded-lg bg-[var(--muted)] text-[var(--foreground)] group-hover:rotate-[-3deg] group-hover:bg-[var(--brand-soft)] group-hover:text-[var(--brand-strong)]yang terlanjur diketuk.
                onChange({ selectedOptionIds: isSelected ? [] : [option.id] });
              }
            }}
            className={cn(
              "cursor-pointer group relative flex w-full items-center gap-4 overflow-hidden rounded-lg border pl-3 pr-4 py-2.5 text-left transition-all duration-200 active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-60",
              "before:absolute before:inset-y-3 before:left-0 before:w-[3px] before:rounded-r-full before:transition-colors",
              isSelected
                ? "border-[var(--brand)] bg-[var(--card)] text-[var(--foreground)] "
                : "border-[var(--border)] bg-[var(--card)] before:bg-transparent hover:-translate-y-px hover:border-[var(--brand)]/50 hover:bg-[var(--accent)] hover:shadow-sm ",
            )}
          >
            <span
              className={cn(
                "relative flex h-7 w-7 shrink-0 items-center justify-center text-[11px] font-extrabold transition-all duration-200 rounded-lg",
                isSelected
                  ? "bg-[var(--brand)] text-white shadow-sm"
                  : "bg-[var(--muted)] text-[var(--foreground)] group-hover:bg-[var(--brand-soft)] group-hover:text-[var(--brand-strong)]",
              )}
            >
              {isSelected ? <Check size={15} strokeWidth={2.7} /> : String.fromCharCode(65 + i)}
            </span>
            <RenderedContent html={option.content} className={cn("min-w-0 flex-1 text-[13px] font-medium leading-relaxed", isSelected ? "text-[var(--foreground)]" : "text-[var(--foreground)]/90")} />
            <span className={cn("shrink-0 text-[10px] font-bold transition-all", isSelected ? "text-[var(--brand)] opacity-100" : "opacity-0")}>
              Dipilih
            </span>
          </button>
        );
      })}
    </div>
  );
}
