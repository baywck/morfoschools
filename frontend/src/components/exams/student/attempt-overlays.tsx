"use client";

import { useState } from "react";
import { AlertTriangle, Lock, Maximize, Send } from "lucide-react";
import { TextareaField } from "@/components/ui/textarea-field";

const overlayShell =
  "fixed inset-0 z-50 flex items-center justify-center bg-[var(--background)]/85 p-4 backdrop-blur-md";

/**
 * Peringatan pelanggaran. Muncul setelah server menghitung, jadi angka yang
 * ditampilkan adalah angka resmi — bukan tebakan browser.
 */
export function ViolationOverlay({
  violationCount,
  maxViolations,
  needsFullscreen,
  onResume,
}: {
  violationCount: number;
  maxViolations: number;
  needsFullscreen: boolean;
  onResume: () => void;
}) {
  const remaining = Math.max(0, maxViolations - violationCount);
  return (
    <div className={overlayShell} role="alertdialog" aria-modal="true" aria-labelledby="violation-title">
      <div className="w-full max-w-md rounded-2xl border border-[var(--warning)] bg-[var(--card)] p-6 text-center shadow-xl">
        <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-[var(--warning-soft)] text-[var(--warning)]">
          <AlertTriangle size={22} />
        </div>
        <h2 id="violation-title" className="text-[15px] font-bold text-[var(--foreground)]">Pelanggaran tercatat</h2>
        <p className="mt-1.5 text-[12px] leading-relaxed text-[var(--muted-foreground)]">
          Kamu meninggalkan halaman ujian. Kejadian ini tercatat dan dilaporkan ke gurumu.
        </p>

        <div className="my-4 rounded-xl bg-[var(--muted)] px-4 py-3">
          <p className="text-[22px] font-bold tabular-nums text-[var(--foreground)]">
            {violationCount}
            <span className="text-[13px] font-medium text-[var(--muted-foreground)]"> / {maxViolations}</span>
          </p>
          <p className="mt-0.5 text-[11px] text-[var(--muted-foreground)]">
            {remaining > 0
              ? `Sisa ${remaining} kesempatan sebelum ujian dikunci.`
              : "Kesempatan habis."}
          </p>
        </div>

        <button
          type="button"
          onClick={onResume}
          autoFocus
          className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[var(--primary)] text-[13px] font-semibold text-[var(--primary-foreground)] transition-all hover:opacity-90 active:scale-[0.98]"
        >
          {needsFullscreen ? <><Maximize size={15} /> Kembali ke layar penuh</> : "Lanjutkan ujian"}
        </button>
      </div>
    </div>
  );
}

/**
 * Layar beku. Waktu sudah berhenti di server; siswa menulis penjelasan, guru
 * pengawas yang membuka. Tidak ada tombol keluar di sini — itu memang inti
 * dari mekanismenya.
 */
export function FrozenOverlay({
  violationCount,
  statementSent,
  onSendStatement,
}: {
  violationCount: number;
  statementSent: boolean;
  onSendStatement: (statement: string) => Promise<void>;
}) {
  const [statement, setStatement] = useState("");
  const [sending, setSending] = useState(false);

  async function send() {
    if (!statement.trim()) return;
    setSending(true);
    await onSendStatement(statement.trim());
    setSending(false);
  }

  return (
    <div className={overlayShell} role="alertdialog" aria-modal="true" aria-labelledby="frozen-title">
      <div className="w-full max-w-md rounded-2xl border border-[var(--danger)] bg-[var(--card)] p-6 shadow-xl">
        <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-[var(--danger-soft)] text-[var(--danger)]">
          <Lock size={22} />
        </div>
        <h2 id="frozen-title" className="text-center text-[15px] font-bold text-[var(--foreground)]">Ujian terkunci</h2>
        <p className="mt-1.5 text-center text-[12px] leading-relaxed text-[var(--muted-foreground)]">
          Kamu melakukan {violationCount} pelanggaran. Waktu ujian sudah dihentikan dan tidak akan berkurang selama terkunci.
          Jawabanmu tersimpan aman.
        </p>

        {statementSent ? (
          <div className="mt-5 rounded-xl border border-[var(--border)] bg-[var(--accent)] px-4 py-4 text-center">
            <span className="mx-auto mb-2 block h-5 w-5 animate-spin rounded-full border-2 border-[var(--muted-foreground)] border-r-transparent" />
            <p className="text-[12px] font-semibold text-[var(--foreground)]">Menunggu guru pengawas</p>
            <p className="mt-0.5 text-[11px] text-[var(--muted-foreground)]">
              Penjelasanmu sudah terkirim. Halaman ini akan lanjut sendiri begitu ujian dibuka.
            </p>
          </div>
        ) : (
          <div className="mt-5 space-y-3">
            <TextareaField
              label="Jelaskan apa yang terjadi"
              rows={4}
              value={statement}
              onChange={(e) => setStatement(e.target.value)}
              helperText="Penjelasan ini dibaca guru pengawas sebelum membuka ujianmu."
            />
            <button
              type="button"
              onClick={() => void send()}
              disabled={sending || !statement.trim()}
              className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[var(--primary)] text-[13px] font-semibold text-[var(--primary-foreground)] transition-all hover:opacity-90 active:scale-[0.98] disabled:opacity-50"
            >
              {sending
                ? <span className="h-4 w-4 animate-spin rounded-full border-2 border-current border-r-transparent" />
                : <Send size={15} />}
              Kirim ke guru pengawas
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
