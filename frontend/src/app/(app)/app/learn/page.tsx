"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { useToast } from "@/components/ui/toast";
import { listMyCourses, type MyCourse } from "@/lib/modules-api";
import { PageShell } from "@/components/layout/page-shell";
import { Skeleton } from "@/components/ui/skeleton";
import {
  ArrowRight,
  CheckCircle2,
  GraduationCap,
  Layers3,
  Lock,
  Loader2,
  PlayCircle,
} from "lucide-react";
import { cn } from "@/lib/cn";

export default function MyCoursesPage() {
  const { toast } = useToast();
  const [courses, setCourses] = useState<MyCourse[] | null>(null);

  useEffect(() => {
    (async () => {
      const res = await listMyCourses();
      if (res.error) {
        toast({
          tone: "error",
          title: "Gagal memuat kursus",
          description: res.error.message,
        });
        setCourses([]);
        return;
      }
      setCourses(res.data!.courses);
    })();
  }, [toast]);

  const stats = useMemo(() => {
    const list = courses ?? [];
    const totalLessons = list.reduce((sum, c) => sum + c.totalLessons, 0);
    const completedLessons = list.reduce(
      (sum, c) => sum + c.completedLessons,
      0,
    );
    const completedCourses = list.filter(
      (c) => c.totalLessons > 0 && c.completedLessons >= c.totalLessons,
    ).length;
    return {
      totalLessons,
      completedLessons,
      completedCourses,
      progress: totalLessons
        ? Math.round((completedLessons / totalLessons) * 100)
        : 0,
    };
  }, [courses]);

  const headerStats =
    courses && courses.length > 0 ? (
      <div className="flex items-center gap-3 text-[10px] text-[var(--muted-foreground)]">
        <span>
          <b className="font-black tabular-nums text-[var(--foreground)]">
            {courses.length}
          </b>{" "}
          kursus
        </span>
        <span className="h-3 w-px bg-[var(--border)]" />
        <span>
          <b className="font-black tabular-nums text-[var(--foreground)]">
            {stats.completedLessons}/{stats.totalLessons}
          </b>{" "}
          lesson
        </span>
        <span className="h-3 w-px bg-[var(--border)]" />
        <span>
          <b className="font-black tabular-nums text-[var(--foreground)]">
            {stats.progress}%
          </b>{" "}
          selesai
        </span>
      </div>
    ) : null;

  return (
    <PageShell
      title="Learn"
      subtitle="Kursus dan progres belajarmu"
      actions={headerStats}
      headerProgress={courses?.length ? stats.progress : undefined}
    >
      {courses === null ? (
        <LearnSkeleton />
      ) : courses.length === 0 ? (
        <EmptyLearn />
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {courses.map((course) => (
            <CourseCard key={course.id} course={course} />
          ))}
        </div>
      )}
    </PageShell>
  );
}

