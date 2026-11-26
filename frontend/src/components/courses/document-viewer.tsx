"use client";

/**
 * DocumentViewer — in-portal reader for lesson/resource files so students
 * read materials without downloading. PDF renders natively in an iframe;
 * docx/pptx/xlsx go through the Microsoft Office Online embed viewer (files
 * live on the public R2 assets domain with unguessable keys, same exposure
 * class as direct links). Anything else falls back to Google gview.
 */

import { useState } from "react";
import { Download, RefreshCw } from "lucide-react";
import { cn } from "@/lib/cn";

const PDF_RE = /\.pdf(\?|#|$)/i;
const OFFICE_RE = /\.(docx?|pptx?|xlsx?)(\?|#|$)/i;

export function isPdfUrl(url: string) {
  return PDF_RE.test(url);
}

function kindLabel(url: string) {
  if (PDF_RE.test(url)) return "PDF";
  const m = OFFICE_RE.exec(url);
  if (!m) return "Dokumen";
  const ext = m[1].toLowerCase();
  if (ext.startsWith("doc")) return "Dokumen Word";
  if (ext.startsWith("ppt")) return "Presentasi PowerPoint";
  return "Spreadsheet Excel";
}

export function DocumentViewer({
  url,
  height = "70vh",
  theater = false,
}: {
  url: string;
  height?: string;
  theater?: boolean;
}) {
  const [nonce, setNonce] = useState(0);
  const src = PDF_RE.test(url)
    ? url
    : OFFICE_RE.test(url)
      ? `https://view.officeapps.live.com/op/embed.aspx?src=${encodeURIComponent(url)}`
      : `https://docs.google.com/gview?embedded=1&url=${encodeURIComponent(url)}`;

  return (
    <div
      className={cn(
        "overflow-hidden bg-[var(--card)]",
        theater
          ? "flex h-full flex-col"
          : "rounded-xl border border-[var(--border)]",
      )}
    >
      <div className="flex items-center justify-between gap-2 border-b border-[var(--border)] bg-[var(--accent)] px-3 py-1.5">
        <p className="truncate text-[11px] font-medium text-[var(--muted-foreground)]">
          {kindLabel(url)}
        </p>
        <div className="flex items-center gap-0.5">
          <button
            type="button"
            title="Muat ulang viewer"
            onClick={() => setNonce((n) => n + 1)}
            className="rounded-lg p-1.5 text-[var(--muted-foreground)] transition-colors hover:bg-[var(--muted)] hover:text-[var(--foreground)]"
          >
            <RefreshCw size={13} />
          </button>
          <a
            href={url}
            target="_blank"
            rel="noreferrer"
            title="Buka di tab baru / unduh"
            className="rounded-lg p-1.5 text-[var(--muted-foreground)] transition-colors hover:bg-[var(--muted)] hover:text-[var(--foreground)]"
          >
            <Download size={13} />
          </a>
        </div>
      </div>
      <iframe
        key={nonce}
        src={src}
        title="Dokumen materi"
        className={cn("w-full bg-white", theater && "min-h-0 flex-1")}
        style={{ height: theater ? "100%" : height }}
      />
    </div>
  );
}
