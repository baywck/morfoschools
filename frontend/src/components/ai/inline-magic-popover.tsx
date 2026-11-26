"use client";

/**
 * InlineMagicPopover — hover-revealed ✨ button on entity cards
 * (questions, groups, kisi rows, exam header) that opens a contextual
 * command menu for AI actions.
 *
 * Magic actions run SILENTLY: they reuse the chat backend
 * (POST /api/v1/ai/chat/stream) under a separate `magic:` session scope,
 * never open or touch the chat panel, and show only a thinking loader
 * here. On completion the page refetches via `morfoschools:data-changed`
 * so the result appears in place.
 *
 * Focus scoping: the backend translates activeEntities.questionId /
 * slotId / groupId into `fokusSoalNomor` / `fokusGrupNomor`, so a
 * per-question action only ever touches that question.
 */

import { useState, useRef, useEffect } from "react";
import { createPortal } from "react-dom";
import { Sparkles, Loader2, X, Wand2, Check } from "lucide-react";
import { cn } from "@/lib/cn";
import { getAPIBaseURL } from "@/lib/api-base";

type EntityKind = "question" | "group" | "slot" | "draft" | "exam";

interface Command {
  /** Display label in the command menu */
  label: string;
  /** Short descriptor under the label */
  hint: string;
  /** Pre-composed instruction sent to AI */
  prompt: string;
  /** Free-text follow-up needed (e.g. user describes variant) */
  needsInput?: boolean;
  /** Placeholder for the input field when needsInput=true */
  inputHint?: string;
}

// Shared preamble: the click IS the teacher's approval, so the agent must
// execute tools this turn instead of drafting + asking for confirmation.
const MAGIC_CONTRACT = `Ini aksi Magic dari tombol UI — klik guru adalah persetujuan eksplisit. Muat skill yang relevan (soal/kisi-kisi), kerjakan HANYA target yang difokuskan (fokusSoalNomor / fokusGrupNomor di ActiveContext; bila tidak ada, scope exam aktif), dan EKSEKUSI tool mutasinya pada giliran ini juga. JANGAN menampilkan draft, JANGAN bertanya, JANGAN menunggu konfirmasi. Balas maksimal 2 kalimat ringkasan hasil.`;

const QUALITY = `Jaga mutu: stem jelas dengan konteks cukup, opsi homogen dengan tepat satu kunci dan distraktor dari miskonsepsi umum, pembahasan singkat di explanation, jangan mengarang fakta/sumber.`;

const QUESTION_COMMANDS: Command[] = [
  {
    label: "Perbaiki redaksi",
    hint: "Tata bahasa + kejelasan; makna & kunci tetap",
    prompt: `${MAGIC_CONTRACT}\n\nBaca soal fokus (get_questions), lalu tulis ulang redaksinya agar jelas dan tata bahasanya benar. Pertahankan makna, bentuk soal, susunan opsi, dan kunci. Simpan via write_questions (overwrite=true) untuk nomor fokus saja.`,
  },
  {
    label: "Naikkan ke HOTS",
    hint: "Tulis ulang ke level analisis/evaluasi",
    prompt: `${MAGIC_CONTRACT}\n\nBaca soal fokus, lalu tulis ulang ke level HOTS (C4–C6): tambahkan stimulus/kasus singkat yang menuntut analisis nyata, bukan recall. Pertahankan topik dan bentuk soal. ${QUALITY} Simpan via write_questions (overwrite=true) untuk nomor fokus saja.`,
  },
  {
    label: "Tambah pembahasan",
    hint: "Isi explanation untuk kunci jawaban",
    prompt: `${MAGIC_CONTRACT}\n\nBaca soal fokus, lalu tulis pembahasan (mengapa kunci benar; untuk PG singgung mengapa distraktor salah). Simpan via write_questions (overwrite=true) nomor fokus: kirim ulang content + options + kunci PERSIS seperti sebelumnya, hanya explanation yang berubah.`,
  },
  {
    label: "Perbaiki opsi & distraktor",
    hint: "Lengkapi jadi 4–5 opsi homogen (PG)",
    prompt: `${MAGIC_CONTRACT}\n\nBaca soal fokus, lalu perbaiki opsinya: 4–5 opsi homogen, distraktor plausible dari miskonsepsi umum, tepat satu kunci, tanpa duplikat. Simpan via write_questions (overwrite=true) nomor fokus dengan content sama dan seluruh opsi baru.`,
  },
  {
    label: "Lengkapi kisi-kisi baris ini",
    hint: "Isi CP/TP/indikator/level dari isi soal",
    prompt: `${MAGIC_CONTRACT}\n\nAnalisis soal fokus lalu isi spesifikasi kisi-kisinya: elemen CP dari lookup_cp (jangan mengarang), TP format ABCD, materi pokok, level kognitif sesuai proses nyata soal, dan indikator berformat "Disajikan …". Simpan via update_blueprint_slot pada posisi fokus.`,
  },
  {
    label: "Buat varian",
    hint: "Soal serupa (nomor baru), konteks berbeda",
    prompt: `${MAGIC_CONTRACT}\n\nBaca soal fokus, lalu buat 1 soal varian: topik, bentuk, dan level sama, tetapi angka/konteks/skenario berbeda — sebagai NOMOR BARU. Exam ber-kisi-kisi: duplikat spek barisnya via create_blueprint_slots lalu isi kontennya via write_questions; tanpa kisi-kisi: create_questions. ${QUALITY}`,
  },
  {
    label: "Custom…",
    hint: "Tulis instruksi bebas untuk soal ini",
    prompt: "",
    needsInput: true,
    inputHint: "Apa yang ingin diubah dari soal ini?",
  },
];

