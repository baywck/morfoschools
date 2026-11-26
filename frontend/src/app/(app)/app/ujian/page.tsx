"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { useToast } from "@/components/ui/toast";
import { listMyExams, type MyExam } from "@/lib/modules-api";
import { PageShell } from "@/components/layout/page-shell";
import { Skeleton } from "@/components/ui/skeleton";
import {
  ArrowRight,
  Award,
  CheckCircle2,
  ClipboardCheck,
  Clock,
  FileQuestion,
  Lock,
  Loader2,
  PlayCircle,
  TimerReset,
} from "lucide-react";
import { cn } from "@/lib/cn";

export default function MyExamsPage() {
  const { toast } = useToast();
  const [exams, setExams] = useState<MyExam[] | null>(null);

  useEffect(() => {
    (async () => {
      const res = await listMyExams();
      if (res.error) {
        toast({ tone: "error", title: "Gagal memuat ujian", description: res.error.message });
        setExams([]);
        return;
      }
      setExams(res.data!.exams);
    })();
  }, [toast]);

  const stats = useMemo(() => {
    const list = exams ?? [];
    const completed = list.filter((exam) => exam.attemptStatus === "graded").length;
    const available = list.filter(
      (exam) => exam.unlocked && !exam.frozen && exam.attemptStatus !== "graded",
    ).length;
    return {
      completed,
      available,
      progress: list.length ? Math.round((completed / list.length) * 100) : 0,
    };
  }, [exams]);

  const headerStats = exams?.length ? (
    <div className="flex items-center gap-3 text-[10px] text-[var(--muted-foreground)]">
      <span><b className="font-black tabular-nums text-[var(--foreground)]">{exams.length}</b> ujian</span>
      <span className="h-3 w-px bg-[var(--border)]" />
      <span><b className="font-black tabular-nums text-[var(--foreground)]">{stats.available}</b> tersedia</span>
      <span className="h-3 w-px bg-[var(--border)]" />
      <span><b className="font-black tabular-nums text-[var(--foreground)]">{stats.progress}%</b> selesai</span>
    </div>
  ) : null;

  return (
    <PageShell
      title="Ujian"
      subtitle="Ujian dan hasil assessment-mu"
      actions={headerStats}
      headerProgress={exams?.length ? stats.progress : undefined}
    >
      {exams === null ? (
        <ExamSkeleton />
      ) : exams.length === 0 ? (
        <EmptyExams />
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {exams.map((exam) => <ExamCard key={exam.id} exam={exam} />)}
        </div>
      )}
    </PageShell>
  );
}

