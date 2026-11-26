"use client";

import { use, useCallback, useEffect, useMemo, useState } from "react";
import { useToast } from "@/components/ui/toast";
import { usePrompt } from "@/components/ui/prompt-dialog";
import {
  createCourseLesson,
  createCourseModule,
  deleteCourseLesson,
  deleteCourseModule,
  deleteCourseResource,
  getCourseDetail,
  publishCourse,
  unpublishCourse,
  reorderCourse,
  updateCourseModule,
  type CourseDetail,
  type CourseLesson,
} from "@/lib/modules-api";
import { PageShell } from "@/components/layout/page-shell";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { IconButton } from "@/components/ui/icon-button";
import {
  LessonEditor,
  lessonTypeIcon,
} from "@/components/courses/lesson-editor";
import { SubmissionsPanel } from "@/components/courses/submissions-panel";
import { ResourcesPanel } from "@/components/courses/resources-panel";
import {
  SortableItems,
  SortableNode,
  TreeDnd,
  type TreeContainer,
} from "@/components/ui/tree-dnd";
import {
  BookOpen,
  Inbox,
  Layers,
  Paperclip,
  Pencil,
  Plus,
  Send,
  Trash2,
  Undo2,
} from "lucide-react";
import { cn } from "@/lib/cn";

interface PageProps {
  params: Promise<{ id: string }>;
}

type WorkspaceTab = "materi" | "resources" | "pengumpulan";

function statusTone(status: string) {
  if (status === "published")
    return "bg-[var(--success-soft)] text-[var(--success)]";
  if (status === "archived")
    return "bg-[var(--muted)] text-[var(--muted-foreground)]";
  return "bg-[var(--warning-soft)] text-[var(--warning)]";
}