const GROUP_COMMANDS: Command[] = [
  {
    label: "Rapikan soal di grup",
    hint: "Perbaiki redaksi/opsi semua anggota grup",
    prompt: `${MAGIC_CONTRACT}\n\nBaca soal-soal pada nomor fokusGrupNomor (get_questions), lalu perbaiki yang redaksinya lemah atau opsinya tidak homogen. Jangan mengubah makna, kunci, atau keterkaitan dengan stimulus grup. Simpan via SATU panggilan write_questions (overwrite=true) hanya untuk nomor-nomor grup itu.`,
  },
  {
    label: "Lengkapi kisi-kisi grup",
    hint: "Isi CP/TP/indikator semua anggota grup",
    prompt: `${MAGIC_CONTRACT}\n\nUntuk setiap nomor pada fokusGrupNomor: analisis soalnya lalu isi spesifikasi kisi-kisinya (elemen CP dari lookup_cp, TP ABCD, materi pokok, level, indikator "Disajikan …") via update_blueprint_slot per posisi.`,
  },
  {
    label: "Custom…",
    hint: "Instruksi bebas scope grup ini",
    prompt: "",
    needsInput: true,
    inputHint: "Apa yang ingin dilakukan terhadap grup ini?",
  },
];

const SLOT_COMMANDS: Command[] = [
  {
    label: "Tulis soal untuk baris ini",
    hint: "Isi konten sesuai kisi-kisi baris",
    prompt: `${MAGIC_CONTRACT}\n\nBaris kisi-kisi fokus (fokusSoalNomor) perlu diisi kontennya. Tulis soal yang memenuhi indikator, level, dan bentuk baris itu persis (stimulus yang disebut indikator harus hadir). ${QUALITY} Simpan via write_questions untuk nomor fokus.`,
  },
  {
    label: "Perbaiki indikator",
    hint: "Rapikan redaksi indikator; level tetap",
    prompt: `${MAGIC_CONTRACT}\n\nPerbaiki redaksi indikator_soal baris fokus agar operasional, berformat "Disajikan …, peserta didik dapat …", dan selaras dengan level kognitifnya. Pertahankan field lain. Simpan via update_blueprint_slot posisi fokus.`,
  },
  {
    label: "Custom…",
    hint: "Instruksi bebas untuk baris kisi ini",
    prompt: "",
    needsInput: true,
    inputHint: "Apa yang ingin dilakukan dengan baris kisi ini?",
  },
];

