"use client";

/**
 * LessonEditor — expanded lesson editor inside the course curriculum. Edits:
 * title, content type, type-specific content (text/video/document/link/
 * assignment), and the LearnDash-style completion rule (manual / timer /
 * video_end + hide controls). Saves via one PATCH per save click.
 */

import { useEffect, useRef, useState } from "react";
import { useToast } from "@/components/ui/toast";
import {
  checkDocumentUrl,
  getVideoMeta,
  updateCourseLesson,
  uploadCourseFile,
  type CourseLesson,
  type LessonCompletionMode,
  type LessonContentType,
  type VideoMeta,
} from "@/lib/modules-api";
import { youtubeVideoId } from "@/components/courses/lesson-video";
import { DocumentViewer, isPdfUrl } from "@/components/courses/document-viewer";
import { cn } from "@/lib/cn";
import { InputField } from "@/components/ui/input-field";
import { SelectField } from "@/components/ui/select-field";
import { ToggleSwitch } from "@/components/ui/toggle-switch";
import { RichEditor } from "@/components/ui/rich-editor";
import { ExternalLink, FileText, Film, Link2, Paperclip, Pencil, Play, Save, Upload, Youtube } from "lucide-react";

const contentTypeOptions: { value: LessonContentType; label: string }[] = [
  { value: "text", label: "Teks / Bacaan" },
  { value: "video", label: "Video" },
  { value: "document", label: "Dokumen (PDF/PPT/Docs)" },
  { value: "link", label: "Tautan eksternal" },
  { value: "assignment", label: "Tugas (upload siswa)" },
];

export function lessonTypeIcon(type: LessonContentType, size = 13) {
  switch (type) {
    case "video":
      return <Film size={size} />;
    case "document":
      return <Paperclip size={size} />;
    case "link":
      return <Link2 size={size} />;
    case "assignment":
      return <Upload size={size} />;
    default:
      return <FileText size={size} />;
  }
}

function formatDuration(totalSeconds: number) {
  const h = Math.floor(totalSeconds / 3600);
  const m = Math.floor((totalSeconds % 3600) / 60);
  const s = totalSeconds % 60;
  if (h > 0) return `${h} jam ${m} mnt`;
  if (m > 0) return `${m} mnt ${s} dtk`;
  return `${s} dtk`;
}

/**
 * VideoSource — YouTube-aware source picker. With a URL set it renders a
 * rich preview card (thumbnail, click-to-play inline, judul/channel/durasi
 * via backend video-meta proxy) and hides editing behind "Ubah video".
 */
