"use client";

import { use, useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useToast } from "@/components/ui/toast";
import {
  completeMyLesson,
  getMyCourse,
  submitAssignment,
  type CourseLesson,
  type CourseModule,
  type LessonCompletionMode,
  type MyCourseDetailResponse,
} from "@/lib/modules-api";
import { Skeleton } from "@/components/ui/skeleton";
import { RenderedContent } from "@/components/ui/rendered-content";
import {
  LessonVideo,
  videoKindForUrl,
  youtubeVideoId,
} from "@/components/courses/lesson-video";
import { DocumentViewer, isPdfUrl } from "@/components/courses/document-viewer";
import { PdfReader } from "@/components/courses/pdf-reader";
import { getAPIBaseURL } from "@/lib/api-base";
import { CompleteButton } from "@/components/courses/complete-button";
import { lessonTypeIcon } from "@/components/courses/lesson-editor";
import { TextareaField } from "@/components/ui/textarea-field";
import { setActivePageTitle } from "@/lib/active-page-title";
import {
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  Circle,
  ExternalLink,
  FileText,
  Layers3,
  MessageCircle,
  PlayCircle,
  Send,
  Upload,
} from "lucide-react";
import { cn } from "@/lib/cn";

interface PageProps {
  params: Promise<{ courseId: string }>;
}

