"use client";

/** SubmissionsPanel — teacher review queue for assignment submissions. */

import { useCallback, useEffect, useState } from "react";
import { useToast } from "@/components/ui/toast";
import { usePrompt } from "@/components/ui/prompt-dialog";
import { listCourseSubmissions, reviewCourseSubmission, type CourseSubmission } from "@/lib/modules-api";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { Check, ExternalLink, Inbox, X } from "lucide-react";
import { cn } from "@/lib/cn";

export function SubmissionsPanel({ courseId }: { courseId: string }) {
  const { toast } = useToast();
  const prompt = usePrompt();
  const [status, setStatus] = useState<"submitted" | "approved" | "rejected" | "all">("submitted");
  const [subs, setSubs] = useState<CourseSubmission[] | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    const res = await listCourseSubmissions(courseId, status);
    if (res.error) {
      toast({ tone: "error", title: "Gagal memuat pengumpulan", description: res.error.message });
      return;
    }
    setSubs(res.data!.submissions);
  }, [courseId, status, toast]);

  useEffect(() => {
    void load();
  }, [load]);

  async function review(id: string, verdict: "approved" | "rejected") {
    let reviewNote = "";
    if (verdict === "rejected") {
      const note = await prompt({ title: "Tolak pengumpulan", label: "Catatan untuk siswa", multiline: true, confirmLabel: "Tolak" });
      if (note === null) return;
      reviewNote = note;
    }
    setBusyId(id);
    const res = await reviewCourseSubmission(id, { status: verdict, reviewNote: reviewNote || undefined });
    setBusyId(null);
    if (res.error) {
      toast({ tone: "error", title: "Gagal review", description: res.error.message });
      return;
    }
    toast({ tone: "success", title: verdict === "approved" ? "Disetujui — lesson siswa ditandai selesai" : "Ditolak" });
    void load();
  }

  return (
    <div className="space-y-3">
      <div className="max-w-[220px]">
        <SelectField
          label="Filter status"
          value={status}
          options={[
            { value: "submitted", label: "Menunggu review" },
            { value: "approved", label: "Disetujui" },
            { value: "rejected", label: "Ditolak" },
            { value: "all", label: "Semua" },
          ]}
          onChange={(v) => setStatus(v as typeof status)}
        />
      </div>
      {subs === null ? (
        <Skeleton className="h-24 w-full" />
      ) : subs.length === 0 ? (
        <div className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-8 text-center">
          <Inbox size={20} className="mb-2 text-[var(--muted-foreground)]" />
          <p className="text-[12px] text-[var(--muted-foreground)]">Tidak ada pengumpulan pada filter ini.</p>
        </div>
      ) : (
        <div className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
          <div className="divide-y divide-[var(--border)]">
            {subs.map((s) => (
              <div key={s.id} className="flex flex-wrap items-center gap-3 px-3 py-3">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[13px] font-medium text-[var(--foreground)]">{s.studentName}</p>
                  <p className="truncate text-[11px] text-[var(--muted-foreground)]">
                    {s.lessonTitle} · {new Date(s.submittedAt).toLocaleString("id-ID")}
                  </p>
                  {s.note && <p className="mt-0.5 truncate text-[11px] italic text-[var(--muted-foreground)]">“{s.note}”</p>}
                </div>
                <a
                  href={s.fileUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex h-7 items-center gap-1 rounded-lg border border-[var(--border)] px-2 text-[11px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)]"
                >
                  <ExternalLink size={12} /> {s.fileName}
                </a>
                <span
                  className={cn(
                    "rounded-md px-2 py-0.5 text-[10px] font-medium",
                    s.status === "approved"
                      ? "bg-[var(--success-soft)] text-[var(--success)]"
                      : s.status === "rejected"
                        ? "bg-[var(--danger-soft,#fee2e2)] text-[var(--danger,#dc2626)]"
                        : "bg-[var(--warning-soft)] text-[var(--warning)]",
                  )}
                >
                  {s.status === "submitted" ? "menunggu" : s.status === "approved" ? "disetujui" : "ditolak"}
                </span>
                {s.status === "submitted" && (
                  <span className="flex items-center gap-1.5">
                    <button
                      type="button"
                      disabled={busyId === s.id}
                      onClick={() => void review(s.id, "approved")}
                      className="inline-flex h-7 items-center gap-1 rounded-lg bg-[var(--success)] px-2.5 text-[11px] font-semibold text-white transition-all hover:opacity-90 disabled:opacity-50"
                    >
                      <Check size={12} /> Setujui
                    </button>
                    <button
                      type="button"
                      disabled={busyId === s.id}
                      onClick={() => void review(s.id, "rejected")}
                      className="inline-flex h-7 items-center gap-1 rounded-lg border border-[var(--border)] px-2.5 text-[11px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)] disabled:opacity-50"
                    >
                      <X size={12} /> Tolak
                    </button>
                  </span>
                )}
                {s.reviewNote && <p className="w-full text-[11px] text-[var(--muted-foreground)]">Catatan review: {s.reviewNote}</p>}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
