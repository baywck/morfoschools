"use client";

/** ResourcesPanel — course-level attachments (files on R2 or links). */

import { useState } from "react";
import { useToast } from "@/components/ui/toast";
import { createCourseResource, uploadCourseFile, type CourseDetail } from "@/lib/modules-api";
import { InputField } from "@/components/ui/input-field";
import { IconButton } from "@/components/ui/icon-button";
import { Paperclip, Plus, Trash2 } from "lucide-react";

export function ResourcesPanel({
  courseId,
  resources,
  canWrite,
  onChanged,
  onDelete,
}: {
  courseId: string;
  resources: CourseDetail["resources"];
  canWrite: boolean;
  onChanged: () => void;
  onDelete: (id: string, title: string) => void;
}) {
  const { toast } = useToast();
  const [form, setForm] = useState({ title: "", url: "" });
  const [uploading, setUploading] = useState(false);
  const [savingLink, setSavingLink] = useState(false);

  async function addLink(e: React.SubmitEvent) {
    e.preventDefault();
    if (!form.title.trim() || !form.url.trim()) return;
    setSavingLink(true);
    const res = await createCourseResource(courseId, { title: form.title.trim(), resourceType: "link", url: form.url.trim() });
    setSavingLink(false);
    if (res.error) {
      toast({ tone: "error", title: "Gagal menambah resource", description: Object.values(res.error.fields ?? {})[0] ?? res.error.message });
      return;
    }
    setForm({ title: "", url: "" });
    onChanged();
  }

  async function addFile(file: File) {
    setUploading(true);
    const up = await uploadCourseFile(courseId, file, "document");
    if (up.error) {
      setUploading(false);
      toast({ tone: "error", title: "Upload gagal", description: up.error.message });
      return;
    }
    const res = await createCourseResource(courseId, {
      title: file.name,
      resourceType: "file",
      url: up.data!.url,
      fileSize: up.data!.fileSize,
      mimeType: up.data!.mimeType,
    });
    setUploading(false);
    if (res.error) {
      toast({ tone: "error", title: "Gagal menambah resource", description: res.error.message });
      return;
    }
    onChanged();
  }

  return (
    <div className="max-w-2xl rounded-xl border border-[var(--border)] bg-[var(--card)] p-4">
      <p className="mb-3 text-[11px] text-[var(--muted-foreground)]">Lampiran pendukung course — file atau tautan yang bisa diunduh siswa dari halaman course.</p>
      <div className="space-y-4">
        {canWrite && (
          <>
            <label className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--background)] px-3 text-[12px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)]">
              {uploading ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" /> : <Plus size={14} />}
              {uploading ? "Mengunggah…" : "Upload file (PDF/PPT/Docs)"}
              <input
                type="file"
                className="hidden"
                accept=".pdf,.ppt,.pptx,.doc,.docx,.xls,.xlsx"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) void addFile(f);
                  e.target.value = "";
                }}
              />
            </label>
            <form onSubmit={addLink} className="space-y-2 rounded-lg border border-[var(--border)] bg-[var(--accent)] p-3">
              <InputField label="Judul tautan" value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
              <InputField label="URL" value={form.url} onChange={(e) => setForm({ ...form, url: e.target.value })} />
              <button
                type="submit"
                disabled={savingLink}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] shadow-sm hover:opacity-90 disabled:opacity-50"
              >
                <Plus size={14} /> Tambah tautan
              </button>
            </form>
          </>
        )}
        {resources.length === 0 ? (
          <p className="text-[12px] text-[var(--muted-foreground)]">Belum ada resource.</p>
        ) : (
          <div className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">
            {resources.map((res) => (
              <div key={res.id} className="flex items-center gap-2 px-3 py-2">
                <Paperclip size={13} className="shrink-0 text-[var(--muted-foreground)]" />
                <a href={res.url} target="_blank" rel="noreferrer" className="min-w-0 flex-1 truncate text-[12px] text-[var(--foreground)] hover:underline">
                  {res.title}
                </a>
                {canWrite && (
                  <IconButton title="Hapus resource" danger onClick={() => onDelete(res.id, res.title)}>
                    <Trash2 size={12} />
                  </IconButton>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