function ExamCard({ exam }: { exam: MyExam }) {
  const [opening, setOpening] = useState(false);
  const state = examState(exam);
  const locked = !exam.unlocked;
  const attemptsPct = exam.maxAttempts
    ? Math.min(100, Math.round((exam.attemptsUsed / exam.maxAttempts) * 100))
    : 0;
  const base = "group relative rounded-[1.2rem] border border-[var(--border)] bg-[var(--card)] p-5 shadow-sm";

  const body = (
    <>
      <div className="flex min-h-20 items-start justify-between gap-4">
        <div className="min-w-0 flex-1">
          <h3 className="line-clamp-2 text-[16px] font-black leading-snug tracking-tight text-[var(--foreground)]">
            {exam.title}
          </h3>
          <p className="mt-1.5 line-clamp-1 text-[12px] text-[var(--muted-foreground)]">
            {exam.subjectName || "Ujian program"}
          </p>
        </div>
        <span className={cn("mt-0.5 inline-flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1 text-[10px] font-bold", state.badgeClass)}>
          {state.icon} {state.label}
        </span>
      </div>

      <div className="mt-4 grid grid-cols-2 gap-3 text-[11px] text-[var(--muted-foreground)]">
        <span className="inline-flex items-center gap-1.5"><FileQuestion size={13} /> <b className="font-bold text-[var(--foreground)]">{exam.questionCount}</b> soal</span>
        <span className="inline-flex items-center gap-1.5"><Clock size={13} /> <b className="font-bold text-[var(--foreground)]">{exam.durationMinutes ? `${exam.durationMinutes} menit` : "Bebas"}</b></span>
      </div>

      <div className="mt-4 space-y-2">
        <div className="flex items-center justify-between text-[11px] font-medium text-[var(--muted-foreground)]">
          <span className="inline-flex items-center gap-1.5"><TimerReset size={13} /> Kesempatan</span>
          <span>{exam.attemptsUsed}/{exam.maxAttempts}</span>
        </div>
        <div className="h-2 overflow-hidden rounded-full bg-[var(--muted)]">
          <div className={cn("h-full rounded-full transition-all", state.barClass)} style={{ width: `${attemptsPct}%` }} />
        </div>
      </div>

      <div className="mt-4 border-t border-[var(--border)] pt-3">
        {locked ? (
          <div className="min-w-0">
            <p className="text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">Selesaikan dulu</p>
            <p className="mt-0.5 line-clamp-2 text-[12px] font-semibold text-[var(--foreground)]">
              {exam.blockedBy ?? "Langkah sebelumnya di program"}
            </p>
          </div>
        ) : (
          <div className="flex items-center justify-between">
            {exam.attemptStatus === "graded" && exam.showResult && exam.score !== null ? (
              <span className={cn("inline-flex items-center gap-1.5 text-[12px] font-bold tabular-nums", exam.passed ? "text-[var(--success)]" : "text-[var(--danger)]")}>
                <Award size={14} /> Nilai {Math.round(exam.score)}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[var(--foreground)]">
                <PlayCircle size={14} /> {exam.attemptStatus === "in_progress" ? "Lanjutkan ujian" : "Buka ujian"}
              </span>
            )}
            {opening ? (
              <Loader2 size={16} className="animate-spin text-[var(--brand)]" />
            ) : (
              <ArrowRight size={16} className="text-[var(--muted-foreground)] transition-transform group-hover:translate-x-1 group-hover:text-[var(--brand)]" />
            )}
          </div>
        )}
      </div>
    </>
  );

  if (locked) {
    return <div className={cn(base, "cursor-not-allowed opacity-60")} aria-disabled="true">{body}</div>;
  }
  return (
    <Link
      href={`/app/ujian/${exam.id}`}
      onClick={() => setOpening(true)}
      aria-busy={opening}
      className={cn(base, "transition-[transform,box-shadow,background-color] duration-200 hover:-translate-y-0.5 hover:bg-[var(--accent)] hover:shadow-md active:translate-y-0")}
    >
      {body}
    </Link>
  );
}

function examState(exam: MyExam) {
  if (!exam.unlocked) return { label: "Terkunci", icon: <Lock size={10} />, badgeClass: "bg-[var(--muted)] text-[var(--muted-foreground)]", barClass: "bg-[var(--muted-foreground)]" };
  if (exam.frozen) return { label: "Dibekukan", icon: <Lock size={10} />, badgeClass: "bg-[var(--danger-soft)] text-[var(--danger)]", barClass: "bg-[var(--danger)]" };
  if (exam.attemptStatus === "in_progress") return { label: "Berjalan", icon: <PlayCircle size={10} />, badgeClass: "bg-[var(--warning-soft)] text-[var(--warning)]", barClass: "bg-[var(--warning)]" };
  if (exam.attemptStatus === "submitted") return { label: "Menunggu nilai", icon: <Clock size={10} />, badgeClass: "bg-[var(--info-soft)] text-[var(--info)]", barClass: "bg-[var(--info)]" };
  if (exam.attemptStatus === "graded") return { label: "Selesai", icon: <CheckCircle2 size={10} />, badgeClass: "bg-[var(--success-soft)] text-[var(--success)]", barClass: "bg-[var(--success)]" };
  return { label: "Tersedia", icon: <ClipboardCheck size={10} />, badgeClass: "bg-[var(--brand-soft)] text-[var(--brand)]", barClass: "bg-[var(--brand)]" };
}

function ExamSkeleton() {
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {[1, 2, 3, 4, 5, 6].map((i) => <Skeleton key={i} className="h-56 w-full rounded-[1.2rem]" />)}
    </div>
  );
}

function EmptyExams() {
  return (
    <div className="flex min-h-[360px] flex-col items-center justify-center rounded-[1.35rem] border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
      <div className="mb-4 flex h-16 w-16 items-center justify-center rounded-3xl bg-[var(--brand-soft)] text-[var(--brand)]">
        <ClipboardCheck size={28} />
      </div>
      <p className="text-[15px] font-bold text-[var(--foreground)]">Belum ada ujian</p>
      <p className="mt-2 max-w-md text-[12px] leading-relaxed text-[var(--muted-foreground)]">
        Ujian akan muncul setelah guru membukanya melalui Program Belajar kelasmu.
      </p>
    </div>
  );
}