function VideoSource({ url, canWrite, error, onChange }: { url: string; canWrite: boolean; error?: string; onChange: (url: string) => void }) {
  const [editing, setEditing] = useState(!url);
  const [draftUrl, setDraftUrl] = useState(url);
  const [meta, setMeta] = useState<VideoMeta | null>(null);
  const [metaLoading, setMetaLoading] = useState(false);
  const [playing, setPlaying] = useState(false);
  const ytId = youtubeVideoId(url);

  useEffect(() => {
    setEditing(!url);
    setDraftUrl(url);
    setPlaying(false);
  }, [url]);

  useEffect(() => {
    if (!ytId) { setMeta(null); return; }
    let cancelled = false;
    setMetaLoading(true);
    void getVideoMeta(url).then((r) => {
      if (cancelled) return;
      setMetaLoading(false);
      setMeta(r.error ? { videoId: ytId } : r.data!);
    });
    return () => { cancelled = true; };
  }, [url, ytId]);

  if (editing || !url) {
    return (
      <div className="space-y-2">
        <InputField
          label="YouTube atau URL video"
          value={draftUrl}
          disabled={!canWrite}
          error={error}
          helperText="Tempel link YouTube (disarankan) atau URL video langsung. Upload video ke R2 belum diaktifkan."
          onChange={(e) => setDraftUrl(e.target.value)}
        />
        <div className="flex gap-2">
          <button
            type="button"
            disabled={!canWrite || !draftUrl.trim()}
            onClick={() => { onChange(draftUrl.trim()); setEditing(false); }}
            className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] disabled:opacity-50"
          >
            Terapkan
          </button>
          {url && (
            <button type="button" onClick={() => { setDraftUrl(url); setEditing(false); }} className="h-8 rounded-lg border border-[var(--border)] px-3 text-[12px] font-medium hover:bg-[var(--muted)]">
              Batal
            </button>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
      <div className="relative aspect-video w-full bg-black">
        {ytId ? (
          playing ? (
            <iframe
              src={`https://www.youtube-nocookie.com/embed/${ytId}?autoplay=1&rel=0`}
              className="absolute inset-0 h-full w-full"
              allow="autoplay; encrypted-media; picture-in-picture"
              allowFullScreen
              title={meta?.title ?? "Video preview"}
            />
          ) : (
            <button type="button" onClick={() => setPlaying(true)} className="group absolute inset-0 h-full w-full" title="Putar preview">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={meta?.thumbnailUrl ?? `https://i.ytimg.com/vi/${ytId}/hqdefault.jpg`} alt="" className="h-full w-full object-cover opacity-90 transition-opacity group-hover:opacity-100" />
              <span className="absolute inset-0 flex items-center justify-center">
                <span className="flex h-12 w-12 items-center justify-center rounded-full bg-black/60 text-white shadow-lg transition-transform group-hover:scale-110">
                  <Play size={20} className="ml-0.5 fill-current" />
                </span>
              </span>
              {meta?.durationSeconds != null && (
                <span className="absolute bottom-2 right-2 rounded bg-black/75 px-1.5 py-0.5 text-[10px] font-semibold text-white">
                  {formatDuration(meta.durationSeconds)}
                </span>
              )}
            </button>
          )
        ) : (
          <video src={url} controls preload="metadata" className="absolute inset-0 h-full w-full" />
        )}
      </div>
      <div className="flex items-start gap-3 px-3 py-2.5">
        <span className="mt-0.5 shrink-0 text-[var(--muted-foreground)]">{ytId ? <Youtube size={16} className="text-[#FF0000]" /> : <Film size={15} />}</span>
        <div className="min-w-0 flex-1">
          <p className="truncate text-[12px] font-semibold text-[var(--foreground)]">
            {metaLoading ? "Memuat info video…" : meta?.title ?? url}
          </p>
          <p className="truncate text-[10px] text-[var(--muted-foreground)]">
            {ytId
              ? [meta?.authorName, meta?.durationSeconds != null ? formatDuration(meta.durationSeconds) : null, "YouTube"].filter(Boolean).join(" · ")
              : "Video langsung dari URL"}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <a href={url} target="_blank" rel="noreferrer" title="Buka di tab baru" className="rounded-lg p-1.5 text-[var(--muted-foreground)] hover:bg-[var(--muted)]">
            <ExternalLink size={13} />
          </a>
          {canWrite && (
            <button type="button" onClick={() => { setDraftUrl(url); setEditing(true); }} className="inline-flex h-7 items-center gap-1 rounded-lg border border-[var(--border)] px-2 text-[11px] font-medium hover:bg-[var(--muted)]">
              <Pencil size={11} /> Ubah video
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

/**
 * DocumentSource — source picker for document lessons. Upload vs direct URL
 * are exclusive tabs; once a document is set the section collapses to a
 * preview with an Edit action. Direct URLs are verified reachable through
 * the backend probe before being applied — unreachable URLs revert.
 */
function DocumentSource({ courseId, url, canWrite, error, onChange }: { courseId: string; url: string; canWrite: boolean; error?: string; onChange: (url: string) => void }) {
  const { toast } = useToast();
  const [editing, setEditing] = useState(!url);
  const [tab, setTab] = useState<"upload" | "url">("upload");
  const [draftUrl, setDraftUrl] = useState(url);
  const [uploading, setUploading] = useState(false);
  const [checking, setChecking] = useState(false);
  const fileRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    setEditing(!url);
    setDraftUrl(url);
  }, [url]);

  async function upload(file: File) {
    setUploading(true);
    const res = await uploadCourseFile(courseId, file, "document");
    setUploading(false);
    if (res.error) {
      toast({ tone: "error", title: "Upload gagal", description: res.error.message });
      return;
    }
    onChange(res.data!.url);
    toast({ tone: "success", title: "File terunggah", description: "Klik Simpan lesson untuk menerapkan." });
  }

  async function applyUrl() {
    const u = draftUrl.trim();
    if (!u) return;
    setChecking(true);
    const res = await checkDocumentUrl(u);
    setChecking(false);
    if (res.error || !res.data?.ok) {
      toast({ tone: "error", title: "Dokumen tidak bisa diakses", description: "URL tidak dapat dijangkau publik — perubahan dibatalkan." });
      setDraftUrl(url);
      return;
    }
    onChange(u);
    setEditing(false);
  }

  if (!editing && url) {
    return (
      <div className="space-y-2">
        <div className="flex items-center gap-2">
          <Paperclip size={13} className="shrink-0 text-[var(--muted-foreground)]" />
          <p className="min-w-0 flex-1 truncate text-[11px] text-[var(--muted-foreground)]">{decodeURIComponent(url.split("/").pop()?.split("?")[0] ?? url)}</p>
          <a href={url} target="_blank" rel="noreferrer" title="Buka di tab baru" className="rounded-lg p-1.5 text-[var(--muted-foreground)] hover:bg-[var(--muted)]">
            <ExternalLink size={13} />
          </a>
          {canWrite && (
            <button type="button" onClick={() => { setDraftUrl(url); setEditing(true); }} className="inline-flex h-7 items-center gap-1 rounded-lg border border-[var(--border)] px-2 text-[11px] font-medium hover:bg-[var(--muted)]">
              <Pencil size={11} /> Edit
            </button>
          )}
        </div>
        <DocumentViewer url={url} height="420px" />
      </div>
    );
  }

  return (
    <div className="space-y-2.5">
      <div className="flex w-fit gap-1 rounded-lg bg-[var(--muted)] p-1">
        {(["upload", "url"] as const).map((t) => (
          <button key={t} type="button" onClick={() => setTab(t)} className={cn("h-7 rounded-md px-3 text-[11px] font-semibold transition-all", tab === t ? "bg-[var(--card)] text-[var(--foreground)] shadow-sm" : "text-[var(--muted-foreground)] hover:bg-[var(--card)]/60")}>
            {t === "upload" ? "Upload file" : "URL langsung"}
          </button>
        ))}
      </div>

      {tab === "upload" ? (
        <div>
          <input
            ref={fileRef}
            type="file"
            className="hidden"
            accept=".pdf,.ppt,.pptx,.doc,.docx,.xls,.xlsx"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) void upload(f);
              e.target.value = "";
            }}
          />
          <button
            type="button"
            disabled={!canWrite || uploading}
            onClick={() => fileRef.current?.click()}
            className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--background)] px-3 text-[12px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)] disabled:opacity-50"
          >
            {uploading ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" /> : <Upload size={14} />}
            {uploading ? "Mengunggah…" : url ? "Re-upload dokumen (maks 50MB)" : "Upload dokumen (maks 50MB)"}
          </button>
        </div>
      ) : (
        <div className="space-y-2">
          <InputField label="URL dokumen publik (PDF/PPT/Docs)" value={draftUrl} disabled={!canWrite} error={error} onChange={(e) => setDraftUrl(e.target.value)} />
          <button
            type="button"
            disabled={!canWrite || checking || !draftUrl.trim()}
            onClick={() => void applyUrl()}
            className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] disabled:opacity-50"
          >
            {checking ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" /> : null}
            {checking ? "Memeriksa akses…" : "Terapkan"}
          </button>
        </div>
      )}

      {url && (
        <button type="button" onClick={() => { setEditing(false); setDraftUrl(url); }} className="h-7 rounded-lg px-2 text-[11px] font-medium text-[var(--muted-foreground)] hover:bg-[var(--muted)]">
          Batal
        </button>
      )}
    </div>
  );
}

