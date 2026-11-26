"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  assignExamProctor,
  listExamProctors,
  listTeachers,
  removeExamProctor,
  type ExamProctor,
  type ExamProctorClass,
  type Teacher,
} from "@/lib/modules-api";
import { useToast } from "@/components/ui/toast";
import { RightPullSheet } from "@/components/ui/right-pull-sheet";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Plus, ShieldAlert, UserRound, Users, X } from "lucide-react";

/**
 * Proctor duty roster. Deliberately separate from exam collaborators: the
 * teacher watching a room is often not the subject teacher, and being able
 * to author questions should not by itself grant the power to release a
 * frozen student.
 */
export function ProctorPanel({ examId, canWrite }: { examId: string; canWrite: boolean }) {
  const { toast } = useToast();
  const [proctors, setProctors] = useState<ExamProctor[] | null>(null);
  const [classes, setClasses] = useState<ExamProctorClass[]>([]);
  const [teachers, setTeachers] = useState<Teacher[]>([]);
  const [sheetClass, setSheetClass] = useState<{ id: string | null; name: string } | null>(null);
  const [picked, setPicked] = useState("");
  const [saving, setSaving] = useState(false);
  const [removeTarget, setRemoveTarget] = useState<ExamProctor | null>(null);

  const load = useCallback(async () => {
    const res = await listExamProctors(examId);
    if (res.error) {
      toast({ tone: "error", title: "Gagal memuat pengawas", description: res.error.message });
      setProctors([]);
      return;
    }
    setProctors(res.data!.proctors);
    setClasses(res.data!.classes);
  }, [examId, toast]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    (async () => {
      const res = await listTeachers({ status: "active" });
      if (res.data) setTeachers(res.data.data);
    })();
  }, []);

  // One bucket per class, plus a leading bucket for tenant-wide duty.
  const buckets = useMemo(() => {
    const rows = proctors ?? [];
    return [
      { id: null as string | null, name: "Semua kelas", members: rows.filter((p) => !p.classSectionId) },
      ...classes.map((c) => ({
        id: c.id as string | null,
        name: `${c.name} · Kelas ${c.gradeLevel}`,
        members: rows.filter((p) => p.classSectionId === c.id),
      })),
    ];
  }, [proctors, classes]);

  const assignedIds = useMemo(
    () => new Set((proctors ?? []).filter((p) => p.classSectionId === (sheetClass?.id ?? null)).map((p) => p.teacherId)),
    [proctors, sheetClass],
  );

  async function assign() {
    if (!sheetClass || !picked) return;
    setSaving(true);
    const res = await assignExamProctor(examId, {
      teacherId: picked,
      ...(sheetClass.id ? { classSectionId: sheetClass.id } : {}),
    });
    setSaving(false);
    if (res.error) {
      toast({ tone: "error", title: "Gagal menugaskan", description: Object.values(res.error.fields ?? {})[0] ?? res.error.message });
      return;
    }
    toast({
      tone: res.data?.status === "already_assigned" ? "info" : "success",
      title: res.data?.status === "already_assigned" ? "Guru ini sudah bertugas" : "Pengawas ditugaskan",
    });
    setSheetClass(null);
    setPicked("");
    void load();
  }

  async function remove() {
    if (!removeTarget) return;
    const res = await removeExamProctor(removeTarget.id);
    setRemoveTarget(null);
    if (res.error) {
      toast({ tone: "error", title: "Gagal menghapus", description: res.error.message });
      return;
    }
    toast({ tone: "success", title: "Penugasan dihapus" });
    void load();
  }

  if (proctors === null) {
    return (
      <div className="space-y-2">
        {[1, 2, 3].map((i) => <Skeleton key={i} className="h-16 w-full" />)}
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex items-start gap-2.5 rounded-xl border border-[var(--border)] bg-[var(--accent)] p-3">
        <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-[var(--muted)] text-[var(--muted-foreground)]">
          <ShieldAlert size={15} />
        </div>
        <div>
          <h3 className="text-[13px] font-bold text-[var(--foreground)]">Guru pengawas</h3>
          <p className="text-[11px] leading-relaxed text-[var(--muted-foreground)]">
            Hanya guru di daftar ini — dan pemilik ujian — yang bisa membuka siswa yang terkunci karena melewati batas pelanggaran.
            Pengawas tidak mendapat akses mengubah soal.
          </p>
        </div>
      </div>

      {classes.length === 0 && (
        <div className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--card)] p-8 text-center">
          <Users size={22} className="mb-2 text-[var(--muted-foreground)]" />
          <p className="text-[12px] font-semibold text-[var(--foreground)]">Belum ada kelas yang mengikuti ujian ini</p>
          <p className="mt-1 max-w-sm text-[11px] leading-relaxed text-[var(--muted-foreground)]">
            Tambahkan ujian ini sebagai step di sebuah program, lalu buka akses program itu ke kelas. Kelasnya akan muncul di sini.
            Sementara itu kamu tetap bisa menugaskan pengawas untuk semua kelas.
          </p>
        </div>
      )}

      <div className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
        <div className="divide-y divide-[var(--border)]">
          {buckets.map((b) => (
            <div key={b.id ?? "all"} className="flex flex-wrap items-center gap-2 px-3 py-2.5">
              <div className="flex min-w-[140px] items-center gap-2">
                {b.id === null
                  ? <Users size={14} className="text-[var(--muted-foreground)]" />
                  : <UserRound size={14} className="text-[var(--muted-foreground)]" />}
                <span className="text-[12px] font-semibold text-[var(--foreground)]">{b.name}</span>
              </div>

              <div className="flex flex-1 flex-wrap items-center gap-1.5">
                {b.members.length === 0 && (
                  <span className="text-[11px] text-[var(--muted-foreground)]">Belum ada pengawas</span>
                )}
                {b.members.map((p) => (
                  <span key={p.id} className="inline-flex items-center gap-1 rounded-md bg-[var(--muted)] py-0.5 pl-2 pr-1 text-[11px] font-medium text-[var(--foreground)]">
                    {p.teacherName}
                    {canWrite && (
                      <button
                        type="button"
                        onClick={() => setRemoveTarget(p)}
                        aria-label={`Hapus ${p.teacherName} dari pengawas`}
                        className="rounded p-0.5 text-[var(--muted-foreground)] transition-colors hover:bg-[var(--danger-soft)] hover:text-[var(--danger)]"
                      >
                        <X size={11} />
                      </button>
                    )}
                  </span>
                ))}
              </div>

              {canWrite && (
                <button
                  type="button"
                  onClick={() => { setSheetClass({ id: b.id, name: b.name }); setPicked(""); }}
                  className="inline-flex h-7 shrink-0 items-center gap-1 rounded-lg border border-[var(--border)] bg-[var(--background)] px-2 text-[11px] font-medium text-[var(--foreground)] transition-colors hover:bg-[var(--muted)]"
                >
                  <Plus size={12} /> Tambah
                </button>
              )}
            </div>
          ))}
        </div>
      </div>

      <RightPullSheet open={!!sheetClass} title={`Pengawas — ${sheetClass?.name ?? ""}`} onClose={() => setSheetClass(null)}>
        <div className="space-y-3">
          <SelectField
            label="Guru"
            value={picked}
            placeholder="Pilih guru"
            options={teachers
              .filter((t) => !assignedIds.has(t.id))
              .map((t) => ({ value: t.id, label: t.displayName }))}
            onChange={setPicked}
            helperText={sheetClass?.id === null ? "Bertugas atas semua kelas yang mengikuti ujian ini." : undefined}
          />
          <div className="flex justify-end">
            <button
              type="button"
              onClick={() => void assign()}
              disabled={saving || !picked}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] disabled:opacity-50"
            >
              {saving ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" /> : <Plus size={14} />}
              Tugaskan
            </button>
          </div>
        </div>
      </RightPullSheet>

      <ConfirmDialog
        open={!!removeTarget}
        title="Hapus pengawas?"
        description={`${removeTarget?.teacherName ?? ""} tidak akan bisa lagi membuka siswa yang terkunci di ujian ini.`}
        confirmLabel="Hapus"
        destructive
        onConfirm={() => void remove()}
        onCancel={() => setRemoveTarget(null)}
      />
    </div>
  );
}
