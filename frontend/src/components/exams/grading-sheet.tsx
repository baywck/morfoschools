"use client";

import { useEffect, useMemo, useState } from "react";
import {
  getAttemptForGrading,
  saveAttemptGrades,
  type ExamAttempt,
  type GradedAnswer,
} from "@/lib/modules-api";
import { useToast } from "@/components/ui/toast";
import { RightPullSheet } from "@/components/ui/right-pull-sheet";
import { RenderedContent } from "@/components/ui/rendered-content";
import { Skeleton } from "@/components/ui/skeleton";
import { TextareaField } from "@/components/ui/textarea-field";
import { Check, CircleSlash, Sparkles } from "lucide-react";
import { cn } from "@/lib/cn";

interface Draft {
  score: string;
  feedback: string;
}

/**
 * Koreksi esai. Soal yang sudah dinilai otomatis tetap ditampilkan (baca
 * saja) supaya guru melihat nilai utuh, bukan hanya potongan esainya.
 */
export function GradingSheet({
  attemptId,
  examTitle,
  onClose,
  onGraded,
}: {
  attemptId: string;
  examTitle: string;
  onClose: () => void;
  onGraded: () => void;
}) {
  const { toast } = useToast();
  const [answers, setAnswers] = useState<GradedAnswer[] | null>(null);
  const [attempt, setAttempt] = useState<ExamAttempt | null>(null);
  const [studentName, setStudentName] = useState("");
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    (async () => {
      const res = await getAttemptForGrading(attemptId);
      if (res.error) {
        toast({ tone: "error", title: "Gagal memuat jawaban", description: res.error.message });
        onClose();
        return;
      }
      setAnswers(res.data!.answers);
      setAttempt(res.data!.attempt);
      setStudentName(res.data!.studentName);
      const seed: Record<string, Draft> = {};
      for (const a of res.data!.answers) {
        if (a.autoGraded) continue;
        seed[a.questionId] = {
          score: a.score !== null ? String(a.score) : "",
          feedback: a.feedback ?? "",
        };
      }
      setDrafts(seed);
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [attemptId]);

  const manual = useMemo(() => (answers ?? []).filter((a) => !a.autoGraded), [answers]);
  const answeredManual = useMemo(
    () => manual.filter((a) => a.answer !== null && a.answer.trim() !== ""),
    [manual],
  );
  const ungraded = answeredManual.filter((a) => !drafts[a.questionId]?.score.trim()).length;

  const autoTotal = useMemo(
    () => (answers ?? []).filter((a) => a.autoGraded).reduce((sum, a) => sum + (a.score ?? 0), 0),
    [answers],
  );
  const manualTotal = useMemo(
    () => manual.reduce((sum, a) => sum + (Number(drafts[a.questionId]?.score) || 0), 0),
    [manual, drafts],
  );
  const totalPoints = useMemo(() => (answers ?? []).reduce((sum, a) => sum + a.points, 0), [answers]);
  const projected = totalPoints > 0
    ? ((autoTotal + manualTotal) / totalPoints) * (attempt?.maxScoreSnapshot ?? 100)
    : 0;

  async function save(finalize: boolean) {
    setSaving(true);
    const grades = Object.entries(drafts)
      .filter(([, d]) => d.score.trim() !== "")
      .map(([questionId, d]) => ({ questionId, score: Number(d.score), feedback: d.feedback }));
    const res = await saveAttemptGrades(attemptId, grades, finalize);
    setSaving(false);
    if (res.error) {
      toast({
        tone: "error",
        title: finalize ? "Gagal menuntaskan" : "Gagal menyimpan",
        description: Object.values(res.error.fields ?? {})[0] ?? res.error.message,
      });
      return;
    }
    if (finalize) {
      toast({ tone: "success", title: `Nilai ${studentName} dituntaskan` });
      onGraded();
      return;
    }
    toast({ tone: "success", title: "Nilai tersimpan" });
  }

  return (
    <RightPullSheet open title={`Koreksi — ${studentName || examTitle}`} onClose={onClose}>
      {answers === null ? (
        <div className="space-y-2">{[1, 2, 3].map((i) => <Skeleton key={i} className="h-24 w-full" />)}</div>
      ) : (
        <div className="space-y-4">
          <div className="flex items-center justify-between rounded-xl border border-[var(--border)] bg-[var(--accent)] px-3 py-2.5">
            <div>
              <p className="text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">Perkiraan nilai</p>
              <p className="text-[18px] font-bold tabular-nums text-[var(--foreground)]">
                {Math.round(projected)}
                <span className="text-[11px] font-medium text-[var(--muted-foreground)]"> / {attempt?.maxScoreSnapshot ?? 100}</span>
              </p>
            </div>
            <div className="text-right">
              <p className="text-[10px] text-[var(--muted-foreground)]">Otomatis {autoTotal} · Manual {manualTotal}</p>
              <p className="text-[10px] text-[var(--muted-foreground)]">Lulus di {attempt?.passingScoreSnapshot ?? 0}</p>
            </div>
          </div>

          {answers.map((a) => (
            <AnswerCard
              key={a.questionId}
              answer={a}
              draft={drafts[a.questionId]}
              onChange={(patch) =>
                setDrafts((prev) => ({
                  ...prev,
                  [a.questionId]: { ...(prev[a.questionId] ?? { score: "", feedback: "" }), ...patch },
                }))
              }
            />
          ))}

          <div className="sticky bottom-0 -mx-1 flex items-center gap-2 border-t border-[var(--border)] bg-[var(--background)] px-1 py-3">
            <button
              type="button"
              onClick={() => void save(false)}
              disabled={saving}
              className="h-9 flex-1 rounded-lg border border-[var(--border)] text-[12px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)] disabled:opacity-50"
            >
              Simpan draf
            </button>
            <button
              type="button"
              onClick={() => void save(true)}
              disabled={saving || ungraded > 0}
              title={ungraded > 0 ? `Masih ada ${ungraded} jawaban belum dinilai` : undefined}
              className="inline-flex h-9 flex-1 items-center justify-center gap-1.5 rounded-lg bg-[var(--primary)] text-[12px] font-semibold text-[var(--primary-foreground)] transition-all hover:opacity-90 disabled:opacity-50"
            >
              {saving
                ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" />
                : <Check size={14} />}
              Tuntaskan
            </button>
          </div>
          {ungraded > 0 && (
            <p className="-mt-2 text-center text-[11px] text-[var(--muted-foreground)]">
              {ungraded} jawaban esai belum diberi nilai.
            </p>
          )}
        </div>
      )}
    </RightPullSheet>
  );
}

function AnswerCard({
  answer,
  draft,
  onChange,
}: {
  answer: GradedAnswer;
  draft?: Draft;
  onChange: (patch: Partial<Draft>) => void;
}) {
  const blank = answer.answer === null || answer.answer.trim() === "";
  const auto = answer.autoGraded;

  return (
    <article className="rounded-xl border border-[var(--border)] bg-[var(--card)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">
          Soal {answer.sortOrder + 1} · {answer.points} poin
        </span>
        {auto && (
          <span className="inline-flex items-center gap-1 rounded-md bg-[var(--muted)] px-1.5 py-0.5 text-[10px] font-semibold text-[var(--muted-foreground)]">
            <Sparkles size={9} /> Otomatis {answer.score ?? 0}
          </span>
        )}
      </div>

      <RenderedContent html={answer.content} className="text-[12px] leading-relaxed" />

      <div className="mt-2.5 rounded-lg bg-[var(--accent)] p-2.5">
        <p className="mb-1 text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">Jawaban siswa</p>
        {blank ? (
          <p className="inline-flex items-center gap-1 text-[11px] italic text-[var(--muted-foreground)]">
            <CircleSlash size={11} /> Tidak dijawab
          </p>
        ) : (
          <p className="whitespace-pre-wrap text-[12px] leading-relaxed text-[var(--foreground)]">{answer.answer}</p>
        )}
      </div>

      {answer.rubric && answer.rubric !== "null" && (
        <details className="mt-2">
          <summary className="cursor-pointer text-[10px] font-medium text-[var(--muted-foreground)]">Rubrik penilaian</summary>
          <pre className="mt-1 overflow-x-auto rounded-lg bg-[var(--muted)] p-2 text-[10px] text-[var(--foreground)]">{answer.rubric}</pre>
        </details>
      )}

      {!auto && (
        <div className="mt-3 space-y-2 border-t border-[var(--border)] pt-3">
          <div className="flex items-center gap-2">
            <label className="text-[11px] font-medium text-[var(--foreground)]">Nilai</label>
            <input
              inputMode="decimal"
              value={draft?.score ?? ""}
              onChange={(e) => onChange({ score: e.target.value.replace(/[^\d.]/g, "") })}
              className={cn(
                "h-8 w-20 rounded-lg border bg-[var(--field-bg)] px-2 text-[12px] tabular-nums text-[var(--foreground)] outline-none transition-colors focus:ring-2 focus:ring-[var(--field-ring)]",
                Number(draft?.score) > answer.points
                  ? "border-[var(--danger)]"
                  : "border-[var(--field-border)] focus:border-[var(--field-focus)]",
              )}
            />
            <span className="text-[11px] text-[var(--muted-foreground)]">dari {answer.points}</span>
            {Number(draft?.score) > answer.points && (
              <span className="text-[10px] font-medium text-[var(--danger)]">Melebihi bobot soal</span>
            )}
          </div>
          <TextareaField
            label="Catatan untuk siswa (opsional)"
            rows={2}
            value={draft?.feedback ?? ""}
            onChange={(e) => onChange({ feedback: e.target.value })}
          />
        </div>
      )}
    </article>
  );
}