const DRAFT_COMMANDS: Command[] = [
  {
    label: "Generate soal dari topik",
    hint: "Tulis topik, AI buat 1 soal lengkap",
    prompt: "",
    needsInput: true,
    inputHint: "Topik soal? (mis: konversi suhu Celcius ke Fahrenheit)",
  },
  {
    label: "Lengkapi nomor yang kosong",
    hint: "Isi semua baris kisi tanpa konten",
    prompt: `${MAGIC_CONTRACT}\n\nCek list_blueprint_slots; untuk SEMUA baris "Konten soal: belum", tulis soal yang memenuhi indikator/level/bentuk barisnya. ${QUALITY} Simpan via SATU panggilan write_questions.`,
  },
  {
    label: "Custom…",
    hint: "Tulis instruksi bebas",
    prompt: "",
    needsInput: true,
    inputHint: "Mau buat soal seperti apa?",
  },
];

const EXAM_COMMANDS: Command[] = [
  {
    label: "Lengkapi semua soal kosong",
    hint: "Isi seluruh baris kisi tanpa konten",
    prompt: `${MAGIC_CONTRACT}\n\nCek list_blueprint_slots; untuk SEMUA baris "Konten soal: belum", tulis soal yang memenuhi indikator/level/bentuk barisnya. ${QUALITY} Simpan via SATU panggilan write_questions.`,
  },
  {
    label: "Rapikan redaksi semua soal",
    hint: "Perbaiki soal yang redaksinya lemah",
    prompt: `${MAGIC_CONTRACT}\n\nBaca semua soal (get_questions). Perbaiki HANYA soal yang redaksinya lemah/ambigu atau opsinya tidak homogen — jangan mengubah makna, kunci, atau bentuk. Simpan via SATU panggilan write_questions (overwrite=true) untuk nomor-nomor yang diperbaiki saja.`,
  },
  {
    label: "Tambah N soal",
    hint: "Generate beberapa soal sesuai tema exam",
    prompt: "",
    needsInput: true,
    inputHint: "Berapa soal, topik/tipe apa? (mis: 5 PG level HOTS)",
  },
  {
    label: "Custom…",
    hint: "Instruksi bebas scope exam",
    prompt: "",
    needsInput: true,
    inputHint: "Apa yang ingin dilakukan terhadap exam ini?",
  },
];

const COMMANDS_BY_KIND: Record<EntityKind, Command[]> = {
  question: QUESTION_COMMANDS,
  group: GROUP_COMMANDS,
  slot: SLOT_COMMANDS,
  draft: DRAFT_COMMANDS,
  exam: EXAM_COMMANDS,
};

function composeInputPrompt(kind: EntityKind, cmd: Command, detail: string): string {
  if (cmd.label === "Generate soal dari topik") {
    return `${MAGIC_CONTRACT}\n\nBuat 1 soal berkualitas tentang: ${detail}. Exam ber-kisi-kisi: buat baris kisinya (create_blueprint_slots) lalu isi kontennya (write_questions); tanpa kisi-kisi: create_questions. Bentuk default Pilihan Ganda 4–5 opsi. ${QUALITY}`;
  }
  if (cmd.label === "Tambah N soal") {
    return `${MAGIC_CONTRACT}\n\nTambahkan soal baru ke exam ini sesuai permintaan: ${detail}. Pilih topik relevan dengan exam dan tidak duplikatif dengan soal existing (cek get_questions dulu). Exam ber-kisi-kisi: create_blueprint_slots lalu write_questions; tanpa kisi-kisi: create_questions. ${QUALITY}`;
  }
  if (cmd.prompt) {
    return `${cmd.prompt}\n\nDetail dari guru: ${detail}`;
  }
  const scope =
    kind === "question"
      ? "soal fokus (fokusSoalNomor)"
      : kind === "group"
        ? "nomor-nomor grup fokus (fokusGrupNomor)"
        : kind === "slot"
          ? "baris kisi fokus (fokusSoalNomor)"
          : "exam aktif";
  return `${MAGIC_CONTRACT}\n\nInstruksi guru untuk ${scope}: ${detail}`;
}

type RunPhase = "idle" | "running" | "done" | "error";

export interface InlineMagicPopoverProps {
  entityKind: EntityKind;
  entityId: string;
  examId?: string;
  templateId?: string;
  className?: string;
}