export default function CoursePlayerPage({ params }: PageProps) {
  const { courseId } = use(params);
  const pathname = usePathname();
  const { toast } = useToast();

  const [data, setData] = useState<MyCourseDetailResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [activeLessonId, setActiveLessonId] = useState<string | null>(null);
  const [videoEnded, setVideoEnded] = useState(false);
  const [completing, setCompleting] = useState(false);
  const [workspaceTab, setWorkspaceTab] = useState<"content" | "discussion">(
    "content",
  );
  const [mobileLessonsOpen, setMobileLessonsOpen] = useState(false);

  const reload = useCallback(async () => {
    const res = await getMyCourse(courseId);
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal memuat kursus",
        description: res.error.message,
      });
      setLoading(false);
      return;
    }
    setData(res.data!);
    setActiveLessonId((current) => {
      if (current) return current;
      const stored = window.localStorage.getItem(
        `morfoschools:learn:${courseId}:lesson`,
      );
      const flatLessons = res.data!.course.modules.flatMap((m) => m.lessons);
      if (stored && flatLessons.some((lesson) => lesson.id === stored))
        return stored;
      const done = new Set(
        res.data!.progress.filter((p) => p.completed).map((p) => p.lessonId),
      );
      return (
        flatLessons.find((lesson) => !done.has(lesson.id))?.id ??
        flatLessons[0]?.id ??
        null
      );
    });
    setLoading(false);
  }, [courseId, toast]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const lessons: CourseLesson[] = useMemo(
    () => data?.course.modules.flatMap((m) => m.lessons) ?? [],
    [data],
  );
  const completedSet = useMemo(
    () =>
      new Set(
        (data?.progress ?? [])
          .filter((p) => p.completed)
          .map((p) => p.lessonId),
      ),
    [data],
  );
  const submissionByLesson = useMemo(
    () => new Map((data?.submissions ?? []).map((s) => [s.lessonId, s])),
    [data],
  );
  const resumeLesson =
    lessons.find((l) => !completedSet.has(l.id)) ?? lessons[0] ?? null;
  const activeLesson =
    lessons.find((l) => l.id === activeLessonId) ?? resumeLesson;
  const activeIndex = activeLesson
    ? lessons.findIndex((l) => l.id === activeLesson.id)
    : -1;
  const previousLesson = activeIndex > 0 ? lessons[activeIndex - 1] : null;
  const nextLesson =
    activeIndex >= 0 && activeIndex < lessons.length - 1
      ? lessons[activeIndex + 1]
      : null;
  const totalDone = lessons.filter((l) => completedSet.has(l.id)).length;
  const progressPct = lessons.length
    ? Math.round((totalDone / lessons.length) * 100)
    : 0;

  useEffect(() => {
    setVideoEnded(false);
    if (activeLesson?.id)
      window.localStorage.setItem(
        `morfoschools:learn:${courseId}:lesson`,
        activeLesson.id,
      );
  }, [activeLesson?.id, courseId]);

  useEffect(() => {
    if (data?.course.title) setActivePageTitle(data.course.title, pathname);
  }, [data?.course.title, pathname]);

  function selectLesson(lessonId: string) {
    setActiveLessonId(lessonId);
    setWorkspaceTab("content");
  }

  async function handleComplete() {
    if (!activeLesson) return;
    setCompleting(true);
    const res = await completeMyLesson(activeLesson.id);
    setCompleting(false);
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal menandai selesai",
        description: res.error.message,
      });
      return;
    }
    toast({
      tone: "success",
      title: "Lesson selesai 🎉",
      description: nextLesson
        ? "Lanjut ke lesson berikutnya."
        : "Semua lesson sudah kamu selesaikan.",
    });
    if (nextLesson) setActiveLessonId(nextLesson.id);
    void reload();
  }

  if (loading) return <ReaderSkeleton />;

  if (!data) {
    return (
      <div className="flex min-h-full items-center justify-center p-5">
        <div className="flex min-h-[320px] w-full max-w-2xl flex-col items-center justify-center rounded-[1.35rem] border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
          <FileText size={28} className="text-[var(--muted-foreground)]" />
          <p className="mt-3 text-[15px] font-bold text-[var(--foreground)]">
            Kursus tidak tersedia
          </p>
          <p className="mt-2 text-[12px] text-[var(--muted-foreground)]">
            Kursus tidak ditemukan atau kamu tidak terdaftar.
          </p>
          <Link
            href="/app/learn"
            className="mt-5 inline-flex h-9 items-center gap-2 rounded-xl bg-[var(--primary)] px-4 text-[12px] font-bold text-[var(--primary-foreground)]"
          >
            <ChevronLeft size={14} /> Kembali ke Learn
          </Link>
        </div>
      </div>
    );
  }

  const course = data.course;

  return (
    <div
      className={cn(
        "bg-[var(--background)]",
        workspaceTab === "content" && activeLesson?.contentType === "document"
          ? "flex h-full min-h-0 flex-col overflow-hidden"
          : workspaceTab === "content" && activeLesson?.contentType === "video"
            ? "min-h-full md:h-full md:overflow-hidden"
            : "min-h-full",
      )}
    >
      <div
        className={cn(
          "z-20 shrink-0 border-b border-[var(--border)] bg-[var(--background)]/95 backdrop-blur-sm",
          workspaceTab === "content" && activeLesson?.contentType === "document"
            ? "relative"
            : "sticky top-0",
        )}
      >
        <div className="flex h-14 items-center gap-2 px-2 md:px-6">
          <Link
            href="/app/learn"
            aria-label="Kembali"
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--muted-foreground)] transition-colors hover:bg-[var(--muted)] hover:text-[var(--foreground)]"
          >
            <ChevronLeft size={16} />
          </Link>
          <div className="min-w-0 flex-1">
            <p className="truncate text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">
              {course.title}
            </p>
            <h1 className="truncate text-[15px] font-black tracking-tight text-[var(--foreground)]">
              {activeLesson?.title ?? course.title}
            </h1>
          </div>
          {activeLesson && workspaceTab === "content" && (
            <div className="hidden shrink-0 items-center gap-2 md:flex">
              <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--brand-soft)] px-3 py-2 text-[10px] font-bold uppercase tracking-wide text-[var(--brand)]">
                {lessonTypeIcon(activeLesson.contentType, 12)}{" "}
                {activeLesson.contentType}
              </span>
              {completedSet.has(activeLesson.id) && (
                <span className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--success-soft)] px-3 py-2 text-[10px] font-bold text-[var(--success)]">
                  <CheckCircle2 size={12} /> Selesai
                </span>
              )}
            </div>
          )}
          <div className="flex shrink-0 items-center gap-1 rounded-xl bg-[var(--muted)] p-1">
            <button
              type="button"
              onClick={() => setWorkspaceTab("content")}
              className={cn(
                "h-7 rounded-lg px-3 text-[11px] font-bold transition-colors",
                workspaceTab === "content"
                  ? "bg-[var(--card)] text-[var(--foreground)] shadow-sm"
                  : "text-[var(--muted-foreground)] hover:text-[var(--foreground)]",
              )}
            >
              Materi
            </button>
            <button
              type="button"
              onClick={() => setWorkspaceTab("discussion")}
              className={cn(
                "inline-flex h-7 items-center gap-1.5 rounded-lg px-3 text-[11px] font-bold transition-colors",
                workspaceTab === "discussion"
                  ? "bg-[var(--card)] text-[var(--foreground)] shadow-sm"
                  : "text-[var(--muted-foreground)] hover:text-[var(--foreground)]",
              )}
            >
              <MessageCircle size={12} /> Diskusi
            </button>
          </div>
        </div>
      </div>
      <div
        className={cn(
          workspaceTab === "content" &&
            activeLesson?.contentType === "document" &&
            "flex min-h-0 flex-1 flex-col overflow-hidden",
        )}
      >
        {workspaceTab === "content" && (
          <MobileLessonController
            modules={course.modules}
            fixedByParent={activeLesson?.contentType === "document"}
            activeLesson={activeLesson}
            activeIndex={activeIndex}
            previousLesson={previousLesson}
            nextLesson={nextLesson}
            completedSet={completedSet}
            progressPct={progressPct}
            open={mobileLessonsOpen}
            onToggle={() => setMobileLessonsOpen((value) => !value)}
            onSelectLesson={(lessonId) => {
              selectLesson(lessonId);
              setMobileLessonsOpen(false);
            }}
          />
        )}

        <main
          className={cn(
            workspaceTab === "content" &&
              activeLesson?.contentType === "document"
              ? "min-h-0 flex-1 overflow-hidden p-0"
              : workspaceTab === "content" &&
                  activeLesson?.contentType === "video"
                ? "p-0 md:h-[calc(100vh-var(--header-height)-3.5rem-0.625rem)] md:overflow-hidden"
                : "px-3 py-3 md:px-5 md:py-5",
          )}
        >
          {workspaceTab === "discussion" ? (
            <DiscussionSection courseTitle={course.title} />
          ) : activeLesson ? (
            <LessonPane
              lesson={activeLesson}
              completed={completedSet.has(activeLesson.id)}
              submission={submissionByLesson.get(activeLesson.id) ?? null}
              videoEnded={videoEnded}
              onVideoEnded={() => setVideoEnded(true)}
              completing={completing}
              onComplete={() => void handleComplete()}
              onChanged={() => void reload()}
            />
          ) : (
            <div className="flex min-h-[420px] flex-col items-center justify-center rounded-[1.2rem] border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
              <FileText size={24} className="text-[var(--muted-foreground)]" />
              <p className="mt-3 text-[13px] font-bold text-[var(--foreground)]">
                Kursus ini belum berisi lesson.
              </p>
            </div>
          )}
        </main>
      </div>

      <LessonRail
        modules={course.modules}
        activeLessonId={activeLesson?.id ?? null}
        completedSet={completedSet}
        progressPct={progressPct}
        totalDone={totalDone}
        totalLessons={lessons.length}
        resumeLesson={resumeLesson}
        onSelectLesson={selectLesson}
      />
    </div>
  );
}