/**
 * ModeList — completion rules as an always-visible selected list instead of
 * a dropdown, so teachers see every option and the active one at a glance.
 */
function ModeList({ options, value, disabled, onChange }: { options: { value: LessonCompletionMode; label: string; desc: string }[]; value: LessonCompletionMode; disabled?: boolean; onChange: (v: LessonCompletionMode) => void }) {
  return (
    <div className="space-y-1.5">
      {options.map((o) => {
        const active = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            disabled={disabled}
            onClick={() => onChange(o.value)}
            className={cn(
              "flex w-full items-start gap-2.5 rounded-lg border px-3 py-2 text-left transition-colors",
              active ? "border-[var(--brand)] bg-[var(--brand-soft)]/60" : "border-[var(--border)] bg-[var(--card)] hover:bg-[var(--muted)]/50",
              disabled && "cursor-default opacity-70",
            )}
          >
            <span aria-hidden className={cn("mt-0.5 flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full border-2", active ? "border-[var(--brand)]" : "border-[var(--border-strong)]")}>
              {active && <span className="h-1.5 w-1.5 rounded-full bg-[var(--brand)]" />}
            </span>
            <span className="min-w-0">
              <p className={cn("text-[12px] font-medium", active ? "text-[var(--brand)]" : "text-[var(--foreground)]")}>{o.label}</p>
              <p className="text-[10px] leading-relaxed text-[var(--muted-foreground)]">{o.desc}</p>
            </span>
          </button>
        );
      })}
    </div>
  );
}

