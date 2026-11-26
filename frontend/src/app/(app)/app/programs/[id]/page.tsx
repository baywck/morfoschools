"use client";

import { use, useCallback, useEffect, useMemo, useState } from "react";
import { PageShell } from "@/components/layout/page-shell";
import { useAuth } from "@/lib/auth-provider";
import { gradeSelectOptions } from "@/lib/grade-options";
import { DateTimePicker } from "@/components/ui/datetime-picker";
import { RightPullSheet } from "@/components/ui/right-pull-sheet";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { InputField } from "@/components/ui/input-field";
import { SelectField } from "@/components/ui/select-field";
import { SearchInput } from "@/components/ui/search-input";
import { Skeleton } from "@/components/ui/skeleton";
import { useToast } from "@/components/ui/toast";
import {
  createProgramAssignment, createProgramItem, createProgramSection, deleteProgramAssignment, deleteProgramItem,
  deleteProgramSection, getProgram, listClassSections, listCourses, listExams, listProgramAssignments,
  listProgramSections, listStudents, openAllProgramAssignments, publishProgram, reorderProgram, unpublishProgram, updateProgram,
  updateProgramAssignment, updateProgramItem,
  type Course, type Exam, type ProgramAssignment, type ProgramDetail,
  type ProgramSection,
} from "@/lib/modules-api";
import { BookOpen, CheckCircle2, ClipboardCheck, Clock, Layers3, Plus, Send, Settings2, Trash2, Undo2, Users } from "lucide-react";
import { SortableItems, SortableNode, TreeDnd, type TreeContainer } from "@/components/ui/tree-dnd";
import { cn } from "@/lib/cn";

type Tab = "structure" | "settings" | "enrollment";

export default function ProgramBuilderPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const { toast } = useToast();
  const [program, setProgram] = useState<ProgramDetail | null>(null);
  const [sections, setSections] = useState<ProgramSection[]>([]);
  const [tab, setTab] = useState<Tab>("structure");
  const [loading, setLoading] = useState(true);

  const reload = useCallback(async () => {
    const [p, s] = await Promise.all([getProgram(id), listProgramSections(id)]);
    if (p.error || s.error) {
      toast({ tone: "error", title: "Gagal memuat program", description: p.error?.message ?? s.error?.message });
      setLoading(false);
      return;
    }
    setProgram(p.data!);
    setSections(s.data?.data ?? []);
    setLoading(false);
  }, [id, toast]);

  useEffect(() => { void reload(); }, [reload]);

  if (loading) return <PageShell title="Program" back={{ href: "/app/programs" }}><Skeleton className="h-40 w-full" /></PageShell>;
  if (!program) return <PageShell title="Program" back={{ href: "/app/programs" }}><p className="text-[12px] text-[var(--muted-foreground)]">Program tidak ditemukan.</p></PageShell>;
  const draft = program.status === "draft";

  async function togglePublish() {
    if (draft) {
      const r = await publishProgram(id);
      if (r.error) toast({ tone: "error", title: "Belum bisa dipublish", description: Object.values(r.error.fields ?? {})[0] ?? r.error.message });
      else { toast({ tone: "success", title: "Program dipublikasikan" }); void reload(); }
      return;
    }
    const r = await unpublishProgram(id);
    if (r.error) toast({ tone: "error", title: "Gagal menarik publikasi", description: r.error.message });
    else { toast({ tone: "success", title: "Program kembali ke draft", description: "Siswa kehilangan akses sampai dipublish lagi. Progres mereka tersimpan." }); void reload(); }
  }

  const publishAction = program.status === "archived" ? undefined : (
    <button type="button" onClick={() => void togglePublish()} className={cn("inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-[12px] font-semibold", draft ? "bg-[var(--primary)] text-[var(--primary-foreground)]" : "border border-[var(--border)] text-[var(--foreground)] hover:bg-[var(--muted)]")}>
      {draft ? <><Send size={14} /> Publish</> : <><Undo2 size={14} /> Unpublish</>}
    </button>
  );

  return <PageShell title={program.title} subtitle={"Susunan course dan exam"} back={{ href: "/app/programs" }} actions={publishAction}>
    <div className="mb-4 flex flex-wrap items-center gap-2"><span className={cn("rounded-md px-2 py-0.5 text-[10px] font-medium", program.status === "published" ? "bg-[var(--success-soft)] text-[var(--success)]" : "bg-[var(--warning-soft)] text-[var(--warning)]")}>{program.status}</span><span className="text-[11px] text-[var(--muted-foreground)]">{program.sectionCount} section · {program.itemCount} step · {program.kind}</span></div>
    <div className="mb-4 flex gap-1 rounded-xl bg-[var(--muted)] p-1"><TabButton active={tab === "structure"} icon={<Layers3 size={14} />} label="Structure" onClick={() => setTab("structure")} /><TabButton active={tab === "settings"} icon={<Settings2 size={14} />} label="Settings" onClick={() => setTab("settings")} /><TabButton active={tab === "enrollment"} icon={<Users size={14} />} label="Akses" onClick={() => setTab("enrollment")} /></div>
    {tab === "structure" && <Structure programId={id} sections={sections} draft={draft} onChanged={reload} />}
    {tab === "settings" && <Settings program={program} draft={draft} onChanged={reload} />}
    {tab === "enrollment" && <Enrollment program={program} />}
  </PageShell>;
}