function CourseCard({ course }: { course: MyCourse }) {
  const [opening, setOpening] = useState(false);
  const pct =
    course.totalLessons > 0
      ? Math.round((course.completedLessons / course.totalLessons) * 100)
      : 0;
  const done =
    course.totalLessons > 0 && course.completedLessons >= course.totalLessons;
  const base =
    "group relative rounded-[1.2rem] border border-[var(--border)] bg-[var(--card)] p-5 shadow-sm";
  const locked = !course.unlocked;

  const body = (
    <>
      <div className="flex min-h-20 items-start justify-between gap-4">
        <div className="min-w-0 flex-1">
          <h3 className="line-clamp-2 text-[16px] font-black leading-snug tracking-tight text-[var(--foreground)]">
            {course.title}
          </h3>
          {course.description ? (
            <p className="mt-1.5 line-clamp-2 text-[12px] leading-relaxed text-[var(--muted-foreground)]">
              {course.description}
            </p>
          ) : (
            <p className="mt-1.5 text-[12px] text-[var(--muted-foreground)]">
              Materi pembelajaran siap dipelajari.
            </p>
          )}
        </div>
        {(locked || done) && (
          <span
            className={cn(
              "mt-0.5 shrink-0 rounded-full px-2.5 py-1 text-[10px] font-bold",
              locked
                ? "bg-[var(--muted)] text-[var(--muted-foreground)]"
                : "bg-[var(--success-soft)] text-[var(--success)]",
            )}
          >
            {locked ? (
              <span className="inline-flex items-center gap-1">
                <Lock size={10} /> Terkunci
              </span>
            ) : (
              <span className="inline-flex items-center gap-1">
                <CheckCircle2 size={10} /> Selesai
              </span>
            )}
          </span>
        )}
      </div>

      <div className="mt-4 space-y-2">
        <div className="flex items-center justify-between text-[11px] font-medium text-[var(--muted-foreground)]">
          <span className="inline-flex items-center gap-1.5">
            <Layers3 size={13} /> {course.completedLessons}/
            {course.totalLessons} lesson
          </span>
          <span>{pct}%</span>
        </div>
        <div className="h-2 overflow-hidden rounded-full bg-[var(--muted)]">
          <div
            className="h-full rounded-full bg-[var(--brand)] transition-all"
            style={{ width: `${pct}%` }}
          />
        </div>
      </div>

      <div className="mt-4 border-t border-[var(--border)] pt-3">
        {locked ? (
          <div className="min-w-0">
            <p className="text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">
              Selesaikan dulu
            </p>
            <p className="mt-0.5 line-clamp-2 text-[12px] font-semibold text-[var(--foreground)]">
              {course.blockedBy ?? "Langkah sebelumnya di program"}
            </p>
          </div>
        ) : (
          <div className="flex items-center justify-between">
            <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[var(--foreground)]">
              <PlayCircle size={14} /> {done ? "Review ulang" : "Mulai belajar"}
            </span>
            {opening ? (
              <Loader2 size={16} className="animate-spin text-[var(--brand)]" />
            ) : (
              <ArrowRight
                size={16}
                className="text-[var(--muted-foreground)] transition-transform group-hover:translate-x-1 group-hover:text-[var(--brand)]"
              />
            )}
          </div>
        )}
      </div>
    </>
  );

  // Locked cards are a plain div, not a Link: /my/courses/{id} stays strict,
  // so a clickable locked card would dead-end. The prerequisite is named here.
  if (locked) {
    return (
      <div
        className={cn(base, "cursor-not-allowed opacity-60")}
        aria-disabled="true"
      >
        {body}
      </div>
    );
  }
  return (
    <Link
      href={`/app/learn/${course.id}`}
      onClick={() => setOpening(true)}
      aria-busy={opening}
      className={cn(
        base,
        "transition-[transform,box-shadow,background-color] duration-200 hover:-translate-y-0.5 hover:bg-[var(--accent)] hover:shadow-md active:translate-y-0",
      )}
    >
      {body}
    </Link>
  );
}

function LearnSkeleton() {
  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {[1, 2, 3, 4, 5, 6].map((i) => (
        <Skeleton key={i} className="h-56 w-full rounded-[1.2rem]" />
      ))}
    </div>
  );
}

function EmptyLearn() {
  return (
    <div className="flex min-h-[360px] flex-col items-center justify-center rounded-[1.35rem] border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
      <div className="mb-4 flex h-16 w-16 items-center justify-center rounded-3xl bg-[var(--brand-soft)] text-[var(--brand)]">
        <GraduationCap size={28} />
      </div>
      <p className="text-[15px] font-bold text-[var(--foreground)]">
        Belum ada kursus
      </p>
      <p className="mt-2 max-w-md text-[12px] leading-relaxed text-[var(--muted-foreground)]">
        Kursus akan muncul otomatis setelah guru atau admin meng-assign Program
        Belajar ke kelasmu.
      </p>
    </div>
  );
}