function ReaderSkeleton() {
  return (
    <div className="min-h-full bg-[var(--background)] p-3 md:p-5">
      <Skeleton className="h-[78vh] w-full rounded-[1.2rem]" />
      <div
        style={{ right: "var(--ai-panel-offset, 0px)" }}
        className="fixed inset-y-0 hidden w-[380px] bg-transparent px-4 py-3 xl:block"
      >
        <div className="mb-5 flex items-center gap-2.5">
          <Skeleton className="h-8 w-8 rounded-xl bg-white/10" />
          <div className="space-y-2">
            <Skeleton className="h-3 w-28 bg-white/10" />
            <Skeleton className="h-2.5 w-20 bg-white/10" />
          </div>
        </div>
        <div className="space-y-3">
          {[1, 2, 3, 4, 5].map((i) => (
            <Skeleton key={i} className="h-10 w-full rounded-xl bg-white/10" />
          ))}
        </div>
      </div>
    </div>
  );
}

function MobileLessonController({
  modules,
  fixedByParent,
  activeLesson,
  activeIndex,
  previousLesson,
  nextLesson,
  completedSet,
  progressPct,
  open,
  onToggle,
  onSelectLesson,
}: {
  modules: CourseModule[];
  fixedByParent: boolean;
  activeLesson: CourseLesson | null;
  activeIndex: number;
  previousLesson: CourseLesson | null;
  nextLesson: CourseLesson | null;
  completedSet: Set<string>;
  progressPct: number;
  open: boolean;
  onToggle: () => void;
  onSelectLesson: (lessonId: string) => void;
}) {
  const lessons = modules.flatMap((module) => module.lessons);
  if (!activeLesson || lessons.length === 0) return null;

  return (
    <section
      className={cn(
        "z-20 shrink-0 border-b border-[var(--border)] bg-[var(--card)] xl:hidden",
        fixedByParent ? "relative" : "sticky top-14",
      )}
    >
      <div className="px-4 py-3">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <p className="text-[10px] font-semibold uppercase tracking-wide text-[var(--muted-foreground)]">
              Materi {activeIndex + 1} dari {lessons.length}
            </p>
            <p className="mt-0.5 truncate text-[13px] font-black text-[var(--foreground)]">
              {activeLesson.title}
            </p>
          </div>
          <span className="shrink-0 text-[11px] font-black tabular-nums text-[var(--foreground)]">
            {progressPct}%
          </span>
        </div>

        <div className="mt-2 h-1 overflow-hidden rounded-full bg-[var(--muted)]">
          <div
            className="h-full rounded-full bg-[var(--foreground)] transition-[width] duration-500"
            style={{ width: `${progressPct}%` }}
          />
        </div>

        <div className="mt-3 grid grid-cols-[2.5rem_1fr_2.5rem] gap-2">
          <button
            type="button"
            disabled={!previousLesson}
            onClick={() => previousLesson && onSelectLesson(previousLesson.id)}
            aria-label="Materi sebelumnya"
            className="flex h-9 items-center justify-center rounded-xl border border-[var(--border)] text-[var(--foreground)] disabled:opacity-35"
          >
            <ArrowLeft size={14} />
          </button>
          <button
            type="button"
            onClick={onToggle}
            aria-expanded={open}
            className="inline-flex h-9 items-center justify-center gap-2 rounded-xl bg-[var(--muted)] px-4 text-[12px] font-bold text-[var(--foreground)]"
          >
            <Layers3 size={14} /> Daftar materi
            <ChevronDown
              size={14}
              className={cn("transition-transform", open && "rotate-180")}
            />
          </button>
          <button
            type="button"
            disabled={!nextLesson}
            onClick={() => nextLesson && onSelectLesson(nextLesson.id)}
            aria-label="Materi berikutnya"
            className="flex h-9 items-center justify-center rounded-xl bg-[var(--primary)] text-[var(--primary-foreground)] disabled:opacity-35"
          >
            <ArrowRight size={14} />
          </button>
        </div>
      </div>

      {open && (
        <div className="absolute inset-x-0 top-full max-h-[min(60vh,32rem)] overflow-y-auto border-b border-t border-[var(--border)] bg-[var(--card)] px-3 py-3 shadow-[0_18px_35px_rgba(0,0,0,0.14)]">
          <div className="space-y-4">
            {modules.map((module, moduleIndex) => (
              <section key={module.id}>
                <div className="mb-1.5 flex items-center gap-2 px-2">
                  <span className="text-[10px] font-black tabular-nums text-[var(--muted-foreground)]">
                    {String(moduleIndex + 1).padStart(2, "0")}
                  </span>
                  <p className="min-w-0 flex-1 truncate text-[11px] font-black uppercase tracking-wide text-[var(--foreground)]">
                    {module.title}
                  </p>
                </div>
                <div className="space-y-1">
                  {module.lessons.map((lesson) => {
                    const active = lesson.id === activeLesson.id;
                    const done = completedSet.has(lesson.id);
                    return (
                      <button
                        key={lesson.id}
                        type="button"
                        onClick={() => onSelectLesson(lesson.id)}
                        className={cn(
                          "flex w-full items-center gap-2.5 rounded-xl px-3 py-2.5 text-left",
                          active
                            ? "bg-[var(--brand-soft)]"
                            : "hover:bg-[var(--muted)]",
                        )}
                      >
                        {done ? (
                          <CheckCircle2
                            size={14}
                            className="shrink-0 text-[var(--success)]"
                          />
                        ) : (
                          <Circle
                            size={14}
                            className="shrink-0 text-[var(--muted-foreground)]"
                          />
                        )}
                        <span className="min-w-0 flex-1 truncate text-[12px] font-semibold text-[var(--foreground)]">
                          {lesson.title}
                        </span>
                        <span className="text-[var(--muted-foreground)]">
                          {lessonTypeIcon(lesson.contentType, 12)}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </section>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}

function LessonRail({
  modules,
  activeLessonId,
  completedSet,
  progressPct,
  totalDone,
  totalLessons,
  resumeLesson,
  onSelectLesson,
}: {
  modules: CourseModule[];
  activeLessonId: string | null;
  completedSet: Set<string>;
  progressPct: number;
  totalDone: number;
  totalLessons: number;
  resumeLesson: CourseLesson | null;
  onSelectLesson: (lessonId: string) => void;
}) {
  return (
    // Sits outside the white card on the shell, like the AI chat panel.
    // Anchored to --ai-panel-offset (set by AppShell) so it lands beside an
    // open AI panel rather than underneath it; AppShell reserves the matching
    // 380px on the content area.
    <aside
      style={{ right: "var(--ai-panel-offset, 0px)" }}
      className="fixed inset-y-0 z-40 hidden w-[380px] flex-col bg-transparent text-[var(--shell-foreground)] xl:flex"
    >
      <div className="flex h-full flex-col overflow-hidden bg-transparent">
        <div className="shrink-0 border-b border-white/10 px-4 pb-4 pt-3">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl bg-[var(--shell-active)] text-[var(--shell-foreground)]">
              <Layers3 size={16} />
            </div>
            <div className="min-w-0 flex-1">
              <p className="text-[13px] font-black tracking-tight text-[var(--shell-foreground)]">
                Materi course
              </p>
              <p className="mt-0.5 text-[10px] text-[var(--shell-muted)]">
                Pilih lesson atau lanjutkan dari progres terakhir
              </p>
            </div>
          </div>

          <div className="mt-4">
            <div className="mb-2 flex items-center justify-between gap-3">
              <p className="text-[10px] text-[var(--shell-muted)]">
                <span className="font-bold text-[var(--shell-foreground)]">
                  {totalDone}/{totalLessons}
                </span>{" "}
                lesson selesai
              </p>
              <span
                className={cn(
                  "text-[10px] font-black tabular-nums",
                  totalDone === totalLessons && totalLessons > 0
                    ? "text-[var(--success)]"
                    : "text-[var(--shell-foreground)]",
                )}
              >
                {totalDone === totalLessons && totalLessons > 0 ? (
                  <span className="inline-flex items-center gap-1">
                    <CheckCircle2 size={10} /> Selesai
                  </span>
                ) : (
                  `${progressPct}%`
                )}
              </span>
            </div>
            <div
              className="relative h-1.5 overflow-hidden bg-black/10"
              aria-label={`Progres ${progressPct}%`}
            >
              <div
                className="h-full bg-black shadow-[0_0_8px_rgba(0,0,0,0.75)] transition-[width] duration-500"
                style={{ width: `${progressPct}%` }}
              />
            </div>
          </div>

          {resumeLesson && (
            <button
              type="button"
              onClick={() => onSelectLesson(resumeLesson.id)}
              className="group flex w-full items-center gap-3 rounded-xl rounded-t-none bg-[var(--shell-active)] px-3 py-2.5 text-left transition-colors hover:bg-[var(--shell-hover)] active:scale-[0.98]"
            >
              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--shell-foreground)] text-[var(--shell)]">
                <PlayCircle size={15} />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block text-[10px] font-semibold text-[var(--shell-muted)]">
                  {completedSet.has(resumeLesson.id)
                    ? "Mulai kembali"
                    : "Lanjutkan belajar"}
                </span>
                <span className="block truncate text-[12px] font-bold text-[var(--shell-foreground)]">
                  {resumeLesson.title}
                </span>
              </span>
              <ArrowRight
                size={14}
                className="shrink-0 text-[var(--shell-muted)] transition-transform group-hover:translate-x-0.5"
              />
            </button>
          )}
        </div>
        <div className="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 py-4 pt-2">
          {modules.map((module, moduleIndex) => {
            const moduleDone = module.lessons.filter((lesson) =>
              completedSet.has(lesson.id),
            ).length;
            return (
              <section key={module.id}>
                <div className="mb-2 flex items-center gap-2 px-1">
                  <span className="text-[10px] font-black tabular-nums text-[var(--shell-muted)]">
                    {String(moduleIndex + 1).padStart(2, "0")}
                  </span>
                  <p className="min-w-0 flex-1 truncate text-[11px] font-black uppercase tracking-wide text-[var(--shell-foreground)]">
                    {module.title}
                  </p>
                  <span className="text-[9px] tabular-nums text-[var(--shell-muted)]">
                    {moduleDone}/{module.lessons.length}
                  </span>
                </div>
                <div className="space-y-0.5">
                  {module.lessons.map((lesson, lessonIndex) => {
                    const active = activeLessonId === lesson.id;
                    const done = completedSet.has(lesson.id);
                    return (
                      <button
                        key={lesson.id}
                        type="button"
                        onClick={() => onSelectLesson(lesson.id)}
                        className={cn(
                          "group relative flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left transition-colors hover:bg-[var(--shell-hover)]",
                          active && "bg-[var(--shell-active)]",
                        )}
                      >
                        {active && (
                          <span className="absolute inset-y-2 left-0 w-0.5 rounded-full bg-black" />
                        )}
                        <span
                          className={cn(
                            "flex h-6 w-6 shrink-0 items-center justify-center rounded-lg text-[10px] font-bold tabular-nums",
                            done
                              ? "bg-[var(--success)]/10 text-[var(--success)]"
                              : active
                                ? "bg-white/10 text-[var(--shell-foreground)]"
                                : "text-[var(--shell-muted)]",
                          )}
                        >
                          {done ? <CheckCircle2 size={13} /> : lessonIndex + 1}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span
                            className={cn(
                              "block truncate text-[12px] font-semibold",
                              active
                                ? "text-[var(--shell-foreground)]"
                                : "text-[var(--shell-muted)] group-hover:text-[var(--shell-foreground)]",
                            )}
                          >
                            {lesson.title}
                          </span>
                        </span>
                        <span
                          title={lesson.contentType}
                          className={cn(
                            "shrink-0",
                            active
                              ? "text-[var(--shell-foreground)]"
                              : "text-[var(--shell-muted)]",
                          )}
                        >
                          {lessonTypeIcon(lesson.contentType, 12)}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </section>
            );
          })}
        </div>
      </div>
    </aside>
  );
}

function LessonPane({
  lesson,
  completed,
  submission,
  videoEnded,
  onVideoEnded,
  completing,
  onComplete,
  onChanged,
}: {
  lesson: CourseLesson;
  completed: boolean;
  submission: {
    id: string;
    status: string;
    reviewNote: string | null;
    fileName: string;
    submittedAt: string;
  } | null;
  videoEnded: boolean;
  onVideoEnded: () => void;
  completing: boolean;
  onComplete: () => void;
  onChanged: () => void;
}) {
  const [readDone, setReadDone] = useState(false);
  const [pdfFailed, setPdfFailed] = useState(false);
  useEffect(() => {
    setReadDone(false);
    setPdfFailed(false);
  }, [lesson.id]);

  const readTrackable =
    lesson.contentType === "document" &&
    !!lesson.contentUrl &&
    isPdfUrl(lesson.contentUrl) &&
    !pdfFailed;
  const effectiveMode =
    lesson.completionMode === "video_end" &&
    (lesson.contentType !== "video" ||
      !lesson.contentUrl ||
      videoKindForUrl(lesson.contentUrl) === "embed")
      ? "manual"
      : lesson.completionMode === "read_through" && !readTrackable
        ? "manual"
        : lesson.completionMode;

  if (lesson.contentType === "assignment") {
    return (
      <div className="space-y-4">
        {lesson.content ? (
          <section className="rounded-[1.2rem] border border-[var(--border)] bg-[var(--card)] p-4 shadow-sm md:p-5">
            <div className="mb-3 flex items-center gap-2">
              <div className="flex h-9 w-9 items-center justify-center rounded-2xl bg-[var(--brand-soft)] text-[var(--brand)]">
                <FileText size={16} />
              </div>
              <div>
                <p className="text-[13px] font-black text-[var(--foreground)]">
                  Instruksi tugas
                </p>
                <p className="text-[11px] text-[var(--muted-foreground)]">
                  Baca instruksi, lalu upload jawabanmu di bawah.
                </p>
              </div>
            </div>
            <RenderedContent html={lesson.content} className="text-[14px]" />
          </section>
        ) : (
          <section className="rounded-[1.2rem] border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-6 text-center">
            <FileText
              size={24}
              className="mx-auto text-[var(--muted-foreground)]"
            />
            <p className="mt-3 text-[13px] font-bold text-[var(--foreground)]">
              Instruksi tugas belum tersedia.
            </p>
          </section>
        )}

        <AssignmentPane
          lessonId={lesson.id}
          completed={completed}
          submission={submission}
          onChanged={onChanged}
        />
      </div>
    );
  }

  if (lesson.contentType === "document" && lesson.contentUrl) {
    return (
      <div className="grid h-full min-h-0 grid-rows-[minmax(0,1fr)_auto] overflow-hidden bg-[var(--card)]">
        <div className="min-h-0 overflow-hidden">
          {lesson.completionMode === "read_through" && readTrackable ? (
            <PdfReader
              sources={[
                `${getAPIBaseURL()}/api/v1/my/lessons/${lesson.id}/document`,
                lesson.contentUrl,
              ]}
              onComplete={() => setReadDone(true)}
              onFallback={() => setPdfFailed(true)}
              theater
            />
          ) : (
            <DocumentViewer url={lesson.contentUrl} theater />
          )}
        </div>
        <CompletionFooter
          mode={effectiveMode}
          minViewMinutes={lesson.minViewMinutes}
          videoEnded={videoEnded}
          readDone={readDone}
          completed={completed}
          saving={completing}
          onComplete={onComplete}
        />
      </div>
    );
  }

  if (lesson.contentType === "video" && lesson.contentUrl) {
    const youtubeId = youtubeVideoId(lesson.contentUrl);
    const backdropUrl = youtubeId
      ? `https://i.ytimg.com/vi/${youtubeId}/maxresdefault.jpg`
      : null;

    return (
      <div className="grid h-full min-h-0 grid-rows-[minmax(0,1fr)_auto] overflow-hidden bg-[var(--card)]">
        <div className="relative flex min-h-0 items-center justify-center overflow-hidden bg-black">
          {backdropUrl && (
            <div
              aria-hidden="true"
              className="absolute -inset-8 scale-110 bg-cover bg-center opacity-45 blur-3xl saturate-75"
              style={{ backgroundImage: `url(${backdropUrl})` }}
            />
          )}
          <div aria-hidden="true" className="absolute inset-0 bg-black/25" />
          <div className="relative z-10 aspect-video h-full max-w-full">
            <LessonVideo
              url={lesson.contentUrl}
              hideControls={lesson.hideVideoControls}
              onEnded={onVideoEnded}
              theater
            />
          </div>
        </div>
        <CompletionFooter
          mode={effectiveMode}
          minViewMinutes={lesson.minViewMinutes}
          videoEnded={videoEnded}
          readDone={readDone}
          completed={completed}
          saving={completing}
          onComplete={onComplete}
        />
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <section>
        <div className="p-0">
          <div className="min-h-[62vh] rounded-2xl bg-[var(--background)]">
            {lesson.contentType === "document" &&
              lesson.contentUrl &&
              (lesson.completionMode === "read_through" && readTrackable ? (
                <PdfReader
                  sources={[
                    `${getAPIBaseURL()}/api/v1/my/lessons/${lesson.id}/document`,
                    lesson.contentUrl,
                  ]}
                  onComplete={() => setReadDone(true)}
                  onFallback={() => setPdfFailed(true)}
                />
              ) : (
                <DocumentPane url={lesson.contentUrl} />
              ))}
            {lesson.contentType === "link" && lesson.contentUrl && (
              <div className="flex min-h-[62vh] items-center justify-center">
                <a
                  href={lesson.contentUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex h-12 items-center gap-2 rounded-xl border border-[var(--border)] bg-[var(--card)] px-5 text-[13px] font-bold text-[var(--brand)] transition-colors hover:bg-[var(--muted)]"
                >
                  <ExternalLink size={15} /> Buka materi
                </a>
              </div>
            )}
            {lesson.content && lesson.contentType === "text" && (
              <div className="mx-auto max-w-4xl px-4 py-6 md:px-8">
                <RenderedContent
                  html={lesson.content}
                  className="text-[14px]"
                />
              </div>
            )}
            {!lesson.content && !lesson.contentUrl && (
              <div className="flex min-h-[62vh] flex-col items-center justify-center p-8 text-center">
                <FileText
                  size={28}
                  className="text-[var(--muted-foreground)]"
                />
                <p className="mt-3 text-[13px] font-bold text-[var(--foreground)]">
                  Materi belum tersedia
                </p>
              </div>
            )}
          </div>

          <CompletionFooter
            className="mt-4"
            mode={effectiveMode}
            minViewMinutes={lesson.minViewMinutes}
            videoEnded={videoEnded}
            readDone={readDone}
            completed={completed}
            saving={completing}
            onComplete={onComplete}
          />
        </div>
      </section>
    </div>
  );
}

function CompletionFooter({
  className,
  mode,
  minViewMinutes,
  videoEnded,
  readDone,
  completed,
  saving,
  onComplete,
}: {
  className?: string;
  mode: LessonCompletionMode;
  minViewMinutes: number | null;
  videoEnded: boolean;
  readDone: boolean;
  completed: boolean;
  saving: boolean;
  onComplete: () => void;
}) {
  return (
    <div
      className={cn(
        "flex min-h-12 shrink-0 items-center border-t border-[var(--border)] bg-[var(--card)] p-2 pt-1",
        className,
      )}
    >
      <CompleteButton
        mode={mode}
        minViewMinutes={minViewMinutes}
        videoEnded={videoEnded}
        readDone={readDone}
        completed={completed}
        saving={saving}
        onComplete={onComplete}
      />
    </div>
  );
}

type DiscussionPost = {
  id: string;
  author: string;
  initials: string;
  message: string;
  time: string;
};

const initialDiscussion: DiscussionPost[] = [
  {
    id: "welcome",
    author: "Bu Rina",
    initials: "BR",
    message:
      "Gunakan ruang ini untuk bertanya tentang materi course. Sertakan nama lesson agar teman dan guru mudah memahami konteksnya.",
    time: "Pesan pembuka",
  },
];

function DiscussionSection({ courseTitle }: { courseTitle: string }) {
  const [posts, setPosts] = useState(initialDiscussion);
  const [message, setMessage] = useState("");

  function submitDiscussion(e: React.FormEvent) {
    e.preventDefault();
    const body = message.trim();
    if (!body) return;
    setPosts((current) => [
      ...current,
      {
        id: crypto.randomUUID(),
        author: "Kamu",
        initials: "KM",
        message: body,
        time: "Baru saja",
      },
    ]);
    setMessage("");
  }

  return (
    <section className="mx-auto flex min-h-[calc(100vh-10rem)] max-w-4xl flex-col">
      <div className="mb-5">
        <h2 className="text-lg font-black text-[var(--foreground)]">
          Diskusi course
        </h2>
        <p className="mt-1 text-[12px] text-[var(--muted-foreground)]">
          {courseTitle} · tanyakan materi atau bantu jawab teman.
        </p>
      </div>

      <div className="min-h-0 flex-1 space-y-4">
        {posts.map((post) => (
          <article key={post.id} className="flex items-start gap-3">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--brand-soft)] text-[10px] font-black text-[var(--brand)]">
              {post.initials}
            </span>
            <div className="min-w-0 flex-1 border-b border-[var(--border)] pb-4">
              <div className="flex items-baseline gap-2">
                <p className="text-[12px] font-black text-[var(--foreground)]">
                  {post.author}
                </p>
                <span className="text-[10px] text-[var(--muted-foreground)]">
                  {post.time}
                </span>
              </div>
              <p className="mt-1 text-[13px] leading-relaxed text-[var(--foreground)]">
                {post.message}
              </p>
            </div>
          </article>
        ))}
      </div>

      <form
        onSubmit={submitDiscussion}
        className="sticky bottom-0 mt-6 border-t border-[var(--border)] bg-[var(--background)] py-4"
      >
        <TextareaField
          label="Tulis pertanyaan atau tanggapan"
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          rows={3}
        />
        <div className="mt-2 flex items-center justify-between gap-3">
          <p className="text-[10px] text-[var(--muted-foreground)]">
            Jaga diskusi tetap relevan dan saling menghargai.
          </p>
          <button
            type="submit"
            disabled={!message.trim()}
            className="inline-flex h-9 shrink-0 items-center gap-2 rounded-xl bg-[var(--primary)] px-4 text-[12px] font-bold text-[var(--primary-foreground)] transition-all hover:opacity-90 active:scale-[0.97] disabled:opacity-40"
          >
            <Send size={13} /> Kirim
          </button>
        </div>
      </form>
    </section>
  );
}

function DocumentPane({ url }: { url: string }) {
  return <DocumentViewer url={url} />;
}

function formatFileSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function AssignmentPane({
  lessonId,
  completed,
  submission,
  onChanged,
}: {
  lessonId: string;
  completed: boolean;
  submission: {
    id: string;
    status: string;
    reviewNote: string | null;
    fileName: string;
    submittedAt: string;
  } | null;
  onChanged: () => void;
}) {
  const { toast } = useToast();
  const [note, setNote] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [file, setFile] = useState<File | null>(null);

  const waiting = submission?.status === "submitted";
  const rejected = submission?.status === "rejected";
  const approved = submission?.status === "approved" || completed;

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!file) return;
    setSubmitting(true);
    const res = await submitAssignment(
      lessonId,
      file,
      note.trim() || undefined,
    );
    setSubmitting(false);
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal mengumpulkan",
        description: res.error.fields?.file ?? res.error.message,
      });
      return;
    }
    toast({
      tone: "success",
      title: "Tugas terkumpul",
      description: "Menunggu review guru.",
    });
    setFile(null);
    setNote("");
    onChanged();
  }

  return (
    <section className="rounded-[1.2rem] border border-[var(--border)] bg-[var(--card)] p-4 shadow-sm md:p-5">
      <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="flex items-start gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-[var(--brand-soft)] text-[var(--brand)]">
            <Upload size={18} />
          </div>
          <div>
            <p className="text-[15px] font-black text-[var(--foreground)]">
              Pengumpulan tugas
            </p>
            <p className="mt-0.5 max-w-xl text-[12px] leading-relaxed text-[var(--muted-foreground)]">
              Upload satu file tugas. Kamu bisa menambahkan catatan singkat agar
              guru lebih mudah mereview.
            </p>
          </div>
        </div>
        <span
          className={cn(
            "inline-flex w-fit items-center gap-1.5 rounded-full px-3 py-1 text-[10px] font-bold",
            approved
              ? "bg-[var(--success-soft)] text-[var(--success)]"
              : waiting
                ? "bg-[var(--warning-soft)] text-[var(--warning)]"
                : rejected
                  ? "bg-[var(--danger-soft)] text-[var(--danger)]"
                  : "bg-[var(--muted)] text-[var(--muted-foreground)]",
          )}
        >
          {approved ? <CheckCircle2 size={12} /> : <Upload size={12} />}
          {approved
            ? "Disetujui"
            : waiting
              ? "Menunggu review"
              : rejected
                ? "Perlu revisi"
                : "Belum dikumpulkan"}
        </span>
      </div>

      {approved && (
        <div className="rounded-2xl border border-[var(--success)]/20 bg-[var(--success-soft)] px-4 py-3 text-[12px] text-[var(--success)]">
          <p className="flex items-center gap-2 font-bold">
            <CheckCircle2 size={15} /> Tugas disetujui — lesson selesai.
          </p>
          {submission && (
            <p className="mt-1 text-[11px] opacity-80">
              File: {submission.fileName}
            </p>
          )}
        </div>
      )}

      {waiting && (
        <div className="rounded-2xl border border-[var(--warning)]/25 bg-[var(--warning-soft)] px-4 py-3 text-[12px] text-[var(--warning)]">
          <p className="font-bold">
            Tugas sudah terkumpul dan sedang menunggu review guru.
          </p>
          <p className="mt-1 text-[11px] opacity-80">
            File: {submission!.fileName}
          </p>
        </div>
      )}

      {rejected && (
        <div className="mb-4 rounded-2xl border border-[var(--danger)]/25 bg-[var(--danger-soft)] px-4 py-3 text-[12px] text-[var(--danger)]">
          <p className="font-bold">
            Dikembalikan oleh guru — perbaiki lalu kumpulkan ulang.
          </p>
          {submission!.reviewNote && (
            <p className="mt-1 leading-relaxed">
              Catatan: {submission!.reviewNote}
            </p>
          )}
        </div>
      )}

      {!approved && !waiting && (
        <form onSubmit={handleSubmit} className="space-y-4">
          <input
            ref={fileRef}
            type="file"
            className="hidden"
            accept=".pdf,.ppt,.pptx,.doc,.docx,.xls,.xlsx,.png,.jpg,.jpeg,.zip"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          />

          <button
            type="button"
            onClick={() => fileRef.current?.click()}
            className={cn(
              "flex w-full flex-col items-center justify-center rounded-2xl border border-dashed px-4 py-6 text-center transition-colors",
              file
                ? "border-[var(--brand)] bg-[var(--brand-soft)]"
                : "border-[var(--border-strong)] bg-[var(--accent)] hover:bg-[var(--muted)]",
            )}
          >
            <span
              className={cn(
                "mb-3 flex h-12 w-12 items-center justify-center rounded-2xl",
                file
                  ? "bg-[var(--card)] text-[var(--brand)]"
                  : "bg-[var(--brand-soft)] text-[var(--brand)]",
              )}
            >
              {file ? <FileText size={22} /> : <Upload size={22} />}
            </span>
            <span className="text-[13px] font-black text-[var(--foreground)]">
              {file ? file.name : "Pilih file tugas"}
            </span>
            <span className="mt-1 text-[11px] text-[var(--muted-foreground)]">
              PDF, PPT, DOC, XLS, gambar, atau ZIP · maks 20MB
            </span>
          </button>

          {file && (
            <div className="flex flex-col gap-2 rounded-2xl border border-[var(--border)] bg-[var(--accent)] px-3 py-3 sm:flex-row sm:items-center sm:justify-between">
              <div className="min-w-0 flex items-center gap-2">
                <FileText size={15} className="shrink-0 text-[var(--brand)]" />
                <div className="min-w-0">
                  <p className="truncate text-[12px] font-bold text-[var(--foreground)]">
                    {file.name}
                  </p>
                  <p className="text-[10px] text-[var(--muted-foreground)]">
                    {formatFileSize(file.size)}
                  </p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => {
                  setFile(null);
                  if (fileRef.current) fileRef.current.value = "";
                }}
                className="h-8 rounded-lg px-3 text-[11px] font-bold text-[var(--muted-foreground)] transition-colors hover:bg-[var(--muted)] hover:text-[var(--foreground)]"
              >
                Ganti file
              </button>
            </div>
          )}

          <TextareaField
            label="Catatan untuk guru (opsional)"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            rows={3}
          />

          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-[11px] leading-relaxed text-[var(--muted-foreground)]">
              Pastikan file final sudah benar sebelum dikumpulkan.
            </p>
            <button
              type="submit"
              disabled={!file || submitting}
              className="inline-flex h-10 items-center justify-center gap-2 rounded-xl bg-[var(--primary)] px-5 text-[12px] font-bold text-[var(--primary-foreground)] shadow-sm transition-all hover:opacity-90 active:scale-[0.97] disabled:cursor-not-allowed disabled:opacity-50"
            >
              {submitting ? (
                <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" />
              ) : (
                <Upload size={14} />
              )}
              Kumpulkan tugas
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
