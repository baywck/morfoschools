"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCRUD } from "@/lib/use-crud";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/lib/auth-provider";
import { gradeSelectOptions } from "@/lib/grade-options";
import { listCourses, createCourse, updateCourse, archiveCourse, publishCourse, type Course } from "@/lib/modules-api";
import { PageShell } from "@/components/layout/page-shell";
import { RowActions } from "@/components/ui/row-actions";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { RightPullSheet } from "@/components/ui/right-pull-sheet";
import { InputField } from "@/components/ui/input-field";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { FileText, Plus, Trash2, Pencil } from "lucide-react";
import { cn } from "@/lib/cn";

export default function CoursesPage() {
  const router = useRouter();
  const { toast } = useToast();
  const { session } = useAuth();
  const gradeOptions = useMemo(() => gradeSelectOptions(session?.effectiveTenant), [session?.effectiveTenant]);

  const crud = useCRUD<Course>({
    name: "Course",
    list: listCourses,
    create: createCourse,
    update: updateCourse,
    archive: archiveCourse,
  });

  const [createForm, setCreateForm] = useState({ title: "", description: "", gradeLevel: "" });
  const [editForm, setEditForm] = useState({ title: "", description: "", gradeLevel: "" });

  function openEdit(course: Course) {
    crud.setEditTarget(course);
    crud.setFieldErrors({});
    setEditForm({ title: course.title, description: course.description || "", gradeLevel: course.gradeLevel || "" });
  }

  async function handleCreate(e: React.SubmitEvent) {
    e.preventDefault();
    const success = await crud.handleCreate({ ...createForm, gradeLevel: createForm.gradeLevel || undefined });
    if (success) setCreateForm({ title: "", description: "", gradeLevel: "" });
  }

  async function handleEdit(e: React.SubmitEvent) {
    e.preventDefault();
    if (!crud.editTarget) return;
    await crud.handleEdit(crud.editTarget.id, {
      title: editForm.title,
      description: editForm.description || undefined,
      // Sent even when empty so clearing the grade actually clears it.
      gradeLevel: editForm.gradeLevel,
    });
  }

  async function handlePublish(id: string) {
    const res = await publishCourse(id);
    if (res.error) {
      toast({ tone: "error", title: "Failed", description: res.error.message });
    } else {
      toast({ tone: "success", title: "Course published" });
      crud.reload();
    }
  }

  return (
    <>
      <PageShell
        title="Courses"
        subtitle="Manage standalone content entities"
        search={{ value: crud.search, onChange: crud.setSearch }}
        onAdd={() => crud.setShowCreate(true)}
        addLabel="New Course"
      >
        {crud.loading ? (
          <div className="space-y-2">
            {[1, 2, 3].map((i) => <Skeleton key={i} className="h-14 w-full" />)}
          </div>
        ) : crud.items.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center">
            <FileText size={24} className="text-[var(--muted-foreground)] mb-2" />
            <p className="text-[13px] font-semibold text-[var(--foreground)]">No courses yet</p>
            <p className="text-[11px] text-[var(--muted-foreground)] mt-1">Create your first course to get started.</p>
          </div>
        ) : (
          <div className="rounded-xl border border-[var(--border)] bg-[var(--card)] overflow-hidden">
            <div className="divide-y divide-[var(--border)]">
              {crud.items.map((item) => (
                <div key={item.id} className={cn("flex items-center gap-3 px-3 py-3 hover:bg-[var(--muted)]/50 transition-colors", item.status === "archived" && "opacity-60")}>
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--muted)] text-[var(--muted-foreground)]">
                    <FileText size={16} />
                  </div>
                  <Link href={`/app/courses/${item.id}`} className="flex-1 min-w-0">
                    <p className="text-[13px] font-medium text-[var(--foreground)] truncate hover:underline">{item.title}</p>
                    {(item.gradeLevel || item.description) && (
                      <p className="text-[11px] text-[var(--muted-foreground)] truncate">
                        {[item.gradeLevel && `Kelas ${item.gradeLevel}`, item.description].filter(Boolean).join(" · ")}
                      </p>
                    )}
                  </Link>
                  <span className={cn(
                    "rounded-md px-2 py-0.5 text-[10px] font-medium capitalize",
                    item.status === "published" ? "bg-[var(--success-soft)] text-[var(--success)]"
                      : item.status === "archived" ? "bg-[var(--muted)] text-[var(--muted-foreground)]"
                      : "bg-[var(--warning-soft)] text-[var(--warning)]"
                  )}>
                    {item.status}
                  </span>
                  <RowActions actions={[
                    { label: "Kelola materi", icon: <FileText size={13} />, onClick: () => router.push(`/app/courses/${item.id}`) },
                    ...(item.status === "draft" ? [{ label: "Edit", icon: <Pencil size={13} />, onClick: () => openEdit(item) }, { label: "Publish", onClick: () => handlePublish(item.id) }] : []),
                    ...(item.status !== "archived" ? [{ label: "Archive", icon: <Trash2 size={13} />, onClick: () => crud.setArchiveTarget(item), variant: "danger" as const }] : []),
                  ]} />
                </div>
              ))}
            </div>
          </div>
        )}
      </PageShell>

      {/* Create Sheet */}
      <RightPullSheet open={crud.showCreate} title="Create Course" onClose={() => crud.setShowCreate(false)}>
        <form onSubmit={handleCreate} className="space-y-3">
          <InputField label="Title" value={createForm.title} onChange={(e) => setCreateForm({ ...createForm, title: e.target.value })} error={crud.fieldErrors.title} />
          <InputField label="Description (optional)" value={createForm.description} onChange={(e) => setCreateForm({ ...createForm, description: e.target.value })} error={crud.fieldErrors.description} />
          <SelectField label="Kelas (opsional)" value={createForm.gradeLevel} options={gradeOptions} onChange={(v) => setCreateForm({ ...createForm, gradeLevel: v })} error={crud.fieldErrors.gradeLevel} />
          <div className="flex gap-2 justify-end pt-3">
            <button type="button" onClick={() => crud.setShowCreate(false)} className="h-8 px-3 rounded-lg text-[12px] font-medium text-[var(--muted-foreground)] hover:bg-[var(--muted)] transition-colors">Cancel</button>
            <button type="submit" disabled={crud.creating} className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] shadow-sm hover:opacity-90 active:scale-[0.97] disabled:opacity-50 transition-all">
              {crud.creating && <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" />}
              <Plus size={14} /> Create
            </button>
          </div>
        </form>
      </RightPullSheet>

      {/* Edit Sheet */}
      <RightPullSheet open={!!crud.editTarget} title="Edit Course" onClose={() => crud.setEditTarget(null)}>
        <form onSubmit={handleEdit} className="space-y-3">
          <InputField label="Title" value={editForm.title} onChange={(e) => setEditForm({ ...editForm, title: e.target.value })} error={crud.fieldErrors.title} />
          <InputField label="Description (optional)" value={editForm.description} onChange={(e) => setEditForm({ ...editForm, description: e.target.value })} error={crud.fieldErrors.description} />
          <SelectField label="Kelas (opsional)" value={editForm.gradeLevel} options={gradeOptions} onChange={(v) => setEditForm({ ...editForm, gradeLevel: v })} error={crud.fieldErrors.gradeLevel} />
          <div className="flex gap-2 justify-end pt-3">
            <button type="button" onClick={() => crud.setEditTarget(null)} className="h-8 px-3 rounded-lg text-[12px] font-medium text-[var(--muted-foreground)] hover:bg-[var(--muted)] transition-colors">Cancel</button>
            <button type="submit" disabled={crud.editing} className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] shadow-sm hover:opacity-90 active:scale-[0.97] disabled:opacity-50 transition-all">
              {crud.editing ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" /> : "Save Changes"}
            </button>
          </div>
        </form>
      </RightPullSheet>

      {/* Archive Confirm */}
      <ConfirmDialog
        open={!!crud.archiveTarget}
        title="Archive Course"
        description={`Are you sure you want to archive "${crud.archiveTarget?.title}"?`}
        confirmLabel="Archive"
        destructive
        loading={crud.archiving}
        onConfirm={() => crud.archiveTarget && crud.handleArchive(crud.archiveTarget.id)}
        onCancel={() => crud.setArchiveTarget(null)}
      />
    </>
  );
}