export default function CourseBuilderPage({ params }: PageProps) {
  const { id: courseId } = use(params);
  const { toast } = useToast();
  const prompt = usePrompt();

  const [course, setCourse] = useState<CourseDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [tab, setTab] = useState<WorkspaceTab>("materi");
  const [selectedLessonId, setSelectedLessonId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<{
    kind: "module" | "lesson" | "resource";
    id: string;
    title: string;
  } | null>(null);
  const [showUnpublish, setShowUnpublish] = useState(false);
  const [unpublishing, setUnpublishing] = useState(false);

  const reload = useCallback(async () => {
    const res = await getCourseDetail(courseId);
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal memuat course",
        description: res.error.message,
      });
      setLoading(false);
      return;
    }
    setCourse(res.data!);
    setLoading(false);
  }, [courseId, toast]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const selectedLesson: CourseLesson | null = useMemo(() => {
    if (!course || !selectedLessonId) return null;
    for (const m of course.modules) {
      const found = m.lessons.find((l) => l.id === selectedLessonId);
      if (found) return found;
    }
    return null;
  }, [course, selectedLessonId]);

  // Server locks ALL builder mutations (modules/lessons/resources/uploads/
  // reorder) outside draft — mirror it exactly so users never hit 409s.
  const canWrite = course?.status === "draft";

  async function handlePublish() {
    const res = await publishCourse(courseId);
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal publish",
        description: res.error.message,
      });
      return;
    }
    toast({ tone: "success", title: "Course dipublikasikan" });
    void reload();
  }

  async function handleUnpublish() {
    setUnpublishing(true);
    const res = await unpublishCourse(courseId);
    setUnpublishing(false);
    if (res.error) {
      toast({
        tone: "error",
        title: "Tidak bisa unpublish",
        description: res.error.message,
      });
      return;
    }
    setShowUnpublish(false);
    toast({ tone: "success", title: "Course kembali ke draft" });
    void reload();
  }

  async function handleAddModule() {
    const title = await prompt({
      title: "Modul baru",
      label: "Judul modul",
      placeholder: "mis. Bab 1 — Pengantar",
    });
    if (!title) return;
    const res = await createCourseModule(courseId, { title });
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal membuat modul",
        description: res.error.message,
      });
      return;
    }
    void reload();
  }

  async function handleRenameModule(id: string, current: string) {
    const title = await prompt({
      title: "Ubah judul modul",
      label: "Judul modul",
      defaultValue: current,
    });
    if (!title || title === current) return;
    const res = await updateCourseModule(id, { title });
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal mengubah modul",
        description: res.error.message,
      });
      return;
    }
    void reload();
  }

  async function handleAddLesson(moduleId: string) {
    const title = await prompt({
      title: "Lesson baru",
      label: "Judul lesson",
      placeholder: "mis. Video Pengantar",
    });
    if (!title) return;
    const res = await createCourseLesson(moduleId, {
      title,
      contentType: "text",
    });
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal membuat lesson",
        description: res.error.message,
      });
      return;
    }
    if (res.data) setSelectedLessonId(res.data.id);
    void reload();
  }

  async function handleDelete() {
    if (!deleteTarget || !course) return;
    const { kind, id } = deleteTarget;
    const res =
      kind === "module"
        ? await deleteCourseModule(id)
        : kind === "lesson"
          ? await deleteCourseLesson(id)
          : await deleteCourseResource(id);
    setDeleteTarget(null);
    if (res.error) {
      toast({
        tone: "error",
        title: "Gagal menghapus",
        description: res.error.message,
      });
      return;
    }
    if (kind === "lesson" && selectedLessonId === id) setSelectedLessonId(null);
    void reload();
  }

  // Drag-and-drop tree (modules + cross-module lesson moves, same pattern as
  // exam questions), committed whole through the one-shot reorder endpoint.
  const [tree, setTree] = useState<TreeContainer[]>([]);
  useEffect(() => {
    setTree(
      (course?.modules ?? []).map((m) => ({
        id: m.id,
        itemIds: m.lessons.map((l) => l.id),
      })),
    );
  }, [course]);
  const moduleById = useMemo(
    () => new Map((course?.modules ?? []).map((m) => [m.id, m])),
    [course],
  );
  const lessonById = useMemo(() => {
    const map = new Map<string, CourseLesson>();
    for (const m of course?.modules ?? [])
      for (const l of m.lessons) map.set(l.id, l);
    return map;
  }, [course]);

  async function commitTree(t: TreeContainer[]) {
    if (!course) return;
    const original = JSON.stringify(
      course.modules.map((m) => ({
        id: m.id,
        itemIds: m.lessons.map((l) => l.id),
      })),
    );
    if (JSON.stringify(t) === original) return;
    const res = await reorderCourse(
      courseId,
      t.map((c) => ({ id: c.id, lessonIds: c.itemIds })),
    );
    if (res.error)
      toast({
        tone: "error",
        title: "Gagal mengurutkan",
        description: res.error.message,
      });
    void reload();
  }

  if (loading) {
    return (
      <PageShell title="Course" back={{ href: "/app/courses" }}>
        <div className="space-y-2">
          {[1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-16 w-full" />
          ))}
        </div>
      </PageShell>
    );
  }
  if (!course) {
    return (
      <PageShell title="Course" back={{ href: "/app/courses" }}>
        <p className="text-[12px] text-[var(--muted-foreground)]">
          Course tidak ditemukan.
        </p>
      </PageShell>
    );
  }

  return (
    <>
      <PageShell
        title={course.title}
        back={{ href: "/app/courses" }}
        actions={
          <>
            {course.status === "published" && (
              <button
                type="button"
                onClick={() => setShowUnpublish(true)}
                disabled={unpublishing}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--background)] px-3 text-[12px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {unpublishing ? (
                  <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" />
                ) : (
                  <Undo2 size={14} />
                )}{" "}
                Unpublish
              </button>
            )}
            {canWrite && course.status === "draft" && (
              <button
                onClick={() => void handlePublish()}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] shadow-sm transition-all hover:opacity-90 active:scale-[0.97]"
              >
                <Send size={14} /> Publish
              </button>
            )}
          </>
        }
      >
        <div className="mb-4 flex flex-wrap items-center gap-2">
          <span
            className={cn(
              "rounded-md px-2 py-0.5 text-[10px] font-medium capitalize",
              statusTone(course.status),
            )}
          >
            {course.status}
          </span>
          {course.gradeLevel && (
            <span className="rounded-md bg-[var(--muted)] px-2 py-0.5 text-[10px] font-medium text-[var(--muted-foreground)]">
              Kelas {course.gradeLevel}
            </span>
          )}
          <span className="text-[11px] text-[var(--muted-foreground)]">
            {course.modules.length} modul ·{" "}
            {course.modules.reduce((n, m) => n + m.lessons.length, 0)} lesson
          </span>
        </div>

        {!canWrite && (
          <div className="mb-4 rounded-xl border border-[var(--border)] bg-[var(--accent)] px-4 py-3 text-[11px] text-[var(--muted-foreground)]">
            {course.status === "published"
              ? "Course sudah dipublikasikan — struktur dan materi terkunci (hanya baca). Klik Unpublish untuk mengembalikan ke draft dan mengedit."
              : "Course diarsip — hanya baca."}
          </div>
        )}

        <div className="mb-4 flex items-center gap-1 rounded-xl bg-[var(--muted)] p-1">
          <TabButton
            active={tab === "materi"}
            icon={<Layers size={14} />}
            label="Materi"
            onClick={() => setTab("materi")}
          />
          <TabButton
            active={tab === "resources"}
            icon={<Paperclip size={14} />}
            label="Resources"
            onClick={() => setTab("resources")}
          />
          <TabButton
            active={tab === "pengumpulan"}
            icon={<Inbox size={14} />}
            label="Pengumpulan Tugas"
            onClick={() => setTab("pengumpulan")}
          />
        </div>

        {tab === "materi" && (
          <TreeDnd
            tree={tree}
            onTreeChange={setTree}
            onCommit={(t) => void commitTree(t)}
          >
            <div className="space-y-3">
              {course.modules.length === 0 && (
                <div className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-8 text-center">
                  <BookOpen
                    size={22}
                    className="mb-2 text-[var(--muted-foreground)]"
                  />
                  <p className="text-[13px] font-semibold text-[var(--foreground)]">
                    Belum ada modul
                  </p>
                  <p className="mt-1 text-[11px] text-[var(--muted-foreground)]">
                    Susun materi sebagai modul berisi lesson.
                  </p>
                </div>
              )}
              {tree.map((c, mi) => {
                const m = moduleById.get(c.id);
                if (!m) return null;
                return (
                  <SortableNode
                    key={c.id}
                    id={`c:${c.id}`}
                    disabled={!canWrite}
                  >
                    {(moduleHandle) => (
                      <section className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
                        <div className="flex items-center gap-3 border-b border-[var(--border)] bg-[var(--accent)] px-4 py-3">
                          {moduleHandle}
                          <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-[var(--brand-soft)] text-[11px] font-bold text-[var(--brand)]">
                            {mi + 1}
                          </span>
                          <div className="min-w-0 flex-1">
                            <p className="truncate text-[13px] font-semibold text-[var(--foreground)]">
                              {m.title}
                            </p>
                            <p className="text-[10px] text-[var(--muted-foreground)]">
                              {c.itemIds.length} lesson
                            </p>
                          </div>
                          {canWrite && (
                            <div className="flex items-center gap-1">
                              <IconButton
                                title="Ubah judul"
                                onClick={() =>
                                  void handleRenameModule(m.id, m.title)
                                }
                              >
                                <Pencil size={13} />
                              </IconButton>
                              <IconButton
                                title="Hapus modul"
                                danger
                                onClick={() =>
                                  setDeleteTarget({
                                    kind: "module",
                                    id: m.id,
                                    title: m.title,
                                  })
                                }
                              >
                                <Trash2 size={13} />
                              </IconButton>
                            </div>
                          )}
                        </div>
                        <SortableItems itemIds={c.itemIds}>
                          <div className="divide-y divide-[var(--border)]">
                            {c.itemIds.map((lessonId) => {
                              const l = lessonById.get(lessonId);
                              if (!l) return null;
                              return (
                                <SortableNode
                                  key={lessonId}
                                  id={`i:${lessonId}`}
                                  disabled={!canWrite}
                                  className="bg-[var(--card)]"
                                >
                                  {(handle) => (
                                    <div>
                                      <div
                                        className={cn(
                                          "flex cursor-pointer items-center gap-3 px-4 py-3 transition-colors hover:bg-[var(--muted)]/50",
                                          selectedLessonId === l.id &&
                                            "bg-[var(--brand-soft)]/60",
                                        )}
                                        onClick={() =>
                                          setSelectedLessonId(
                                            selectedLessonId === l.id
                                              ? null
                                              : l.id,
                                          )
                                        }
                                      >
                                        <span
                                          onClick={(e) => e.stopPropagation()}
                                        >
                                          {handle}
                                        </span>
                                        <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-[var(--muted)] text-[var(--muted-foreground)]">
                                          {lessonTypeIcon(l.contentType)}
                                        </span>
                                        <div className="min-w-0 flex-1">
                                          <p className="truncate text-[12px] font-medium text-[var(--foreground)]">
                                            {l.title}
                                          </p>
                                          <p className="text-[10px] capitalize text-[var(--muted-foreground)]">
                                            {l.contentType.replace("_", " ")} ·{" "}
                                            {l.completionMode.replace("_", " ")}
                                          </p>
                                        </div>
                                        {canWrite && (
                                          <span
                                            className="flex items-center gap-1"
                                            onClick={(e) => e.stopPropagation()}
                                          >
                                            <IconButton
                                              title="Hapus lesson"
                                              danger
                                              onClick={() =>
                                                setDeleteTarget({
                                                  kind: "lesson",
                                                  id: l.id,
                                                  title: l.title,
                                                })
                                              }
                                            >
                                              <Trash2 size={12} />
                                            </IconButton>
                                          </span>
                                        )}
                                      </div>
                                      {selectedLessonId === l.id && (
                                        <LessonEditor
                                          courseId={courseId}
                                          lesson={l}
                                          canWrite={canWrite}
                                          onSaved={() => void reload()}
                                        />
                                      )}
                                    </div>
                                  )}
                                </SortableNode>
                              );
                            })}
                            {canWrite && (
                              <button
                                type="button"
                                onClick={() => void handleAddLesson(m.id)}
                                className="flex w-full items-center gap-1.5 px-4 py-3 text-[11px] font-medium text-[var(--brand)] transition-colors hover:bg-[var(--muted)]/50"
                              >
                                <Plus size={12} /> Tambah lesson
                              </button>
                            )}
                          </div>
                        </SortableItems>
                      </section>
                    )}
                  </SortableNode>
                );
              })}
              {canWrite && (
                <button
                  type="button"
                  onClick={() => void handleAddModule()}
                  className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl border border-dashed border-[var(--border-strong)] text-[12px] font-medium text-[var(--muted-foreground)] transition-colors hover:bg-[var(--muted)]"
                >
                  <Plus size={14} /> Tambah modul
                </button>
              )}
            </div>
          </TreeDnd>
        )}

        {tab === "resources" && (
          <ResourcesPanel
            courseId={courseId}
            resources={course.resources}
            canWrite={canWrite}
            onChanged={() => void reload()}
            onDelete={(id, title) =>
              setDeleteTarget({ kind: "resource", id, title })
            }
          />
        )}

        {tab === "pengumpulan" && <SubmissionsPanel courseId={courseId} />}
      </PageShell>

      <ConfirmDialog
        open={showUnpublish}
        title="Kembalikan ke draft?"
        description="Struktur course bisa diedit lagi setelah kembali ke draft, lalu publish ulang setelah selesai. Course yang sedang dipakai program terpublikasi tidak bisa di-unpublish."
        confirmLabel={unpublishing ? "Memproses..." : "Unpublish"}
        loading={unpublishing}
        onConfirm={() => void handleUnpublish()}
        onCancel={() => !unpublishing && setShowUnpublish(false)}
      />

      <ConfirmDialog
        open={!!deleteTarget}
        title={
          deleteTarget?.kind === "module"
            ? "Hapus modul?"
            : deleteTarget?.kind === "lesson"
              ? "Hapus lesson?"
              : "Hapus resource?"
        }
        description={
          deleteTarget?.kind === "module"
            ? `"${deleteTarget?.title}" beserta seluruh lesson di dalamnya akan dihapus.`
            : `"${deleteTarget?.title}" akan dihapus.`
        }
        confirmLabel="Hapus"
        destructive
        onConfirm={() => void handleDelete()}
        onCancel={() => setDeleteTarget(null)}
      />
    </>
  );
}

function TabButton({
  active,
  icon,
  label,
  onClick,
}: {
  active: boolean;
  icon: React.ReactNode;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "inline-flex h-9 flex-1 items-center justify-center gap-2 rounded-lg text-[12px] font-semibold transition-all",
        active
          ? "bg-[var(--card)] text-[var(--foreground)] shadow-sm"
          : "text-[var(--muted-foreground)] hover:bg-[var(--card)]/70 hover:text-[var(--foreground)]",
      )}
    >
      {icon}
      {label}
    </button>
  );
}