function Structure({ programId, sections, draft, onChanged }: { programId: string; sections: ProgramSection[]; draft: boolean; onChanged: () => void }) {
  const { toast } = useToast();
  const [addSection, setAddSection] = useState(false);
  const [sectionForm, setSectionForm] = useState({ title: "", unlockMode: "sequential" });
  const [pickerSection, setPickerSection] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<{ kind: "section" | "item"; id: string; title: string } | null>(null);

  async function toggleRequired(itemId: string, isRequired: boolean) {
    const r = await updateProgramItem(itemId, { isRequired });
    if (r.error) toast({ tone: "error", title: "Gagal menyimpan", description: r.error.message }); else onChanged();
  }

  // Drag-and-drop tree (sections + cross-section item moves), committed
  // whole through the existing one-shot reorder endpoint.
  const [tree, setTree] = useState<TreeContainer[]>([]);
  useEffect(() => {
    setTree(sections.map((s) => ({ id: s.id, itemIds: s.items.map((i) => i.id) })));
  }, [sections]);
  const sectionById = useMemo(() => new Map(sections.map((s) => [s.id, s])), [sections]);
  const itemById = useMemo(() => {
    const m = new Map<string, ProgramSection["items"][number]>();
    for (const s of sections) for (const i of s.items) m.set(i.id, i);
    return m;
  }, [sections]);

  async function commitTree(t: TreeContainer[]) {
    const original = JSON.stringify(sections.map((s) => ({ id: s.id, itemIds: s.items.map((i) => i.id) })));
    if (JSON.stringify(t) === original) return;
    const r = await reorderProgram(programId, t);
    if (r.error) toast({ tone: "error", title: "Gagal mengurutkan", description: r.error.message });
    onChanged();
  }

  async function createSection(e: React.SubmitEvent) {
    e.preventDefault(); const r = await createProgramSection(programId, sectionForm);
    if (r.error) toast({ tone: "error", title: "Gagal membuat section", description: r.error.message }); else { setAddSection(false); setSectionForm({ title: "", unlockMode: "sequential" }); onChanged(); }
  }

  async function remove() {
    if (!deleteTarget) return; const r = deleteTarget.kind === "section" ? await deleteProgramSection(deleteTarget.id) : await deleteProgramItem(deleteTarget.id);
    setDeleteTarget(null); if (r.error) toast({ tone: "error", title: "Gagal menghapus", description: r.error.message }); else onChanged();
  }

  return <>
    <TreeDnd tree={tree} onTreeChange={setTree} onCommit={(t) => void commitTree(t)}>
    <div className="space-y-3">
      {tree.map((c, si) => { const s = sectionById.get(c.id); if (!s) return null; return <SortableNode key={c.id} id={`c:${c.id}`} disabled={!draft}>{(sectionHandle) => <section className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
        <div className="flex items-center gap-3 border-b border-[var(--border)] bg-[var(--accent)] px-4 py-3">{sectionHandle}<span className="flex h-7 w-7 items-center justify-center rounded-lg bg-[var(--brand-soft)] text-[11px] font-bold text-[var(--brand)]">{si + 1}</span><div className="min-w-0 flex-1"><p className="truncate text-[13px] font-semibold text-[var(--foreground)]">{s.title}</p><p className="text-[10px] text-[var(--muted-foreground)]">{s.unlockMode === "sequential" ? "Sequential · step berurutan" : "Bebas · semua step terbuka"} · {c.itemIds.length} item</p></div>{draft && <Mini title="Hapus" onClick={() => setDeleteTarget({ kind: "section", id: s.id, title: s.title })}><Trash2 size={13}/></Mini>}</div>
        <SortableItems itemIds={c.itemIds}><div className="divide-y divide-[var(--border)]">{c.itemIds.map((itemId) => { const item = itemById.get(itemId); if (!item) return null; return <SortableNode key={itemId} id={`i:${itemId}`} disabled={!draft}>{(handle) => <div className="flex items-center gap-3 bg-[var(--card)] px-4 py-3">{handle}<span className="flex h-7 w-7 items-center justify-center rounded-lg bg-[var(--muted)] text-[var(--muted-foreground)]">{item.itemType === "exam" ? <ClipboardCheck size={13}/> : <BookOpen size={13}/>}</span><div className="min-w-0 flex-1"><p className="truncate text-[12px] font-medium text-[var(--foreground)]">{item.title}</p><p className="text-[10px] text-[var(--muted-foreground)] capitalize">{item.itemType}</p></div><span className={cn("rounded-md px-2 py-0.5 text-[10px]", item.status === "published" ? "bg-[var(--success-soft)] text-[var(--success)]" : "bg-[var(--warning-soft)] text-[var(--warning)]")}>{item.status}</span><RequiredToggle checked={item.isRequired} disabled={!draft} onChange={(v) => void toggleRequired(item.id, v)}/>{draft && <Mini title="Hapus" onClick={() => setDeleteTarget({ kind: "item", id: item.id, title: item.title })}><Trash2 size={12}/></Mini>}</div>}</SortableNode>; })}{draft && <button type="button" onClick={() => setPickerSection(s.id)} className="flex w-full items-center gap-1.5 px-4 py-3 text-[11px] font-medium text-[var(--brand)] hover:bg-[var(--muted)]/50"><Plus size={12}/> Tambah course atau exam</button>}</div></SortableItems>
      </section>}</SortableNode>; })}
      {sections.length === 0 && <div className="rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-8 text-center"><Layers3 size={22} className="mx-auto mb-2 text-[var(--muted-foreground)]"/><p className="text-[12px] text-[var(--muted-foreground)]">Mulai dengan satu section. Program satu exam/course tetap memakai model yang sama.</p></div>}
      {draft && <button type="button" onClick={() => setAddSection(true)} className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl border border-dashed border-[var(--border-strong)] text-[12px] font-medium text-[var(--muted-foreground)] hover:bg-[var(--muted)]"><Plus size={14}/> Tambah section</button>}
    </div>
    </TreeDnd>
    <RightPullSheet open={addSection} title="Section baru" onClose={() => setAddSection(false)}><form onSubmit={createSection} className="space-y-3"><InputField label="Judul" value={sectionForm.title} onChange={(e) => setSectionForm({ ...sectionForm, title: e.target.value })}/><SelectField label="Alur" value={sectionForm.unlockMode} options={[{value:"sequential",label:"Sequential — step harus berurutan"},{value:"always_open",label:"Bebas — semua step tersedia"}]} onChange={(v) => setSectionForm({...sectionForm,unlockMode:v})}/><button type="submit" disabled={!sectionForm.title.trim()} className="h-8 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] disabled:opacity-50">Simpan</button></form></RightPullSheet>
    <ItemPicker open={!!pickerSection} sectionId={pickerSection ?? ""} onClose={() => setPickerSection(null)} onAdded={() => { setPickerSection(null); onChanged(); }}/>
    <ConfirmDialog open={!!deleteTarget} title={`Hapus ${deleteTarget?.kind}?`} description={`"${deleteTarget?.title}" akan dihapus dari program.`} confirmLabel="Hapus" destructive onConfirm={() => void remove()} onCancel={() => setDeleteTarget(null)}/>
  </>;
}

function ItemPicker({ open, sectionId, onClose, onAdded }: { open: boolean; sectionId: string; onClose: () => void; onAdded: () => void }) {
  const { toast } = useToast(); const [type, setType] = useState<"course"|"exam">("course"); const [search, setSearch] = useState(""); const [items, setItems] = useState<(Course|Exam)[]>([]);
  useEffect(() => { if (!open) return; const t=setTimeout(async()=>{const r=type === "course" ? await listCourses({search:search||undefined}) : await listExams({search:search||undefined}); setItems(r.data?.data ?? []);},150); return()=>clearTimeout(t); },[open,type,search]);
  async function add(item: Course|Exam){const r=await createProgramItem(sectionId,{itemType:type,itemId:item.id}); if(r.error) toast({tone:"error",title:"Gagal menambah",description:Object.values(r.error.fields??{})[0]??r.error.message}); else onAdded();}
  return <RightPullSheet open={open} title="Tambah step" onClose={onClose} width="md"><div className="space-y-3"><SelectField label="Tipe" value={type} options={[{value:"course",label:"Course"},{value:"exam",label:"Exam"}]} onChange={(v)=>setType(v as typeof type)}/><SearchInput value={search} onChange={setSearch} placeholder="Cari..."/><div className="divide-y divide-[var(--border)] rounded-lg border border-[var(--border)]">{items.map((item)=><button key={item.id} type="button" onClick={()=>void add(item)} className="flex w-full items-center gap-3 px-3 py-3 text-left hover:bg-[var(--muted)]/50"><span className="flex-1 truncate text-[12px] font-medium text-[var(--foreground)]">{item.title}</span><span className="text-[10px] text-[var(--muted-foreground)]">{item.status}</span><Plus size={13}/></button>)}</div></div></RightPullSheet>;
}

function Settings({ program, draft, onChanged }: { program: ProgramDetail; draft:boolean; onChanged:()=>void }) {
  const {toast}=useToast(); const {session}=useAuth(); const [form,setForm]=useState({title:program.title,description:program.description??"",kind:program.kind,gradeLevel:program.gradeLevel??""});
  const gradeOptions=useMemo(()=>gradeSelectOptions(session?.effectiveTenant),[session?.effectiveTenant]);
  async function save(e:React.SubmitEvent){e.preventDefault();const r=await updateProgram(program.id,form);if(r.error)toast({tone:"error",title:"Gagal menyimpan",description:r.error.message});else{toast({tone:"success",title:"Settings tersimpan"});onChanged();}}
  return <form onSubmit={save} className="space-y-3 rounded-xl border border-[var(--border)] bg-[var(--card)] p-4"><InputField label="Judul" value={form.title} disabled={!draft} onChange={(e)=>setForm({...form,title:e.target.value})}/><InputField label="Deskripsi" value={form.description} disabled={!draft} onChange={(e)=>setForm({...form,description:e.target.value})}/><div className="grid gap-3 sm:grid-cols-2"><SelectField label="Jenis" value={form.kind} disabled={!draft} options={[{value:"regular",label:"Regular"},{value:"remedial",label:"Remedial"},{value:"enrichment",label:"Enrichment"},{value:"tryout",label:"Tryout"}]} onChange={(v)=>setForm({...form,kind:v})}/><SelectField label="Kelas" value={form.gradeLevel} disabled={!draft} options={gradeOptions} onChange={(v)=>setForm({...form,gradeLevel:v})}/></div>{draft&&<button type="submit" className="h-8 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)]">Simpan settings</button>}</form>;
}

function Enrollment({ program }: { program:ProgramDetail }) {
  const {toast}=useToast(); const [rows,setRows]=useState<ProgramAssignment[]>([]); const [open,setOpen]=useState(false); const [type,setType]=useState<"all_students"|"class_section"|"student">("all_students"); const [options,setOptions]=useState<{value:string;label:string}[]>([]); const [picked,setPicked]=useState<string[]>([]); const [filter,setFilter]=useState(""); const [startsAt,setStartsAt]=useState(""); const [end,setEnd]=useState<ProgramAssignment|null>(null); const [saving,setSaving]=useState(false); const [editSched,setEditSched]=useState<ProgramAssignment|null>(null); const [editStartsAt,setEditStartsAt]=useState(""); const [confirmOpenAll,setConfirmOpenAll]=useState(false);
  const load=useCallback(async()=>{const r=await listProgramAssignments(program.id);if(!r.error)setRows(r.data!.assignments);},[program.id]); useEffect(()=>{void load();},[load]);
  useEffect(()=>{setPicked([]);setFilter("");if(type==="all_students"){setOptions([]);return;}void(async()=>{if(type==="class_section"){const r=await listClassSections({status:"active"});setOptions((r.data?.data??[]).map(x=>({value:x.id,label:x.name})));}else{const r=await listStudents({status:"active"});setOptions((r.data?.data??[]).map(x=>({value:x.id,label:x.displayName})));}})();},[type]);
  const visible=options.filter(o=>o.label.toLowerCase().includes(filter.toLowerCase()));
  const active=rows.filter(r=>r.status==="active");
  function togglePick(v:string){setPicked(p=>p.includes(v)?p.filter(x=>x!==v):[...p,v]);}
  function openSheet(){setType("all_students");setPicked([]);setFilter("");setStartsAt("");setOpen(true);}
  async function assign(){setSaving(true);const r=await createProgramAssignment(program.id,{targetType:type,...(type!=="all_students"?{targetIds:picked}:{}),...(startsAt?{startsAt}:{})});setSaving(false);if(r.error)toast({tone:"error",title:"Gagal membuka akses",description:Object.values(r.error.fields??{})[0]??r.error.message});else{const{ids,skipped}=r.data!;toast({tone:"success",title:`Akses dibuka: ${ids.length} baru${skipped?`, ${skipped} sudah aktif`:""}`});setOpen(false);void load();}}
  async function endNow(){if(!end)return;const r=await deleteProgramAssignment(end.id);setEnd(null);if(r.error)toast({tone:"error",title:"Gagal mengakhiri",description:r.error.message});else void load();}
  const isScheduled=(r:ProgramAssignment)=>!!r.startsAt&&new Date(r.startsAt)>new Date();
  const fmtTime=(v:string)=>new Date(v).toLocaleString("id-ID",{day:"numeric",month:"short",hour:"2-digit",minute:"2-digit"});
  async function openNow(id:string){const r=await updateProgramAssignment(id,{startsAt:null});if(r.error)toast({tone:"error",title:"Gagal membuka",description:r.error.message});else{toast({tone:"success",title:"Akses dibuka sekarang"});void load();}}
  async function openAll(){setConfirmOpenAll(false);const r=await openAllProgramAssignments(program.id);if(r.error)toast({tone:"error",title:"Gagal membuka semua",description:r.error.message});else{toast({tone:"success",title:`${r.data!.opened} akses terjadwal dibuka sekarang`});void load();}}
  async function saveSched(){if(!editSched)return;const r=await updateProgramAssignment(editSched.id,{startsAt:editStartsAt||null});if(r.error)toast({tone:"error",title:"Gagal menyimpan jadwal",description:Object.values(r.error.fields??{})[0]??r.error.message});else{toast({tone:"success",title:editStartsAt?"Jadwal diperbarui":"Akses dibuka sekarang"});setEditSched(null);void load();}}
  return <><div className="space-y-4">
    {program.status==="draft"&&<div className="rounded-xl border border-[var(--border)] bg-[var(--accent)] px-4 py-3 text-[11px] text-[var(--muted-foreground)]">Program masih draft — akses bisa diatur sekarang dan otomatis berlaku untuk siswa saat program dipublish.</div>}
    <div className="flex items-center justify-between gap-2"><p className="text-[12px] font-semibold text-[var(--foreground)]">Akses aktif <span className="text-[var(--muted-foreground)]">({active.length})</span></p><div className="flex items-center gap-2">{active.some(isScheduled)&&<button type="button" onClick={()=>setConfirmOpenAll(true)} className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--background)] px-3 text-[12px] font-medium text-[var(--foreground)] hover:bg-[var(--muted)]"><Clock size={13}/> Buka semua sekarang</button>}<button type="button" onClick={openSheet} className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)]"><Plus size={13}/> Buka akses</button></div></div>
    {active.length===0?<div className="rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--accent)] p-8 text-center"><Users size={22} className="mx-auto mb-2 text-[var(--muted-foreground)]"/><p className="text-[12px] text-[var(--muted-foreground)]">Belum ada akses dibuka. Program hanya tampil untuk siswa yang diberi akses.</p></div>
    :<div className="divide-y divide-[var(--border)] overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">{active.map(r=>{const sched=isScheduled(r);return <div key={r.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3">{sched?<Clock size={14} className="shrink-0 text-[var(--warning)]"/>:<CheckCircle2 size={14} className="shrink-0 text-[var(--success)]"/>}<div className="min-w-0 flex-1"><p className="truncate text-[12px] font-medium text-[var(--foreground)]">{r.targetName}</p><p className="text-[10px] text-[var(--muted-foreground)]">{r.targetType==="all_students"?"Semua siswa":r.targetType==="class_section"?"Kelas":"Siswa"} · {r.enrolledCount}/{r.targetCount} siswa masuk · dibuat {fmtTime(r.assignedAt)}</p></div><span className={cn("rounded-md px-2 py-0.5 text-[10px] font-medium",sched?"bg-[var(--warning-soft)] text-[var(--warning)]":"bg-[var(--success-soft)] text-[var(--success)]")}>{sched?`Dibuka ${fmtTime(r.startsAt!)}`:"Terbuka"}</span><div className="flex items-center gap-1.5">{sched&&<><button type="button" onClick={()=>void openNow(r.id)} className="rounded-lg bg-[var(--primary)] px-2 py-1 text-[11px] font-semibold text-[var(--primary-foreground)] hover:opacity-90">Buka sekarang</button><button type="button" onClick={()=>{setEditSched(r);setEditStartsAt(r.startsAt??"");}} className="rounded-lg border border-[var(--border)] px-2 py-1 text-[11px] hover:bg-[var(--muted)]">Ubah jadwal</button></>}<button type="button" onClick={()=>setEnd(r)} className="rounded-lg border border-[var(--border)] px-2 py-1 text-[11px] hover:bg-[var(--muted)]">Akhiri</button></div></div>;})}</div>}
  </div>
  <RightPullSheet open={!!editSched} title="Ubah jadwal akses" onClose={()=>setEditSched(null)}><div className="space-y-3"><p className="text-[11px] text-[var(--muted-foreground)]">{editSched?.targetName}</p><DateTimePicker label="Dibuka mulai" value={editStartsAt} onChange={setEditStartsAt} helperText="Kosongkan lalu simpan untuk membuka langsung."/><div className="flex justify-end gap-2"><button type="button" onClick={()=>{setEditStartsAt("");}} className="h-8 rounded-lg border border-[var(--border)] px-3 text-[12px] font-medium hover:bg-[var(--muted)]">Kosongkan</button><button type="button" onClick={()=>void saveSched()} className="h-8 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)]">{editStartsAt?"Simpan jadwal":"Buka sekarang"}</button></div></div></RightPullSheet>
  <RightPullSheet open={open} title="Buka akses" onClose={()=>setOpen(false)}><div className="space-y-3">
    <SelectField label="Buka untuk" value={type} options={[{value:"all_students",label:"Semua siswa"},{value:"class_section",label:"Kelas tertentu"},{value:"student",label:"Siswa individual"}]} onChange={(v)=>setType(v as typeof type)}/>
    {type!=="all_students"&&<div className="space-y-2">{type==="student"&&<InputField label="Cari siswa" value={filter} onChange={(e)=>setFilter(e.target.value)}/>}<div className="max-h-64 space-y-0.5 overflow-y-auto rounded-lg border border-[var(--border)] p-2">{visible.length===0?<p className="px-2 py-3 text-center text-[11px] text-[var(--muted-foreground)]">Tidak ada pilihan</p>:visible.map(o=><label key={o.value} className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-[12px] text-[var(--foreground)] hover:bg-[var(--muted)]"><input type="checkbox" checked={picked.includes(o.value)} onChange={()=>togglePick(o.value)} className="accent-[var(--primary)]"/>{o.label}</label>)}</div>{picked.length>0&&<p className="text-[10px] text-[var(--muted-foreground)]">{picked.length} target dipilih</p>}</div>}
    <DateTimePicker label="Dibuka mulai (opsional)" value={startsAt} onChange={setStartsAt} helperText="Kosongkan untuk membuka akses langsung. Contoh: kelas X-1 Senin 10.00, X-2 Selasa 10.00."/>
    <div className="flex justify-end"><button type="button" disabled={saving||(type!=="all_students"&&picked.length===0)} onClick={()=>void assign()} className="h-8 rounded-lg bg-[var(--primary)] px-3 text-[12px] font-semibold text-[var(--primary-foreground)] disabled:opacity-50">{saving?"Menyimpan...":"Buka akses"}</button></div>
  </div></RightPullSheet>
  <ConfirmDialog open={confirmOpenAll} title="Buka semua akses terjadwal sekarang?" description={`${active.filter(isScheduled).length} akses terjadwal akan langsung terbuka tanpa menunggu jadwalnya. Jadwal yang sudah diatur akan dihapus.`} confirmLabel="Buka semua" onConfirm={()=>void openAll()} onCancel={()=>setConfirmOpenAll(false)}/>
  <ConfirmDialog open={!!end} title="Akhiri akses?" description={`Akses dari "${end?.targetName}" akan ditarik. Enrollment siswa tetap aktif bila masih punya sumber akses lain.`} confirmLabel="Akhiri" destructive onConfirm={()=>void endNow()} onCancel={()=>setEnd(null)}/></>;
}

function TabButton({active,icon,label,onClick}:{active:boolean;icon:React.ReactNode;label:string;onClick:()=>void}){return <button type="button" onClick={onClick} className={cn("inline-flex h-9 flex-1 items-center justify-center gap-2 rounded-lg text-[12px] font-semibold transition-all",active?"bg-[var(--card)] text-[var(--foreground)] shadow-sm":"text-[var(--muted-foreground)] hover:bg-[var(--card)]/70")}>{icon}{label}</button>}
function Mini({title,disabled,onClick,children}:{title:string;disabled?:boolean;onClick:()=>void;children:React.ReactNode}){return <button type="button" title={title} disabled={disabled} onClick={onClick} className="rounded p-1 text-[var(--muted-foreground)] hover:bg-[var(--muted)] disabled:opacity-25">{children}</button>}

// Labeled pill switch: the state word lives INSIDE the track next to the
// thumb, so it reads as a control (not a status badge).
function RequiredToggle({checked,disabled,onChange}:{checked:boolean;disabled?:boolean;onChange:(v:boolean)=>void}){
  return <button type="button" role="switch" aria-checked={checked} disabled={disabled} onClick={()=>onChange(!checked)} title={disabled?undefined:checked?"Wajib diselesaikan siswa — klik untuk jadikan opsional":"Opsional — klik untuk jadikan wajib"} className={cn("relative inline-flex h-6 w-[86px] shrink-0 items-center rounded-full border transition-colors duration-200 focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--brand)]/40",checked?"border-transparent bg-[var(--danger)]":"border-[var(--border)] bg-[var(--muted)]",disabled?"cursor-default opacity-70":"cursor-pointer")}>
    <span aria-hidden className={cn("absolute top-1/2 h-4 w-4 -translate-y-1/2 rounded-full bg-white shadow-sm transition-all duration-200",checked?"left-[calc(100%-1.25rem)]":"left-1")}/>
    <span className={cn("w-full text-center text-[10px] font-semibold transition-all duration-200",checked?"pr-4 text-[var(--primary-foreground)]":"pl-4 text-[var(--muted-foreground)]")}>{checked?"Wajib":"Opsional"}</span>
  </button>;
}
