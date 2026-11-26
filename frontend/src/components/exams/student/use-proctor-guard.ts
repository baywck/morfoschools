"use client";

import { useCallback, useEffect, useRef } from "react";
import type { ExamPolicy } from "@/lib/modules-api";

export type ViolationType = "fullscreen_exit" | "tab_switch" | "window_blur" | "copy_paste";

interface PendingEvent {
  type: string;
  detail?: string;
}

/**
 * Sisi klien dari anti-cheat. Perannya hanya MELAPOR — server yang
 * menghitung dan memutuskan pembekuan, karena browser yang melapor justru
 * adalah pihak yang sedang diawasi. Blokir di sini adalah penghalang
 * kenyamanan (mencegah salin tak sengaja), bukan jaminan keamanan.
 *
 * Deteksi devtools sengaja tidak dibuat: tidak reliable, sering salah
 * tuduh di layar kecil, dan hanya memicu perlombaan yang tidak bisa
 * dimenangkan.
 */
export function useProctorGuard({
  policy,
  active,
  onViolations,
}: {
  policy: ExamPolicy | null;
  /** false saat attempt beku, sudah dikumpulkan, atau masih memuat. */
  active: boolean;
  onViolations: (events: PendingEvent[]) => void;
}) {
  const queue = useRef<PendingEvent[]>([]);
  const flushTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const onViolationsRef = useRef(onViolations);
  onViolationsRef.current = onViolations;

  const enabled = !!policy?.proctoringEnabled && active;

  // Pelanggaran dikumpulkan sebentar sebelum dikirim: keluar dari fullscreen
  // sering memicu blur DAN fullscreenchange dalam milidetik yang sama, dan
  // itu satu perbuatan, bukan dua.
  const report = useCallback((type: ViolationType, detail?: string) => {
    if (queue.current.some((e) => e.type === type)) return;
    queue.current.push({ type, detail });
    if (flushTimer.current) return;
    flushTimer.current = setTimeout(() => {
      const batch = queue.current;
      queue.current = [];
      flushTimer.current = null;
      if (batch.length > 0) onViolationsRef.current(batch);
    }, 400);
  }, []);

  useEffect(() => {
    if (!enabled || !policy) return;

    const handlers: Array<[keyof DocumentEventMap | keyof WindowEventMap, EventTarget, EventListener]> = [];
    const on = (target: EventTarget, event: string, fn: EventListener, opts?: AddEventListenerOptions) => {
      target.addEventListener(event, fn, opts);
      handlers.push([event as keyof DocumentEventMap, target, fn]);
    };

    if (policy.requireFullscreen) {
      on(document, "fullscreenchange", () => {
        if (!document.fullscreenElement) report("fullscreen_exit");
      });
    }

    if (policy.blockTabSwitch) {
      on(document, "visibilitychange", () => {
        if (document.hidden) report("tab_switch");
      });
      // blur menangkap perpindahan ke aplikasi lain yang tidak menyembunyikan
      // tab (jendela berdampingan, alt-tab di sebagian window manager).
      on(window, "blur", () => report("window_blur"));
    }

    if (policy.blockCopyPaste) {
      const block = (e: Event) => {
        e.preventDefault();
        report("copy_paste", e.type);
      };
      on(document, "copy", block);
      on(document, "cut", block);
      on(document, "paste", block);
      // Klik kanan, seleksi, dan drag hanya DICEGAH, tidak dihitung sebagai
      // pelanggaran: ketiganya sering refleks atau tidak sengaja, dan
      // menghabiskan jatah pelanggaran siswa karenanya terlalu keras.
      // Menyeret teks terpilih ke aplikasi lain tidak memicu event copy,
      // jadi harus ditutup sendiri.
      //
      // Kolom jawaban dikecualikan — memblokir seleksi di dalam textarea
      // berarti siswa tidak bisa menyunting tulisan esainya sendiri.
      const inAnswerField = (e: Event) => {
        const el = e.target as HTMLElement | null;
        return !!el?.closest?.("input, textarea, [contenteditable='true']");
      };
      const blockUnlessTyping = (e: Event) => {
        if (!inAnswerField(e)) e.preventDefault();
      };
      on(document, "contextmenu", blockUnlessTyping);
      on(document, "selectstart", blockUnlessTyping);
      on(document, "dragstart", blockUnlessTyping);
    }

    return () => {
      for (const [event, target, fn] of handlers) {
        target.removeEventListener(event as string, fn);
      }
    };
  }, [enabled, policy, report]);

  // Menutup tab di tengah ujian tidak bisa dicegah, tapi bisa dipastikan
  // disengaja.
  useEffect(() => {
    if (!active) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [active]);

  const requestFullscreen = useCallback(async () => {
    if (document.fullscreenElement) return true;
    try {
      await document.documentElement.requestFullscreen();
      return true;
    } catch {
      // Ditolak browser atau tidak didukung (iOS Safari). Ujian tetap jalan;
      // keluar-fullscreen hanya tidak bisa dideteksi.
      return false;
    }
  }, []);

  return { requestFullscreen };
}
