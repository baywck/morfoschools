"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { PageShell } from "@/components/layout/page-shell";
import { useAuth } from "@/lib/auth-provider";
import { gradeSelectOptions } from "@/lib/grade-options";
import { RowActions } from "@/components/ui/row-actions";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { RightPullSheet } from "@/components/ui/right-pull-sheet";
import { InputField } from "@/components/ui/input-field";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { useToast } from "@/components/ui/toast";
import { BookOpen, Layers3, Pencil, Plus, Send, Trash2 } from "lucide-react";
import { cn } from "@/lib/cn";
import { listPrograms, createProgram, updateProgram, archiveProgram, publishProgram, type Program } from "@/lib/modules-api";

const kindOptions = [
  { value: "regular", label: "Regular" },
  { value: "remedial", label: "Remedial" },
  { value: "enrichment", label: "Enrichment" },
  { value: "tryout", label: "Tryout" },
];

export default function ProgramsPage() {
  const router = useRouter();
  const { toast } = useToast();
  const { session } = useAuth();
  const gradeOptions = useMemo(() => gradeSelectOptions(session?.effectiveTenant), [session?.effectiveTenant]);
  const [items, setItems] = useState<Program[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [showCreate, setShowCreate] = useState(false);
  const [editTarget, setEditTarget] = useState<Program | null>(null);
  const [archiveTarget, setArchiveTarget] = useState<Program | null>(null);
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState({ title: "", description: "", kind: "regular", gradeLevel: "" });

  async function load() {
    setLoading(true);
    const res = await listPrograms({ search: search || undefined });
    setLoading(false);
    if (res.error) {
      toast({ tone: "error", title: "Gagal memuat program", description: res.error.message });
      return;
    }
    setItems(res.data?.data ?? []);
  }

  useEffect(() => {
    const t = setTimeout(() => void load(), 200);
    return () => clearTimeout(t);
  }, [search]); // eslint-disable-line react-hooks/exhaustive-deps

  function openCreate() {
    setForm({ title: "", description: "", kind: "regular", gradeLevel: "" });
    setShowCreate(true);
  }

  function openEdit(item: Program) {
    setForm({ title: item.title, description: item.description ?? "", kind: item.kind, gradeLevel: item.gradeLevel ?? "" });
    setEditTarget(item);
  }

  async function saveCreate(e: React.SubmitEvent) {
    e.preventDefault();
    setSaving(true);
    const res = await createProgram({ ...form, gradeLevel: form.gradeLevel || undefined });
    setSaving(false);
    if (res.error) {
      toast({ tone: "error", title: "Gagal membuat program", description: res.error.message });
      return;
    }
    setShowCreate(false);
    router.push(`/app/programs/${res.data!.id}`);
  }

  async function saveEdit(e: React.SubmitEvent) {
    e.preventDefault();
    if (!editTarget) return;
    setSaving(true);
    const res = await updateProgram(editTarget.id, form);
    setSaving(false);
    if (res.error) {
      toast({ tone: "error", title: "Gagal menyimpan", description: res.error.message });
      return;
    }
    setEditTarget(null);
    void load();
  }

  async function doPublish(id: string) {
    const res = await publishProgram(id);
    if (res.error) {
      toast({ tone: "error", title: "Belum bisa dipublish", description: Object.values(res.error.fields ?? {})[0] ?? res.error.message });
      return;
    }
    toast({ tone: "success", title: "Program dipublikasikan" });
    void load();
  }

  async function doArchive() {
    if (!archiveTarget) return;
    setSaving(true);
    const res = await archiveProgram(archiveTarget.id);
    setSaving(false);
    setArchiveTarget(null);
    if (res.error) toast({ tone: "error", title: "Gagal archive", description: res.error.message });
    else void load();
  }

  return (
    <>
      <PageShell title="Programs" subtitle="Susun course dan exam menjadi alur pembelajaran" search={{ value: search, onChange: setSearch }} onAdd={openCreate} addLabel="Program baru">
        {loading ? (
          <div className="space-y-2">{[1, 2, 3].map((i) => <Skeleton key={i} className="h-16 w-full" />)}</div>
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-10 text-center"><Layers3 size={24} className="mb-2 text-[var(--muted-foreground)]" /><p className="text-[13px] font-semibold text-[var(--foreground)]">Belum ada program</p><p className="mt-1 text-[11px] text-[var(--muted-foreground)]">Program dapat berisi satu item atau susunan satu semester.</p></div>
        ) : (
          <div className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
            <div className="divide-y divide-[var(--border)]">
              {items.map((item) => (
                <div key={item.id} className={cn("flex items-center gap-3 px-4 py-3 transition-colors hover:bg-[var(--muted)]/40", item.status === "archived" && "opacity-60")}>
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--brand-soft)] text-[var(--brand)]"><BookOpen size={16} /></div>
                  <Link href={`/app/programs/${item.id}`} className="min-w-0 flex-1"><p className="truncate text-[13px] font-semibold text-[var(--foreground)] hover:underline">{item.title}</p><p className="truncate text-[11px] text-[var(--muted-foreground)]">{item.kind} {item.gradeLevel ? `· Kelas ${item.gradeLevel}` : ""}</p></Link>
                  <span className={cn("rounded-md px-2 py-0.5 text-[10px] font-medium capitalize", item.status === "published" ? "bg-[var(--success-soft)] text-[var(--success)]" : item.status === "archived" ? "bg-[var(--muted)] text-[var(--muted-foreground)]" : "bg-[var(--warning-soft)] text-[var(--warning)]")}>{item.status}</span>
                  <RowActions actions={[
                    { label: "Kelola program", icon: <Layers3 size={13} />, onClick: () => router.push(`/app/programs/${item.id}`) },
                    ...(item.status === "draft" ? [{ label: "Edit info", icon: <Pencil size={13} />, onClick: () => openEdit(item) }, { label: "Publish", icon: <Send size={13} />, onClick: () => void doPublish(item.id) }] : []),
                    ...(item.status !== "archived" ? [{ label: "Archive", icon: <Trash2 size={13} />, variant: "danger" as const, onClick: () => setArchiveTarget(item) }] : []),
                  ]} />
                </div>
              ))}
            </div>
          </div>
        )}
      </PageShell>

      <ProgramForm open={showCreate || !!editTarget} title={editTarget ? "Edit program" : "Program baru"} form={form} setForm={setForm} gradeOptions={gradeOptions} saving={saving} onClose={() => { setShowCreate(false); setEditTarget(null); }} onSubmit={editTarget ? saveEdit : saveCreate} />
      <ConfirmDialog open={!!archiveTarget} title="Archive program?" description={`"${archiveTarget?.title}" tidak lagi dapat di-enroll.`} confirmLabel="Archive" destructive loading={saving} onConfirm={() => void doArchive()} onCancel={() => setArchiveTarget(null)} />
    </>
  );
}

function ProgramForm({ open, title, form, setForm, gradeOptions, saving, onClose, onSubmit }: { open: boolean; title: string; form: { title: string; description: string; kind: string; gradeLevel: string }; setForm: (v: { title: string; description: string; kind: string; gradeLevel: string }) => void; gradeOptions: { value: string; label: string }[]; saving: boolean; onClose: () => void; onSubmit: (e: React.SubmitEvent) => void }) {
  return <RightPullSheet open={open} title={title} onClose={onClose}><form onSubmit={onSubmit} className="space-y-3"><InputField label="Judul" value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} /><InputField label="Deskripsi" value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} /><SelectField label="Jenis" value={form.kind} options={kindOptions} onChange={(v) => setForm({ ...form, kind: v })} /><SelectField label="Kelas (opsional)" value={form.gradeLevel} options={gradeOptions} onChange={(v) => setForm({ ...form, gradeLevel: v })} /><div className="flex justify-end"><button type="submit" disabled={saving || !form.title.trim()} className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] disabled:opacity-50">{saving ? <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" /> : <Plus size={14} />} Simpan</button></div></form></RightPullSheet>;
}