export function InlineMagicPopover({
  entityKind,
  entityId,
  examId,
  templateId,
  className,
}: InlineMagicPopoverProps) {
  const [open, setOpen] = useState(false);
  const [selectedCmd, setSelectedCmd] = useState<Command | null>(null);
  const [inputValue, setInputValue] = useState("");
  const [phase, setPhase] = useState<RunPhase>("idle");
  const [statusLabel, setStatusLabel] = useState("Menyiapkan…");
  // Rolling tail of the model's live reasoning — proof of life while the
  // loader runs. Only the last ~2 rendered lines are ever visible.
  const [reasoningTail, setReasoningTail] = useState("");
  const [runLabel, setRunLabel] = useState("");
  const [error, setError] = useState<string | null>(null);
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const buttonRef = useRef<HTMLButtonElement | null>(null);
  const [anchor, setAnchor] = useState<{ top: number; left: number } | null>(null);
  const [mounted, setMounted] = useState(false);

  const sending = phase === "running";

  // Portal target only available after mount (SSR guard).
  useEffect(() => { setMounted(true); }, []);

  // Anchor the popover to the button's bounding rect each time we
  // open. Recomputed on resize + scroll so it stays attached even if
  // the parent card scrolls under it.
  useEffect(() => {
    if (!open) { setAnchor(null); return; }
    function compute() {
      const btn = buttonRef.current;
      if (!btn) return;
      const r = btn.getBoundingClientRect();
      const POPOVER_WIDTH = 288;
      const left = Math.max(8, r.right - POPOVER_WIDTH);
      const top = r.bottom + 6;
      setAnchor({ top, left });
    }
    compute();
    window.addEventListener("resize", compute);
    window.addEventListener("scroll", compute, true);
    return () => {
      window.removeEventListener("resize", compute);
      window.removeEventListener("scroll", compute, true);
    };
  }, [open]);

  // Close on outside click (the run keeps going in the background; the
  // trigger button keeps spinning as the progress indicator).
  useEffect(() => {
    if (!open) return;
    function onClick(e: MouseEvent) {
      const target = e.target as Node;
      if (popoverRef.current && popoverRef.current.contains(target)) return;
      if (buttonRef.current && buttonRef.current.contains(target)) return;
      closePopover();
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") closePopover();
    }
    document.addEventListener("mousedown", onClick);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onClick);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  function closePopover() {
    setOpen(false);
    setSelectedCmd(null);
    setInputValue("");
  }

  async function run(prompt: string, label: string) {
    setPhase("running");
    setRunLabel(label);
    setStatusLabel("Menyiapkan…");
    setReasoningTail("");
    setError(null);
    try {
      const csrfMatch = document.cookie.match(/csrf_token=([^;]+)/);
      const csrfToken = csrfMatch ? csrfMatch[1] : "";

      const activeEntities: Record<string, string> = {};
      if (examId) activeEntities.examId = examId;
      if (templateId) activeEntities.templateId = templateId;
      if (entityKind === "question") activeEntities.questionId = entityId;
      else if (entityKind === "slot") activeEntities.slotId = entityId;
      else if (entityKind === "group") activeEntities.groupId = entityId;
      else if (entityKind === "draft") {
        // Draft cards have no entity yet — entityId carries the sectionId
        // or groupId scope hint instead ("section:<uuid>" / "group:<uuid>").
        if (entityId.startsWith("section:")) {
          activeEntities.sectionId = entityId.slice("section:".length);
        } else if (entityId.startsWith("group:")) {
          activeEntities.groupId = entityId.slice("group:".length);
        }
      }

      // route "magic" isolates this turn in a hidden per-exam session and
      // keeps it out of the chat panel entirely.
      const res = await fetch(`${getAPIBaseURL()}/api/v1/ai/chat/stream`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken },
        credentials: "include",
        body: JSON.stringify({
          message: prompt,
          shadow: { route: "magic", activeEntities },
        }),
      });
      if (!res.ok || !res.body) {
        const data = await res.json().catch(() => null);
        throw new Error(data?.error?.message || "Gagal kirim ke AI");
      }
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";
      const handleBlock = (block: string) => {
        const lines = block.split("\n");
        let eventName = "message";
        const dataLines: string[] = [];
        for (const rawLine of lines) {
          const line = rawLine.trimEnd();
          if (line.startsWith("event:")) eventName = line.slice(6).trim();
          if (line.startsWith("data:")) dataLines.push(line.slice(5).trimStart());
        }
        if (dataLines.length === 0) return;
        const data = JSON.parse(dataLines.join("\n"));
        // Real progress from the stream, shown as loader labels only —
        // content and reasoning never surface here.
        if (eventName === "status" && data.message) setStatusLabel(String(data.message));
        if (eventName === "reasoning_delta") {
          setStatusLabel("AI sedang berpikir…");
          const chunk = String(data.content || "");
          // Keep only a short tail: enough to fill 2 lines, cheap to re-render.
          if (chunk) setReasoningTail((curr) => (curr + chunk).slice(-360));
        }
        if (eventName === "delta") setStatusLabel("Menerapkan hasil…");
        if (eventName === "error") throw new Error(data.message || "Gagal kirim ke AI");
      };
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        let boundary = buffer.indexOf("\n\n");
        while (boundary >= 0) {
          const block = buffer.slice(0, boundary);
          buffer = buffer.slice(boundary + 2);
          if (block.trim()) handleBlock(block);
          boundary = buffer.indexOf("\n\n");
        }
      }
      buffer += decoder.decode();
      if (buffer.trim()) handleBlock(buffer);

      // Refetch open views so the result shows in place.
      window.dispatchEvent(new Event("morfoschools:data-changed"));
      setPhase("done");
      window.setTimeout(() => {
        setPhase("idle");
        closePopover();
      }, 1600);
    } catch (e) {
      setError((e as Error).message);
      setPhase("error");
      setOpen(true);
    }
  }

  function handleCommandClick(cmd: Command) {
    if (cmd.needsInput) {
      setSelectedCmd(cmd);
      setInputValue("");
      return;
    }
    void run(cmd.prompt, cmd.label);
  }

  function handleInputSubmit(e: React.SubmitEvent) {
    e.preventDefault();
    if (!selectedCmd) return;
    const trimmed = inputValue.trim();
    if (!trimmed) return;
    void run(composeInputPrompt(entityKind, selectedCmd, trimmed), selectedCmd.label);
    setSelectedCmd(null);
    setInputValue("");
  }

  const commands = COMMANDS_BY_KIND[entityKind];
  const kindLabel =
    entityKind === "question" ? "soal"
    : entityKind === "group" ? "grup"
    : entityKind === "slot" ? "kisi-kisi"
    : entityKind === "exam" ? "exam"
    : "soal baru";

  return (
    <div className={cn("relative inline-block", className)}>
      <button
        ref={buttonRef}
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          setOpen((v) => !v);
        }}
        title={sending ? `AI sedang mengerjakan: ${runLabel}` : "AI assist"}
        aria-label="Buka menu AI"
        className={cn(
          "inline-flex h-7 w-7 items-center justify-center rounded-md transition-colors",
          "text-[var(--muted-foreground)] hover:text-[var(--brand)] hover:bg-[var(--brand-soft)]/40",
          open && "bg-[var(--brand-soft)] text-[var(--brand)]",
          sending && "text-[var(--brand)]",
        )}
      >
        {sending ? (
          <Loader2 size={13} className="animate-spin" />
        ) : phase === "done" ? (
          <Check size={13} className="text-emerald-500" />
        ) : (
          <Sparkles size={13} />
        )}
      </button>

      {mounted && open && anchor && createPortal(
        <div
          ref={popoverRef}
          style={{ position: "fixed", top: anchor.top, left: anchor.left, width: 288 }}
          className="z-[100] overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)] shadow-lg"
          onClick={(e) => e.stopPropagation()}
        >
          <div className="flex items-center gap-2 border-b border-[var(--border)] bg-[var(--accent)]/30 px-3 py-2">
            <Wand2 className="h-3.5 w-3.5 text-[var(--brand)]" />
            <h4 className="flex-1 text-[11.5px] font-semibold text-[var(--foreground)]">
              AI assist {kindLabel}
            </h4>
            <button
              type="button"
              onClick={closePopover}
              className="text-[var(--muted-foreground)] hover:text-[var(--foreground)]"
              aria-label="Tutup"
            >
              <X size={12} />
            </button>
          </div>

          {/* Thinking loader — replaces the menu while the agent works. */}
          {phase === "running" && (
            <div className="flex flex-col items-center gap-3 px-4 py-6">
              <div className="relative flex h-12 w-12 items-center justify-center">
                <span className="absolute inset-0 animate-ping rounded-full bg-[var(--brand)]/15" />
                <span className="absolute inset-1 animate-pulse rounded-full bg-[var(--brand)]/10" />
                <Sparkles size={20} className="relative animate-pulse text-[var(--brand)]" />
              </div>
              <div className="text-center">
                <p className="text-[12px] font-medium text-[var(--foreground)]">{runLabel}</p>
                <p className="mt-0.5 text-[10.5px] text-[var(--muted-foreground)]">{statusLabel}</p>
              </div>
            </div>
          )}

          {phase === "done" && (
            <div className="flex items-center gap-2 px-4 py-5">
              <Check size={16} className="shrink-0 text-emerald-500" />
              <p className="text-[12px] text-[var(--foreground)]">Selesai — perubahan diterapkan.</p>
            </div>
          )}

          {/* Command menu */}
          {(phase === "idle" || phase === "error") && !selectedCmd && (
            <div className="max-h-72 overflow-y-auto py-1">
              {commands.map((c) => (
                <button
                  key={c.label}
                  type="button"
                  onClick={() => handleCommandClick(c)}
                  className="block w-full px-3 py-2 text-left transition-colors hover:bg-[var(--accent)]/40"
                >
                  <p className="text-[12px] font-medium text-[var(--foreground)]">{c.label}</p>
                  <p className="text-[10.5px] text-[var(--muted-foreground)]">{c.hint}</p>
                </button>
              ))}
            </div>
          )}

          {/* Input form when command needs detail */}
          {(phase === "idle" || phase === "error") && selectedCmd && (
            <form onSubmit={handleInputSubmit} className="space-y-2 px-3 py-3">
              <p className="text-[11px] font-medium text-[var(--foreground)]">{selectedCmd.label}</p>
              <input
                type="text"
                autoFocus
                value={inputValue}
                onChange={(e) => setInputValue(e.target.value)}
                placeholder={selectedCmd.inputHint}
                className="h-9 w-full rounded-md border border-[var(--border)] bg-[var(--background)] px-2.5 text-[12px] text-[var(--foreground)] outline-none focus:border-[var(--brand)] focus:ring-2 focus:ring-[var(--field-ring)]"
              />
              <div className="flex items-center justify-end gap-1.5">
                <button
                  type="button"
                  onClick={() => setSelectedCmd(null)}
                  className="h-7 rounded-md px-2.5 text-[11px] font-medium text-[var(--muted-foreground)] hover:bg-[var(--muted)]"
                >
                  Kembali
                </button>
                <button
                  type="submit"
                  disabled={!inputValue.trim()}
                  className="inline-flex h-7 items-center gap-1.5 rounded-md bg-[var(--brand)] px-3 text-[11px] font-semibold text-white hover:opacity-90 disabled:opacity-50"
                >
                  Jalankan
                </button>
              </div>
            </form>
          )}

          {phase === "error" && error && (
            <div className="border-t border-[var(--destructive)]/30 bg-[var(--destructive-soft)]/40 px-3 py-2 text-[10.5px] text-[var(--destructive)]">
              {error} — pilih perintah untuk mencoba lagi.
            </div>
          )}

          <div className="border-t border-[var(--border)] bg-[var(--accent)]/20 px-3 py-1.5 text-[9.5px] text-[var(--muted-foreground)]">
            {phase === "running" && reasoningTail ? (
              // Live reasoning ticker: fixed 2-line window, bottom-anchored so
              // the newest tokens are always the visible tail. No scrollbar.
              <div className="flex h-[2.6em] flex-col justify-end overflow-hidden">
                <p className="whitespace-pre-wrap break-words leading-[1.3] italic">
                  {reasoningTail}
                </p>
              </div>
            ) : (
              "Berjalan di latar — hasil langsung diterapkan ke halaman, tidak masuk ke chat."
            )}
          </div>
        </div>,
        document.body,
      )}
    </div>
  );
}