interface LessonEditorProps {
  courseId: string;
  lesson: CourseLesson;
  canWrite: boolean;
  onSaved: () => void;
}

export function LessonEditor({ courseId, lesson, canWrite, onSaved }: LessonEditorProps) {
  const { toast } = useToast();
  const [form, setForm] = useState(() => toForm(lesson));
  const [saving, setSaving] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});

  useEffect(() => {
    setForm(toForm(lesson));
    setErrors({});
  }, [lesson]);

  // Normalize legacy state: smart scroll detector without a PDF cannot run.
  useEffect(() => {
    if (form.completionMode === "read_through" && (form.contentType !== "document" || !isPdfUrl(form.contentUrl))) {
      setForm((f) => ({ ...f, completionMode: "manual" }));
    }
  }, [form.completionMode, form.contentType, form.contentUrl]);

  function toForm(l: CourseLesson) {
    return {
      title: l.title,
      contentType: l.contentType,
      content: l.content ?? "",
      contentUrl: l.contentUrl ?? "",
      completionMode: l.completionMode,
      minViewMinutes: l.minViewMinutes ? String(l.minViewMinutes) : "",
      hideVideoControls: l.hideVideoControls,
    };
  }

  async function handleSave() {
    const minView = form.minViewMinutes ? parseInt(form.minViewMinutes, 10) : undefined;
    if (form.completionMode === "timer" && (!minView || minView < 1)) {
      setErrors({ minViewMinutes: "Wajib diisi (menit ≥ 1) untuk mode timer" });
      return;
    }
    setErrors({});
    setSaving(true);
    const res = await updateCourseLesson(lesson.id, {
      title: form.title,
      contentType: form.contentType,
      content: form.content,
      contentUrl: form.contentUrl,
      completionMode: form.completionMode,
      ...(minView ? { minViewMinutes: minView } : {}),
      hideVideoControls: form.hideVideoControls,
    });
    setSaving(false);
    if (res.error) {
      if (res.error.fields) setErrors(res.error.fields);
      toast({ tone: "error", title: "Gagal menyimpan", description: res.error.message });
      return;
    }
    toast({ tone: "success", title: "Lesson tersimpan" });
    onSaved();
  }

  const isVideo = form.contentType === "video";
  const isPdfDoc = form.contentType === "document" && isPdfUrl(form.contentUrl);
  const completionOptions: { value: LessonCompletionMode; label: string; desc: string }[] =
    form.contentType === "assignment"
      ? []
      : [
          { value: "manual", label: "Manual", desc: "Siswa menandai selesai sendiri dengan tombol Tandai Selesai." },
          { value: "timer", label: "Timer", desc: "Tombol selesai baru muncul setelah siswa berada X menit di lesson." },
          ...(isVideo ? [{ value: "video_end" as const, label: "Video selesai", desc: "Tombol selesai muncul saat video habis diputar." }] : []),
          ...(isPdfDoc
            ? [{
                value: "read_through" as const,
                label: "Smart scroll detector — baca sampai selesai",
                desc: "Dokumen dibuka di reader dalam portal. Setiap halaman harus benar-benar terlihat beberapa detik dan discroll sampai halaman terakhir — scroll terlalu cepat tidak dihitung membaca. Hanya tersedia untuk file PDF.",
              }]
            : []),
        ];

  return (
    <div className="border-t border-[var(--border)] bg-[var(--accent)]/40 p-4">
      <div className="mb-3 flex items-center gap-2 text-[var(--muted-foreground)]">
        {lessonTypeIcon(form.contentType, 15)}
        <span className="text-[12px] font-semibold text-[var(--foreground)]">Edit lesson</span>
      </div>

      <div className="space-y-3">
        <InputField label="Judul lesson" value={form.title} disabled={!canWrite} error={errors.title} onChange={(e) => setForm({ ...form, title: e.target.value })} />
        <SelectField
          label="Tipe konten"
          value={form.contentType}
          options={contentTypeOptions}
          disabled={!canWrite}
          error={errors.contentType}
          onChange={(v) => {
            const contentType = v as LessonContentType;
            setForm({
              ...form,
              contentType,
              // video_end only fits video; read_through only fits document.
              completionMode:
                (form.completionMode === "video_end" && contentType !== "video") ||
                (form.completionMode === "read_through" && contentType !== "document")
                  ? "manual"
                  : form.completionMode,
            });
          }}
        />

        {(form.contentType === "text" || form.contentType === "assignment") && (
          <div>
            <p className="mb-1 text-[11px] font-medium text-[var(--muted-foreground)]">
              {form.contentType === "assignment" ? "Instruksi tugas" : "Isi materi"}
            </p>
            <RichEditor value={form.content} disabled={!canWrite} onChange={(html) => setForm((f) => ({ ...f, content: html }))} minRows={8} />
          </div>
        )}

        {form.contentType === "video" && (
          <div className="space-y-2 border-t border-[var(--border)] pt-3">
            <VideoSource
              url={form.contentUrl}
              canWrite={canWrite}
              error={errors.contentUrl}
              onChange={(url) => setForm({ ...form, contentUrl: url })}
            />
            <ToggleSwitch
              size="sm"
              checked={form.hideVideoControls}
              disabled={!canWrite}
              onChange={(v) => setForm({ ...form, hideVideoControls: v })}
              label={<span className="text-[11px]">Sembunyikan kontrol video</span>}
            />
          </div>
        )}

        {form.contentType === "document" && (
          <div className="space-y-2 border-t border-[var(--border)] pt-3">
            <DocumentSource
              courseId={courseId}
              url={form.contentUrl}
              canWrite={canWrite}
              error={errors.contentUrl}
              onChange={(u) =>
                setForm((f) => ({
                  ...f,
                  contentUrl: u,
                  // Smart scroll detector only tracks PDFs; fall back when
                  // the new file is not one.
                  completionMode: f.completionMode === "read_through" && !isPdfUrl(u) ? "manual" : f.completionMode,
                }))
              }
            />
          </div>
        )}

        {form.contentType === "link" && (
          <InputField label="URL tautan" value={form.contentUrl} disabled={!canWrite} error={errors.contentUrl} onChange={(e) => setForm({ ...form, contentUrl: e.target.value })} />
        )}

        {form.contentType === "assignment" ? (
          <p className="rounded-lg bg-[var(--muted)] px-3 py-2 text-[11px] text-[var(--muted-foreground)]">
            Lesson tugas selesai lewat persetujuan guru atas file yang dikumpulkan siswa — tanpa tombol Tandai Selesai.
          </p>
        ) : (
          <div className="space-y-2 rounded-lg border border-[var(--border)] bg-[var(--accent)] p-3">
            <p className="text-[11px] font-semibold text-[var(--foreground)]">Aturan penyelesaian</p>
            <ModeList options={completionOptions} value={form.completionMode} disabled={!canWrite} onChange={(v) => setForm({ ...form, completionMode: v })} />
            {form.completionMode === "timer" && (
              <InputField
                label="Menit minimum di lesson"
                inputMode="numeric"
                value={form.minViewMinutes}
                disabled={!canWrite}
                error={errors.minViewMinutes}
                onChange={(e) => setForm({ ...form, minViewMinutes: e.target.value.replace(/\D/g, "").slice(0, 3) })}
              />
            )}
          </div>
        )}

        {canWrite && (
          <div className="flex justify-end">
            <button
              type="button"
              disabled={saving}
              onClick={() => void handleSave()}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] shadow-sm transition-all hover:opacity-90 active:scale-[0.97] disabled:opacity-50"
            >
              {saving ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" /> : <Save size={14} />}
              Simpan lesson
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
