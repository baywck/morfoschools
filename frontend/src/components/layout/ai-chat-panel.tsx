"use client";

import * as React from "react";
import { useState, useRef, useEffect, useCallback, memo } from "react";
import { createPortal } from "react-dom";
import {
  Bot,
  Loader2,
  SendHorizontal,
  Sparkles,
  X,
  GraduationCap,
  Plus,
  Paperclip,
  Image,
  FileCode,
  ChevronDown,
  Check,
  Zap,
  Trash2,
  Maximize2,
  Lightbulb,
  StopCircle,
} from "lucide-react";
import { usePathname, useRouter } from "next/navigation";
import { useActivePageTitle } from "@/lib/active-page-title";
import { cn } from "@/lib/cn";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import {
  collectMarkdownTableLines,
  getSmartTableColumnWidths,
  isMarkdownTableSeparator,
  isMarkdownTableStart,
  parseMarkdownTableRow,
} from "./ai-chat-table-utils";
import { getCsrfToken } from "@/lib/api-client";
import { getAPIBaseURL } from "@/lib/api-base";
import { listAIModels } from "@/lib/modules-api";
import katex from "katex";
import "katex/dist/katex.min.css";

type SuggestedAction = {
  id: string;
  label: string;
  type: "send_message";
  message: string;
};

type ChatMessage = {
  role: "user" | "assistant";
  content: string;
  reasoningContent?: string;
  reasoningDurationMs?: number;
  reasoningOpen?: boolean;
  suggestedActions?: SuggestedAction[];
};

// --- Model Selector ---

interface Model {
  id: string;
  name: string;
  description: string;
  icon: React.ReactNode;
  badge?: string;
}

const fallbackModels: Model[] = [
  {
    id: "morfoschools",
    name: "Morfoschools",
    description: "Default school AI",
    icon: <Zap className="h-3.5 w-3.5 text-[var(--brand)]" />,
    badge: "Default",
  },
];

function ModelSelector() {
  const [open, setOpen] = useState(false);
  const [models, setModels] = useState<Model[]>(fallbackModels);
  const [selected, setSelected] = useState(() => {
    const stored = localStorage.getItem('morfoschools-ai-model');
    return stored ? { id: stored, name: stored } as Model : fallbackModels[0];
  });
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function handleClick(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node))
        setOpen(false);
    }
    document.addEventListener("mousedown", handleClick);
    return () => document.removeEventListener("mousedown", handleClick);
  }, []);

  useEffect(() => {
    let cancelled = false;
    async function loadModels() {
      const res = await listAIModels();
      if (cancelled || res.error || !res.data?.models?.length) return;
      const next = res.data.models.map((model, index) => ({
        id: model.id,
        name: model.id,
        description: `${res.data!.scope} provider`,
        icon:
          index === 0 ? (
            <Zap className="h-3.5 w-3.5 text-[var(--brand)]" />
          ) : (
            <Sparkles className="h-3.5 w-3.5 text-[var(--success)]" />
          ),
        badge: model.id === res.data!.defaultModel ? "Default" : undefined,
      }));
      setModels(next);

      // Respect user's localStorage preference, fallback to API default
      const storedModel = localStorage.getItem('morfoschools-ai-model');
      const storedInList = next.find((m) => m.id === storedModel);
      const defaultModel = next.find((model) => model.id === res.data!.defaultModel) || next[0];
      const selectedModel = storedInList || defaultModel;

      setSelected(selectedModel);
      localStorage.setItem('morfoschools-ai-model', selectedModel.id);
    }
    loadModels();
    window.addEventListener("morfoschools:ai-settings-changed", loadModels);
    return () => {
      cancelled = true;
      window.removeEventListener(
        "morfoschools:ai-settings-changed",
        loadModels,
      );
    };
  }, []);

  return (
    <div className="relative" ref={ref}>
      <button
        onClick={() => setOpen((v) => !v)}
        className="flex items-center gap-1.5 px-2 py-1 rounded-lg text-[11px] font-medium text-[var(--shell-muted)] hover:text-[var(--shell-foreground)] hover:bg-[var(--shell-hover)] transition-colors"
      >
        {selected.icon}
        <span>{selected.name}</span>
        <ChevronDown
          className={cn("h-3 w-3 transition-transform", open && "rotate-180")}
        />
      </button>

      {open && (
        <div className="absolute bottom-full left-0 mb-1 w-48 rounded-xl border border-[var(--shell-border,var(--border))] bg-[var(--shell-elevated,var(--card))]/95 backdrop-blur-xl p-1 shadow-lg z-50">
          <p className="px-2.5 py-1 text-[9px] font-semibold uppercase tracking-wider text-[var(--shell-muted)]">
            Select Model
          </p>
          {models.map((model) => (
            <button
              key={model.id}
              onClick={() => {
                setSelected(model);
                localStorage.setItem('morfoschools-ai-model', model.id);
                setOpen(false);
              }}
              className={cn(
                "w-full flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg text-left transition-colors",
                selected.id === model.id
                  ? "bg-[var(--shell-active)] text-[var(--shell-foreground)]"
                  : "text-[var(--shell-muted)] hover:bg-[var(--shell-hover)] hover:text-[var(--shell-foreground)]",
              )}
            >
              {model.icon}
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-1.5">
                  <span className="text-[11px] font-medium">{model.name}</span>
                  {model.badge && (
                    <span className="text-[9px] px-1.5 py-0.5 rounded-full bg-[var(--brand)]/20 text-[var(--brand)]">
                      {model.badge}
                    </span>
                  )}
                </div>
                <span className="text-[10px] text-[var(--shell-muted)]">
                  {model.description}
                </span>
              </div>
              {selected.id === model.id && (
                <Check className="h-3.5 w-3.5 text-[var(--brand)]" />
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// --- Attach Menu ---

function AttachMenu() {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function handleClick(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node))
        setOpen(false);
    }
    document.addEventListener("mousedown", handleClick);
    return () => document.removeEventListener("mousedown", handleClick);
  }, []);

  return (
    <div className="relative" ref={ref}>
      <button
        onClick={() => setOpen((v) => !v)}
        className="flex h-7 w-7 items-center justify-center rounded-lg bg-[var(--shell-active)] text-[var(--shell-muted)] hover:bg-[var(--shell-hover)] hover:text-[var(--shell-foreground)] transition-colors"
      >
        <Plus
          className={cn(
            "h-3.5 w-3.5 transition-transform",
            open && "rotate-45",
          )}
        />
      </button>

      {open && (
        <div className="absolute bottom-full left-0 mb-1 w-40 rounded-xl border border-[var(--shell-border,var(--border))] bg-[var(--shell-elevated,var(--card))]/95 backdrop-blur-xl p-1 shadow-lg z-50">
          {[
            {
              icon: <Paperclip className="h-3.5 w-3.5" />,
              label: "Upload file",
            },
            { icon: <Image className="h-3.5 w-3.5" />, label: "Add image" },
            {
              icon: <FileCode className="h-3.5 w-3.5" />,
              label: "Import code",
            },
          ].map((item, i) => (
            <button
              key={i}
              onClick={() => setOpen(false)}
              className="w-full flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg text-[11px] text-[var(--shell-muted)] hover:bg-[var(--shell-hover)] hover:text-[var(--shell-foreground)] transition-colors"
            >
              {item.icon}
              {item.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// --- Message Renderer ---

function renderMessageContent(content: string) {
  const blueprint = splitBlueprintSlotBlocks(content);
  if (blueprint.blocks.length >= 2) {
    return (
      <BlueprintSlotCards
        header={blueprint.header}
        blocks={blueprint.blocks}
        footer={blueprint.footer}
      />
    );
  }

  const lines = content.split("\n");
  const elements: React.ReactNode[] = [];
  let listItems: { text: string; ordered: boolean }[] = [];

  function flushList() {
    if (listItems.length === 0) return;
    const ordered = listItems.every((item) => item.ordered);
    const children = listItems.map((item, i) => (
      <li key={i} className={ordered ? "pl-1" : "flex items-start gap-2"}>
        {!ordered && (
          <span className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--brand)] opacity-70" />
        )}
        <span>{renderInline(item.text)}</span>
      </li>
    ));
    elements.push(
      ordered ? (
        <ol
          key={`list-${elements.length}`}
          className="my-2 list-decimal space-y-1 pl-5"
        >
          {children}
        </ol>
      ) : (
        <ul key={`list-${elements.length}`} className="my-2 space-y-1 pl-1">
          {children}
        </ul>
      ),
    );
    listItems = [];
  }

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const trimmed = line.trim();
    const tableStart = isMarkdownTableStart(lines, i);
    const fenceMatch = trimmed.match(/^```(\w+)?\s*$/);
    const headingMatch = trimmed.match(/^(#{1,4})\s+(.+)$/);
    const listMatch = line.match(/^\s*((?:[-*•])|(?:\d+[.)]))\s+(.+)/);
    const quoteMatch = line.match(/^>\s?(.*)$/);

    if (fenceMatch) {
      flushList();
      const language = fenceMatch[1] || "text";
      const codeLines: string[] = [];
      while (i + 1 < lines.length) {
        i++;
        if (lines[i].trim().startsWith("```")) break;
        codeLines.push(lines[i]);
      }
      elements.push(
        <CodeBlock
          key={`code-${i}`}
          language={language}
          code={codeLines.join("\n")}
        />,
      );
    } else if (tableStart) {
      flushList();
      const { tableLines, endIndex } = collectMarkdownTableLines(lines, i);
      i = endIndex;
      elements.push(<MarkdownTable key={`table-${i}`} lines={tableLines} />);
    } else if (headingMatch) {
      flushList();
      const level = headingMatch[1].length;
      elements.push(
        <MarkdownHeading key={`h-${i}`} level={level} text={headingMatch[2]} />,
      );
    } else if (/^(-{3,}|_{3,}|\*{3,})$/.test(trimmed)) {
      flushList();
      elements.push(
        <hr
          key={`hr-${i}`}
          className="my-3 border-[var(--shell-input-border)]"
        />,
      );
    } else if (listMatch) {
      listItems.push({ text: listMatch[2], ordered: /^\d/.test(listMatch[1]) });
    } else if (quoteMatch) {
      flushList();
      const quoteLines: string[] = [quoteMatch[1]];
      while (i + 1 < lines.length) {
        const next = lines[i + 1].match(/^>\s?(.*)$/);
        if (!next) break;
        quoteLines.push(next[1]);
        i++;
      }
      elements.push(
        <blockquote
          key={`q-${i}`}
          className="my-2 border-l-2 border-[var(--brand)]/60 pl-3 text-[var(--shell-muted)]"
        >
          {quoteLines.map((q, qi) => (
            <p key={qi}>{q.trim() === "" ? "\u00A0" : renderInline(q)}</p>
          ))}
        </blockquote>,
      );
    } else {
      flushList();
      if (trimmed === "") {
        elements.push(<div key={`br-${i}`} className="h-2" />);
      } else {
        elements.push(
          <p key={`p-${i}`} className="my-1.5">
            {renderInline(line)}
          </p>,
        );
      }
    }
  }
  flushList();

  return <>{elements}</>;
}

function MarkdownHeading({ level, text }: { level: number; text: string }) {
  const className = cn(
    "mt-3 mb-1 font-bold tracking-tight text-[var(--shell-foreground)]",
    level === 1 && "text-[16px]",
    level === 2 && "text-[15px]",
    level === 3 && "text-[13px]",
    level >= 4 &&
      "text-[12px] uppercase tracking-[0.12em] text-[var(--shell-muted)]",
  );
  if (level === 1) return <h1 className={className}>{renderInline(text)}</h1>;
  if (level === 2) return <h2 className={className}>{renderInline(text)}</h2>;
  if (level === 3) return <h3 className={className}>{renderInline(text)}</h3>;
  return <h4 className={className}>{renderInline(text)}</h4>;
}

function CodeBlock({ language, code }: { language: string; code: string }) {
  return (
    <div className="my-2 overflow-hidden rounded-xl border border-[var(--shell-input-border)] bg-[var(--shell)] shadow-sm">
      <div className="flex items-center justify-between border-b border-white/10 px-3 py-1.5 text-[9px] font-semibold uppercase tracking-[0.14em] text-[var(--shell-muted)]">
        <span>{language || "text"}</span>
      </div>
      <pre className="overflow-x-auto p-3 text-[11px] leading-relaxed text-[var(--shell-foreground)]">
        <code className="font-mono">{code}</code>
      </pre>
    </div>
  );
}

function MarkdownTable({ lines }: { lines: string[] }) {
  const [modalOpen, setModalOpen] = useState(false);
  const header = parseMarkdownTableRow(lines[0] || "");
  const rows = lines
    .slice(2)
    .filter((line) => line.trim() && !isMarkdownTableSeparator(line))
    .map((line) => parseMarkdownTableRow(line, header.length, header));
  const summary = `${header.length} kolom • ${rows.length} baris`;

  return (
    <>
      <div className="my-2 max-w-full overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]/70">
        <div className="flex items-center justify-between gap-2 border-b border-[var(--border)] bg-[var(--muted)]/35 px-2 py-1.5">
          <div className="min-w-0">
            <p className="text-[10px] font-semibold uppercase tracking-[0.16em] text-[var(--muted-foreground)]">
              Tabel
            </p>
            <p className="truncate text-[10px] text-[var(--muted-foreground)]">
              {summary}
            </p>
          </div>
          <button
            type="button"
            onClick={() => setModalOpen(true)}
            className="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--card)] px-2 text-[10px] font-semibold text-[var(--foreground)] transition-colors hover:bg-[var(--accent)] focus:outline-none focus:ring-2 focus:ring-[var(--field-ring)]"
            aria-label="Lihat tabel penuh"
          >
            <Maximize2 className="h-3 w-3" />
            Lihat penuh
          </button>
        </div>
        <div className="max-w-full overflow-x-auto">
          <ChatTable header={header} rows={rows} compact />
        </div>
      </div>

      {modalOpen && (
        <ChatTableModal
          open={modalOpen}
          title="Tabel dari chat"
          summary={summary}
          header={header}
          rows={rows}
          onClose={() => setModalOpen(false)}
        />
      )}
    </>
  );
}

type ChatTableProps = {
  header: string[];
  rows: string[][];
  compact?: boolean;
};

function ChatTable({ header, rows, compact = false }: ChatTableProps) {
  const columnWidths = compact ? [] : getSmartTableColumnWidths(header, rows);

  return (
    <table
      className={cn(
        "w-full border-collapse text-left leading-snug",
        compact ? "min-w-max text-[11px]" : "table-auto text-[12px]",
      )}
    >
      {!compact && (
        <colgroup>
          {columnWidths.map((width, idx) => (
            <col key={idx} style={{ width }} />
          ))}
        </colgroup>
      )}
      <thead
        className={cn(
          "bg-[var(--card)] text-[var(--muted-foreground)]",
          !compact && "sticky top-0 z-10 shadow-[0_1px_0_var(--border)]",
        )}
      >
        <tr>
          {header.map((cell, idx) => (
            <th
              key={idx}
              className={cn(
                "border-b border-[var(--border)] bg-[var(--card)] font-semibold",
                compact
                  ? "whitespace-nowrap px-2 py-1.5"
                  : "min-w-0 whitespace-normal break-words px-3 py-2",
              )}
            >
              {renderInline(cell)}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, rowIdx) => (
          <tr key={rowIdx} className="border-t border-[var(--border)]/70">
            {header.map((_, cellIdx) => (
              <td
                key={cellIdx}
                className={cn(
                  "align-top text-[var(--foreground)]",
                  compact
                    ? "whitespace-nowrap px-2 py-1.5"
                    : "min-w-0 whitespace-normal break-words px-3 py-2 leading-relaxed",
                )}
              >
                {renderInline(row[cellIdx] || "")}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

type ChatTableModalProps = {
  open: boolean;
  title: string;
  summary: string;
  header: string[];
  rows: string[][];
  onClose: () => void;
};

function ChatTableModal({
  open,
  title,
  summary,
  header,
  rows,
  onClose,
}: ChatTableModalProps) {
  const [mounted, setMounted] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  useEffect(() => {
    if (!open) return;
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") onClose();
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open || !mounted) return null;

  return createPortal(
    <div
      className="fixed inset-0 z-[120] flex items-center justify-center bg-black/30 p-3 backdrop-blur-[1px]"
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <button
        type="button"
        className="absolute inset-0 cursor-default"
        aria-label="Tutup modal tabel"
        onClick={onClose}
      />
      <div className="relative flex max-h-[88vh] w-full max-w-[min(1100px,calc(100vw-1.5rem))] flex-col overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)] shadow-xl">
        <div className="flex shrink-0 items-start justify-between gap-3 border-b border-[var(--border)] px-4 py-3">
          <div className="min-w-0">
            <h3 className="text-[15px] font-bold text-[var(--foreground)]">
              {title}
            </h3>
            <p className="mt-0.5 text-[12px] text-[var(--muted-foreground)]">
              {summary}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--muted-foreground)] transition-colors hover:bg-[var(--accent)] hover:text-[var(--foreground)] focus:outline-none focus:ring-2 focus:ring-[var(--field-ring)]"
            aria-label="Tutup tabel penuh"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-auto bg-[var(--background)]/40 p-3">
          <div className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--card)]">
            <div className="max-h-[70vh] w-full overflow-auto">
              <ChatTable header={header} rows={rows} />
            </div>
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
}

function renderInline(text: string): React.ReactNode {
  // Handle LaTeX before markdown emphasis so math operators stay intact.
  const parts: React.ReactNode[] = [];
  const regex =
    /(\$\$([^$]+?)\$\$|(?<![\\$])\$([^\n$]+?)\$(?!\$)|\[([^\]]+)\]\(([^)]+)\)|\*\*(.+?)\*\*|\*(.+?)\*|`(.+?)`)/g;
  let lastIndex = 0;
  let match;

  while ((match = regex.exec(text)) !== null) {
    if (match.index > lastIndex) {
      parts.push(text.slice(lastIndex, match.index));
    }
    if (match[2] !== undefined || match[3] !== undefined) {
      const display = match[2] !== undefined;
      const latex = (match[2] ?? match[3]).trim();
      parts.push(
        <span
          key={match.index}
          className={display ? "my-2 block overflow-x-auto py-1 text-center" : "inline-block align-middle"}
          dangerouslySetInnerHTML={{
            __html: katex.renderToString(latex, {
              displayMode: display,
              throwOnError: false,
              output: "html",
            }),
          }}
        />,
      );
    } else if (match[4] !== undefined && match[5] !== undefined) {
      // Markdown link. Internal /app/... links navigate in-app (and carry the
      // AI session) via a delegated click handler on the messages container;
      // external http(s) links open in a new tab. Any other scheme
      // (javascript:, data:, vbscript:, ...) is model-controlled text and must
      // never become a live anchor — render it as plain text instead.
      const label = match[4];
      const url = match[5].trim();
      const isInternal = url.startsWith("/") && !url.startsWith("//");
      const isHttp = /^https?:\/\//i.test(url);
      if (isInternal || isHttp) {
        parts.push(
          <a
            key={match.index}
            href={url}
            {...(isInternal
              ? { "data-ai-nav": "1" }
              : { target: "_blank", rel: "noopener noreferrer" })}
            className="font-semibold text-[var(--brand)] underline decoration-[var(--brand)]/40 underline-offset-2 hover:decoration-[var(--brand)]"
          >
            {label}
          </a>,
        );
      } else {
        parts.push(match[0]);
      }
    } else if (match[6]) {
      parts.push(
        <strong key={match.index} className="font-semibold">
          {match[6]}
        </strong>,
      );
    } else if (match[7]) {
      parts.push(<em key={match.index}>{match[7]}</em>);
    } else if (match[8]) {
      parts.push(
        <code
          key={match.index}
          className="rounded bg-[var(--shell-input-border)] px-1 py-0.5 text-[10px] font-mono"
        >
          {match[8]}
        </code>,
      );
    }
    lastIndex = match.index + match[0].length;
  }
  if (lastIndex < text.length) {
    parts.push(text.slice(lastIndex));
  }

  return parts.length > 0 ? <>{parts}</> : text;
}

type BlueprintSlotBlock = {
  number: string;
  element: string;
  level: string;
  questionType: string;
  materi?: string;
  tp?: string;
  indikator?: string;
  misc: string[];
};

function cleanSlotMarkdown(line: string) {
  return line
    .trim()
    .replace(/\*\*/g, "")
    .replace(/__/g, "")
    .replace(/\s+$/g, "");
}

function isBlueprintSlotHeader(line: string) {
  const cleaned = cleanSlotMarkdown(line);
  const match = cleaned.match(
    /^(?:slot\s*)?(\d+)(?:\s*[·\-–—:.]|\s+)\s*(.+)$/i,
  );
  if (!match) return null;

  // Avoid rendering every ordinary numbered answer as a "Slot Kisi-kisi" card.
  // Slot cards are only for actual blueprint/kisi-kisi output, not generic lists
  // like "1. Guru mengelola...".
  if (/^slot\s*\d+/i.test(cleaned)) return match;
  const title = match[2] || "";
  const hasBlueprintShape = /·/.test(title) && /\bC[1-6]\b/i.test(title);
  return hasBlueprintShape ? match : null;
}

function splitBlueprintSlotBlocks(text: string) {
  const lines = text.split("\n");
  const header: string[] = [];
  const blocks: string[] = [];
  const footer: string[] = [];
  let current: string[] | null = null;
  let seenBlock = false;

  for (const raw of lines) {
    if (isBlueprintSlotHeader(raw)) {
      if (current) blocks.push(current.join("\n"));
      current = [raw];
      seenBlock = true;
      continue;
    }
    if (current) {
      current.push(raw);
    } else if (!seenBlock) {
      header.push(raw);
    } else {
      footer.push(raw);
    }
  }
  if (current) blocks.push(current.join("\n"));
  return {
    header: header.join("\n").trim(),
    blocks,
    footer: footer.join("\n").trim(),
  };
}

function parseBlueprintSlotBlock(block: string): BlueprintSlotBlock {
  const lines = block.split("\n");
  const header = isBlueprintSlotHeader(lines[0] || "");
  const parts = (header?.[2] || "")
    .split("·")
    .map((p) => p.trim())
    .filter(Boolean);
  const out: BlueprintSlotBlock = {
    number: header?.[1] || "",
    element: parts[0] || "Elemen",
    level: parts.find((p) => /^C[1-6]$/i.test(p)) || "",
    questionType:
      parts.find((p) => !/^C[1-6]$/i.test(p) && p !== parts[0]) || "",
    misc: [],
  };

  for (const raw of lines.slice(1)) {
    const line = cleanSlotMarkdown(raw);
    if (!line || /^-{3,}$/.test(line)) continue;
    const match = line.match(/^(Materi|TP|Indikator)\s*:\s*(.*)$/i);
    if (match) {
      const key = match[1].toLowerCase();
      const value = match[2].trim();
      if (key === "materi") out.materi = value;
      else if (key === "tp") out.tp = value;
      else if (key === "indikator") out.indikator = value;
      continue;
    }
    if (
      !/^(ABCD|A\s*:|B\s*:|C\s*:|D\s*:|Penjelasan ABCD|Catatan)/i.test(line)
    ) {
      out.misc.push(line);
    }
  }
  return out;
}

function BlueprintSlotCards({
  header,
  blocks,
  footer,
}: {
  header?: string;
  blocks: string[];
  footer?: string;
}) {
  return (
    <div className="space-y-2">
      {header && (
        <div className="text-[11px] leading-relaxed text-[var(--shell-muted)]">
          {renderMessageContent(header)}
        </div>
      )}
      <div className="space-y-2">
        {blocks.map((block, index) => {
          const slot = parseBlueprintSlotBlock(block);
          return (
            <BlueprintSlotCard key={`${slot.number}-${index}`} slot={slot} />
          );
        })}
      </div>
      {footer && (
        <div className="text-[11px] leading-relaxed text-[var(--shell-muted)]">
          {renderMessageContent(footer)}
        </div>
      )}
    </div>
  );
}

function BlueprintSlotCard({ slot }: { slot: BlueprintSlotBlock }) {
  const rows = [
    ["Elemen", slot.element],
    ["Level", slot.level],
    ["Bentuk", slot.questionType],
    ["Materi", slot.materi],
    ["TP", slot.tp],
    ["Indikator", slot.indikator],
    ...(slot.misc.length > 0 ? [["Catatan", slot.misc.join(" ")]] : []),
  ].filter(([, value]) => Boolean(value));

  return (
    <div className="overflow-hidden rounded-2xl border border-[var(--shell-input-border)] bg-[var(--shell-elevated,var(--card))]/75 shadow-sm">
      <div className="flex items-center gap-2 border-b border-[var(--shell-input-border)] bg-[var(--shell-input-bg)]/65 px-3 py-2">
        <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[var(--brand)] text-[10px] font-bold text-white">
          {slot.number || "•"}
        </span>
        <div className="text-[11px] font-bold uppercase tracking-[0.14em] text-[var(--shell-foreground)]">
          Slot Kisi-kisi
        </div>
      </div>
      <div className="divide-y divide-[var(--shell-input-border)]/80">
        {rows.map(([label, value]) => (
          <div
            key={label}
            className="grid grid-cols-[74px_minmax(0,1fr)] gap-2 px-3 py-2"
          >
            <div className="text-[9px] font-bold uppercase tracking-[0.14em] text-[var(--shell-muted)]">
              {label}
            </div>
            <div className="text-[11px] leading-relaxed text-[var(--shell-foreground)]">
              {renderInline(value || "-")}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

function parseQuestionProposalBlock(block: string) {
  const lines = block.split("\n");
  const first = lines[0] ?? "";
  const title = first.match(
    /^\s*(\d+)\. \*\*\[([^,\]]+)(?:,\s*([^\]]+))?\]\*\*\s*(.*)$/,
  );
  const options: Array<{ label: string; text: string; correct: boolean }> = [];
  const warnings: string[] = [];
  const misc: string[] = [];
  let inWarnings = false;

  for (const raw of lines.slice(1)) {
    const line = raw.trim();
    if (!line) continue;
    if (line.includes("Catatan kualitas")) {
      inWarnings = true;
      continue;
    }
    const opt = line.match(/^([A-Z])\.\s*(.*?)(\s*✅)?$/);
    if (opt) {
      options.push({
        label: opt[1],
        text: opt[2].replace(/✅/g, "").trim(),
        correct: Boolean(opt[3]) || line.includes("✅"),
      });
      continue;
    }
    if (inWarnings || line.startsWith("- "))
      warnings.push(line.replace(/^-\s*/, ""));
    else misc.push(line);
  }

  return {
    index: title?.[1] ?? "",
    type: title?.[2] ?? "Aksi",
    points: title?.[3] ?? "",
    stem: (title?.[4] ?? first).trim(),
    options,
    warnings,
    misc,
  };
}

function QuestionProposalCard({
  block,
  open,
  onToggle,
}: {
  block: string;
  open: boolean;
  onToggle: () => void;
}) {
  const q = React.useMemo(() => parseQuestionProposalBlock(block), [block]);
  const previewStem = (q.stem || "Detail soal").replace(/\\n/g, "\n");

  return (
    <div className="overflow-hidden rounded-2xl border border-[var(--shell-input-border)] bg-[var(--shell-elevated,var(--card))]/70 shadow-sm">
      <button
        type="button"
        onClick={onToggle}
        className="flex w-full items-start gap-2.5 px-3 py-2.5 text-left hover:bg-[var(--shell-hover)]/45 transition-colors"
      >
        <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--brand)]/12 text-[10px] font-bold text-[var(--brand)]">
          {q.index || "•"}
        </span>
        <span className="min-w-0 flex-1 space-y-1">
          <span className="flex flex-wrap items-center gap-1.5">
            <span className="rounded-full border border-[var(--shell-input-border)] bg-[var(--shell-input-bg)] px-1.5 py-0.5 text-[9px] font-semibold uppercase tracking-wide text-[var(--shell-muted)]">
              {q.type.replaceAll("_", " ")}
            </span>
            {q.points && (
              <span className="rounded-full bg-[var(--brand)]/10 px-1.5 py-0.5 text-[9px] font-semibold text-[var(--brand)]">
                {q.points}
              </span>
            )}
            {q.warnings.length > 0 && (
              <span className="rounded-full bg-[var(--warning)]/10 px-1.5 py-0.5 text-[9px] font-semibold text-[var(--warning)]">
                {q.warnings.length} warning
              </span>
            )}
          </span>
          <span className="block max-h-20 overflow-hidden whitespace-pre-line break-words text-[11px] font-medium leading-relaxed text-[var(--shell-foreground)]">
            {previewStem}
          </span>
        </span>
        <ChevronDown
          className={cn(
            "mt-1 h-3.5 w-3.5 shrink-0 text-[var(--shell-muted)] transition-transform",
            open && "rotate-180",
          )}
        />
      </button>

      {open && (
        <div className="space-y-2 border-t border-[var(--shell-input-border)] px-3 py-2.5">
          <div className="max-h-72 overflow-y-auto whitespace-pre-line break-words rounded-xl bg-[var(--shell-input-bg)]/70 p-3 text-[11px] leading-relaxed text-[var(--shell-foreground)]">
            {previewStem}
          </div>
          {q.options.length > 0 && (
            <div className="space-y-1.5">
              {q.options.map((opt) => (
                <div
                  key={opt.label}
                  className={cn(
                    "flex gap-2 rounded-xl border px-2.5 py-2 text-[11px] leading-relaxed break-words",
                    opt.correct
                      ? "border-[var(--success)]/40 bg-[var(--success)]/10 text-[var(--shell-foreground)]"
                      : "border-[var(--shell-input-border)] bg-[var(--shell-input-bg)]/45 text-[var(--shell-muted)]",
                  )}
                >
                  <span
                    className={cn(
                      "flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[10px] font-bold",
                      opt.correct
                        ? "bg-[var(--success)] text-white"
                        : "bg-[var(--shell-active)] text-[var(--shell-foreground)]",
                    )}
                  >
                    {opt.label}
                  </span>
                  <span className="min-w-0 flex-1 whitespace-pre-line">
                    {opt.text.replace(/\\n/g, "\n") || (
                      <span className="text-[var(--warning)]">Opsi kosong</span>
                    )}
                  </span>
                  {opt.correct && (
                    <span className="shrink-0 text-[var(--success)]">✓</span>
                  )}
                </div>
              ))}
            </div>
          )}
          {q.warnings.length > 0 && (
            <div className="rounded-xl border border-[var(--warning)]/30 bg-[var(--warning)]/10 p-2 text-[10px] leading-relaxed text-[var(--warning)]">
              <div className="mb-1 font-semibold">Catatan kualitas</div>
              <ul className="space-y-0.5">
                {q.warnings.map((w, i) => (
                  <li key={i}>• {w}</li>
                ))}
              </ul>
            </div>
          )}
          {q.misc.length > 0 && (
            <div className="text-[10px] text-[var(--shell-muted)]">
              {q.misc.join(" ")}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function extractSuggestedChatCommands(content: string): string[] {
  const commands: string[] = [];
  const seen = new Set<string>();
  const add = (value: string) => {
    const command = value.trim();
    if (command.length < 3 || seen.has(command.toLowerCase())) return;
    seen.add(command.toLowerCase());
    commands.push(command);
  };
  // Only explicit invitations ('ketik "simpan"', 'balas: "lanjut"') become
  // quick-send buttons. A bare quoted-string fallback used to turn ANY quoted
  // phrase in the answer (titles, question types, CP names) into an unrelated
  // button — worse than no button.
  const explicitRe =
    /(?:ketik|balas|klik|ketuk|tekan|pilih)(?:\s+atau)?\s*:?\s*["“`]([^"”`]{3,60})["”`]/gi;
  for (const match of content.matchAll(explicitRe)) add(match[1]);
  return commands.slice(0, 1);
}

const SCOPE_LABELS: Record<string, string> = {
  exam: "Exam",
  course: "Course",
  program: "Program",
  blueprint: "Kisi-kisi",
};

/**
 * Names what the agent currently has in view. The type comes from the URL;
 * the title comes from the page's own PageShell (see useActivePageTitle), so
 * the badge reads "Ujian · Ulangan SPLTV" rather than a bare "Exam" that
 * doesn't say *which* one.
 *
 * The backend independently resolves the same entity and its title, so the
 * badge reflects what the agent actually knows — it isn't decoration.
 */
function ScopeBadge({ scopeKey, title }: { scopeKey: string; title: string }) {
  if (scopeKey === "global") return null;
  const kind = scopeKey.split(":")[0] || "";
  const label = SCOPE_LABELS[kind] ?? "Konteks";
  return (
    <span
      title={title ? `${label}: ${title}` : label}
      className="inline-flex min-w-0 max-w-[200px] items-center gap-1 rounded-md border border-[var(--shell-input-border)] px-2 py-0.5 text-[9px] text-[var(--shell-muted)] mb-0.5"
    >
      <span className="shrink-0 font-semibold uppercase tracking-[0.12em]">
        {label}
      </span>
      {title && (
        <>
          <span aria-hidden="true" className="shrink-0 opacity-50">
            ·
          </span>
          <span className="truncate font-medium normal-case tracking-normal text-[var(--shell-foreground)]">
            {title}
          </span>
        </>
      )}
    </span>
  );
}

function MessageContent({ content }: { content: string }) {
  const rendered = React.useMemo(
    () => renderMessageContent(content),
    [content],
  );
  return (
    <div className="markdown-viewer [&_strong]:font-semibold [&_em]:italic">
      {rendered}
    </div>
  );
}

const MessageBubble = memo(function MessageBubble({
  msg,
  index,
  isLastMessage,
  onQuickSend,
}: {
  msg: ChatMessage;
  index: number;
  isLastMessage: boolean;
  onQuickSend: (content: string) => void;
}) {
  const suggestedCommands =
    isLastMessage && msg.role === "assistant"
      ? (msg.suggestedActions?.map((action) => action.message) ??
        extractSuggestedChatCommands(msg.content))
      : [];
  const thoughtSeconds = Math.max(
    1,
    Math.ceil((msg.reasoningDurationMs ?? 0) / 1000),
  );

  if (msg.role === "assistant") {
    return (
      <div className="w-full space-y-2.5 text-[12px] leading-relaxed text-[var(--shell-foreground)]">
        {msg.reasoningContent && (
          <details
            className="group"
            open={msg.reasoningOpen ? true : undefined}
          >
            <summary className="flex cursor-pointer select-none list-none items-center justify-between gap-3 text-[10px] font-semibold text-[var(--shell-muted)] [&::-webkit-details-marker]:hidden">
              <span className="inline-flex items-center gap-1.5">
                <Sparkles className="h-3 w-3 text-[var(--brand)]" />
                Thought for {thoughtSeconds}s
              </span>
              <ChevronDown className="h-3.5 w-3.5 transition-transform group-open:rotate-180" />
            </summary>
            <div className="mt-2 whitespace-pre-wrap border-l pl-2 border-[var(--shell-input-border)] pt-2 text-[11px] leading-relaxed text-[var(--shell-muted)]">
              {msg.reasoningContent}
            </div>
          </details>
        )}
        {msg.content.trim() && (
          <div className="min-w-0 whitespace-normal text-[13px] leading-relaxed text-[var(--shell-foreground)]">
            <MessageContent content={msg.content} />
          </div>
        )}
        {suggestedCommands.length > 0 && (
          <div className="mt-2.5 space-y-1.5 border-t border-[var(--shell-input-border)] pt-2.5">
            {suggestedCommands.map((command) => (
              <button
                key={command}
                type="button"
                onClick={() => onQuickSend(command)}
                className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--brand)] px-3 py-2 text-[11px] font-semibold text-white shadow-sm transition-all hover:opacity-90 active:scale-[0.98]"
              >
                <Sparkles className="h-3.5 w-3.5" />
                {command}
              </button>
            ))}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="flex justify-end">
      <div className="max-w-[88%] rounded-2xl rounded-tr-md bg-[var(--brand)] px-3.5 py-2.5 text-[12px] leading-relaxed text-white">
        <MessageContent content={msg.content} />
      </div>
    </div>
  );
});

const MAX_CONTEXT_MESSAGES = 8;
const MAX_CONTEXT_CHARS = 6_000;

function compactMessages(messages: ChatMessage[]) {
  const compacted: ChatMessage[] = [];
  let usedChars = 0;
  for (const msg of [...messages].reverse()) {
    if (
      compacted.length >= MAX_CONTEXT_MESSAGES ||
      usedChars >= MAX_CONTEXT_CHARS
    )
      break;
    const content = msg.content.trim();
    if (!content) continue;
    const remaining = MAX_CONTEXT_CHARS - usedChars;
    compacted.unshift({ ...msg, content: content.slice(0, remaining) });
    usedChars += Math.min(content.length, remaining);
  }
  return compacted;
}

const suggestions = [
  { title: "Cek jadwal ujian", prompt: "Tampilkan jadwal ujian terbaru." },
  { title: "Tambah kelas baru", prompt: "Bantu aku tambah kelas baru." },
  { title: "Buat exam", prompt: "Bantu aku buat exam baru." },
  { title: "Tambah soal", prompt: "Bantu aku tambah soal ke exam." },
];

const initialMessages: ChatMessage[] = [
  {
    role: "assistant",
    content:
      "Halo, saya MORFOSCHOOLS AI Agent. Saya siap membantu operasional sekolah: analisis kelas, persiapan exam, grading, dan drafting komunikasi.",
  },
];

// One thread for the whole app. Previously the session id was keyed per
// resource (`...-exam:<id>`), which made ordinary navigation look like the
// chat had been cleared.
const SESSION_STORAGE_KEY = "morfoschools-ai-session";
// The old per-scope key for the unscoped conversation, read once so an
// in-progress chat survives the switch to a single thread.
const LEGACY_GLOBAL_SESSION_KEY = "morfoschools-ai-session-global";

interface AiChatPanelProps {
  open: boolean;
  onClose: () => void;
}

export function AiChatPanel({ open, onClose }: AiChatPanelProps) {
  const pathname = usePathname();
  const router = useRouter();

  // Scope key describes the page the user is currently on. It is sent with
  // every turn (see `activeEntities` below) so the agent knows what is in
  // view, and drives the badge in the header — but it no longer selects the
  // session.
  //
  // The conversation is deliberately ONE continuous thread across navigation.
  // Keying the session per resource meant walking from an exam to its
  // questions page silently swapped conversations and looked like the chat
  // had been wiped. Growth is handled by the backend's context compression
  // (older turns collapse into a running summary, recent turns stay raw),
  // which keeps a long thread affordable instead of discarding it.
  const activeEntities = parseActiveEntities(pathname);
  const scopeKey = deriveScopeKey(activeEntities);
  const activePageTitle = useActivePageTitle(pathname);
  const sessionStorageKey = SESSION_STORAGE_KEY;

  const [messages, setMessages] = useState<ChatMessage[]>(initialMessages);
  const [sessionId, setSessionId] = useState<string | null>(() => {
    if (typeof window === "undefined") return null;
    return (
      localStorage.getItem(sessionStorageKey) ??
      // Adopt the pre-merge global conversation so switching to a single
      // thread doesn't strand whatever the user was in the middle of.
      localStorage.getItem(LEGACY_GLOBAL_SESSION_KEY)
    );
  });
  const [input, setInput] = useState("");
  const [isSending, setIsSending] = useState(false);
  const [contextMaintenanceStatus, setContextMaintenanceStatus] = useState<
    string | null
  >(null);
  const [error, setError] = useState<string | null>(null);
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const abortControllerRef = useRef<AbortController | null>(null);

  // Navigation deliberately does NOT reset the panel — the thread continues
  // across pages. Each turn still carries the current route/entities, so the
  // agent tracks what the user is looking at without the history being cut.

  // Restore messages from session whenever sessionId changes (mount
  // OR scope swap above). Refetches even if same id was set, so a
  // scope change with previous history shows that history.
  useEffect(() => {
    if (!sessionId) return;
    let cancelled = false;
    async function restore() {
      try {
        const res = await fetch(
          `${getAPIBaseURL()}/api/v1/ai/sessions/${sessionId}/messages`,
          { credentials: "include" },
        );
        if (!res.ok) {
          if (!cancelled) {
            setSessionId(null);
            localStorage.removeItem(sessionStorageKey);
          }
          return;
        }
        const data = await res.json();
        if (cancelled) return;
        if (data?.data?.length > 0) {
          setMessages(
            data.data.map((m: any) => {
              let content = m.content;
              if (content.startsWith("{")) {
                try {
                  const parsed = JSON.parse(content);
                  if (parsed.success && parsed.message) {
                    content = `✅ ${parsed.message}`;
                  } else if (parsed.error) {
                    content = `❌ ${parsed.error}`;
                  }
                } catch {
                  /* keep original */
                }
              }
              return { role: m.role, content };
            }),
          );
        } else {
          setMessages(initialMessages);
        }
      } catch {
        /* ignore */
      }
    }
    restore();
    return () => {
      cancelled = true;
    };
  }, [sessionId, sessionStorageKey]);

  // Session carry-over: when the agent links the user to another page (e.g.
  // "Lihat kisi-kisi →") we append ?aiSession=<id>. On arrival, adopt that
  // session for the current scope so the same conversation continues, then
  // strip the param from the URL. Runs after the scope-change reset above, so
  // it wins.
  useEffect(() => {
    if (typeof window === "undefined") return;
    const params = new URLSearchParams(window.location.search);
    const carried = params.get("aiSession");
    if (!carried) return;
    setSessionId(carried);
    localStorage.setItem(sessionStorageKey, carried);
    params.delete("aiSession");
    const query = params.toString();
    window.history.replaceState(
      null,
      "",
      window.location.pathname + (query ? `?${query}` : ""),
    );
  }, [pathname, sessionStorageKey]);

  // Intercept clicks on agent-emitted internal links (data-ai-nav) so they
  // navigate in-app and carry the current AI session to the destination page.
  const handleMessagesClick = useCallback(
    (e: React.MouseEvent<HTMLElement>) => {
      const anchor = (e.target as HTMLElement).closest?.(
        "a[data-ai-nav]",
      ) as HTMLAnchorElement | null;
      if (!anchor) return;
      const href = anchor.getAttribute("href") || "";
      if (!href.startsWith("/")) return;
      e.preventDefault();
      const sep = href.includes("?") ? "&" : "?";
      const dest = sessionId
        ? `${href}${sep}aiSession=${encodeURIComponent(sessionId)}`
        : href;
      router.push(dest);
    },
    [router, sessionId],
  );

  // Inline-magic actions dispatch 'morfoschools:ai-turn-completed' with
  // the new sessionId + first assistant message. The panel auto-opens via
  // the AppShell listener; here we adopt the new session id when needed.
  useEffect(() => {
    function onStart(e: Event) {
      const detail = (e as CustomEvent).detail as
        | { displayMessage?: string }
        | undefined;
      // Optimistically show the user bubble + start the spinner so the
      // panel doesn't look frozen for 30s while the LLM round-trips.
      if (detail?.displayMessage) {
        setMessages((curr) => [
          ...curr,
          { role: "user" as const, content: detail.displayMessage as string },
        ]);
      }
      setIsSending(true);
      setError(null);
    }
    function onTurn(e: Event) {
      const detail = (e as CustomEvent).detail as
        | { sessionId?: string }
        | undefined;
      // Always stop the spinner once a turn lands.
      setIsSending(false);
      if (!detail?.sessionId) return;
      if (detail.sessionId !== sessionId) {
        setSessionId(detail.sessionId);
        if (typeof window !== "undefined") {
          localStorage.setItem(sessionStorageKey, detail.sessionId);
        }
      } else {
        // Same session, force refetch by toggling sessionId effect.
        // Cheapest: re-run restore via a state nudge.
        setSessionId((curr) => curr); // no-op state set still triggers fetch in dev; fall back to direct refetch
        void (async () => {
          try {
            const res = await fetch(
              `${getAPIBaseURL()}/api/v1/ai/sessions/${detail.sessionId}/messages`,
              { credentials: "include" },
            );
            if (!res.ok) return;
            const data = await res.json();
            if (data?.data?.length > 0) {
              setMessages(
                data.data.map((m: { role: string; content: string }) => ({
                  role: m.role,
                  content: m.content,
                })),
              );
            }
          } catch {
            /* ignore */
          }
        })();
      }
    }
    function onError(e: Event) {
      const detail = (e as CustomEvent).detail as
        | { message?: string }
        | undefined;
      setIsSending(false);
      if (detail?.message) setError(detail.message);
    }
    window.addEventListener("morfoschools:ai-turn-started", onStart);
    window.addEventListener("morfoschools:ai-turn-completed", onTurn);
    window.addEventListener("morfoschools:ai-turn-error", onError);
    return () => {
      window.removeEventListener("morfoschools:ai-turn-started", onStart);
      window.removeEventListener("morfoschools:ai-turn-completed", onTurn);
      window.removeEventListener("morfoschools:ai-turn-error", onError);
    };
  }, [sessionId, sessionStorageKey]);

  useEffect(() => {
    scrollRef.current?.scrollTo({
      top: scrollRef.current.scrollHeight,
      behavior: "smooth",
    });
  }, [messages, isSending, open]);

  // Auto-resize textarea
  useEffect(() => {
    const ta = textareaRef.current;
    if (ta) {
      ta.style.height = "auto";
      ta.style.height = `${Math.min(ta.scrollHeight, 120)}px`;
    }
  }, [input]);

  const sendMessage = useCallback(
    async (content: string) => {
      const trimmed = content.trim();
      if (!trimmed || isSending) return;

      setMessages((curr) => [...curr, { role: "user", content: trimmed }]);
      setInput("");
      setError(null);
      setContextMaintenanceStatus("Menyusun jawaban dan konteks...");
      setIsSending(true);

      try {
        const csrfToken = getCsrfToken() || "";

        const controller = new AbortController();
        abortControllerRef.current = controller;
        const timeoutId = window.setTimeout(() => controller.abort(), 600_000);
        const payload = JSON.stringify({
          sessionId: sessionId || undefined,
          message: trimmed,
          model: localStorage.getItem('morfoschools-ai-model') || undefined,
          shadow: {
            route: pathname,
            activeEntities: parseActiveEntities(pathname),
          },
        });
        const response = await fetch(
          `${getAPIBaseURL()}/api/v1/ai/chat/stream`,
          {
            method: "POST",
            headers: {
              "Content-Type": "application/json",
              "X-CSRF-Token": csrfToken,
            },
            credentials: "include",
            signal: controller.signal,
            body: payload,
          },
        ).catch((err) => {
          const msg =
            err instanceof DOMException && err.name === "AbortError"
              ? "AI agent masih menyusun jawaban terlalu lama atau koneksi request dibatalkan. Coba lagi, atau pecah permintaan sangat besar menjadi beberapa bagian."
              : `Request AI gagal terkirim ke ${getAPIBaseURL()}. Cek koneksi/browser console; backend belum tentu mati.`;
          throw new Error(msg);
        });

        if (!response.ok || !response.body) {
          const data = await response.json().catch(() => null);
          const errorCode = data?.error?.code;
          if (
            response.status === 401 ||
            errorCode === "unauthenticated" ||
            errorCode === "session_expired"
          ) {
            throw new Error(
              "Sesi login tidak aktif atau sudah kedaluwarsa. Silakan login ulang, lalu coba lagi.",
            );
          }
          const serverMessage =
            data?.error?.message ||
            data?.error ||
            "AI agent belum bisa merespons.";
          throw new Error(`AI backend merespons error: ${serverMessage}`);
        }

        let content = "";
        let reasoningContent = "";
        let reasoningStartedAt: number | null = null;
        let reasoningDurationMs = 0;
        let reasoningOpen = false;
        let currentEvent = "message";
        let assistantStarted = false;
        const decoder = new TextDecoder();
        const reader = response.body.getReader();
        let buffer = "";
        const updateAssistantMessage = () => {
          setMessages((curr) => {
            const next = [...curr];
            const last = next[next.length - 1];
            const message = {
              role: "assistant" as const,
              content,
              reasoningContent,
              reasoningDurationMs,
              reasoningOpen,
            };
            if (last?.role === "assistant") {
              next[next.length - 1] = { ...last, ...message };
            } else {
              next.push(message);
            }
            return next;
          });
        };
        const appendDelta = (delta: string) => {
          if (!delta) return;
          content += delta;
          if (reasoningStartedAt && !reasoningDurationMs) {
            reasoningDurationMs = Date.now() - reasoningStartedAt;
          }
          reasoningOpen = false;
          assistantStarted = true;
          updateAssistantMessage();
        };
        const appendReasoningDelta = (delta: string) => {
          if (!delta) return;
          if (!reasoningStartedAt) reasoningStartedAt = Date.now();
          reasoningContent += delta;
          reasoningDurationMs = Date.now() - reasoningStartedAt;
          reasoningOpen = true;
          assistantStarted = true;
          updateAssistantMessage();
        };
        const handleSSEBlock = (block: string) => {
          const lines = block.split("\n");
          let eventName = currentEvent;
          const dataLines: string[] = [];
          for (const rawLine of lines) {
            const line = rawLine.trimEnd();
            if (line.startsWith("event:")) eventName = line.slice(6).trim();
            if (line.startsWith("data:"))
              dataLines.push(line.slice(5).trimStart());
          }
          if (dataLines.length === 0) return;
          const data = JSON.parse(dataLines.join("\n"));
          currentEvent = "message";
          if (eventName === "ready" && data.sessionId) {
            setSessionId(data.sessionId);
            localStorage.setItem(sessionStorageKey, data.sessionId);
            setContextMaintenanceStatus("AI mulai menjawab...");
          } else if (eventName === "status") {
            if (!assistantStarted && data.message) {
              setContextMaintenanceStatus(String(data.message));
            }
          } else if (eventName === "reasoning_delta") {
            setContextMaintenanceStatus("AI sedang berpikir...");
            appendReasoningDelta(String(data.content || ""));
          } else if (eventName === "delta") {
            setContextMaintenanceStatus(null);
            appendDelta(String(data.content || ""));
          } else if (eventName === "done") {
            if (reasoningStartedAt && !reasoningDurationMs) {
              reasoningDurationMs = Date.now() - reasoningStartedAt;
            }
            reasoningOpen = false;
            // The server rewrites the answer when it referenced a link no tool
            // actually produced (a save the AI only claimed to make). The bad
            // text already streamed in, so replace what was rendered.
            if (typeof data.correctedContent === "string") {
              content = data.correctedContent;
            }
            if (reasoningContent || typeof data.correctedContent === "string") {
              updateAssistantMessage();
            }
            if (data.sessionId) {
              setSessionId(data.sessionId);
              localStorage.setItem(sessionStorageKey, data.sessionId);
            }
            // The turn may have run mutation tools (save kisi-kisi, write
            // questions, grouping). Nudge every open view to refetch so the
            // teacher never has to hand-refresh after an AI save.
            window.dispatchEvent(new Event("morfoschools:data-changed"));
            const maintenance = data.contextMaintenance;
            if (
              maintenance?.compressionAttempted &&
              maintenance.compressionStatus === "success"
            ) {
              setContextMaintenanceStatus(
                "Konteks percakapan sudah dirapikan.",
              );
              window.setTimeout(() => setContextMaintenanceStatus(null), 2200);
            } else {
              setContextMaintenanceStatus(null);
            }
          } else if (eventName === "error") {
            throw new Error(data.message || "AI service unavailable");
          }
        };

        try {
          while (true) {
            const { value, done } = await reader.read();
            if (done) break;
            buffer += decoder.decode(value, { stream: true });
            let boundary = buffer.indexOf("\n\n");
            while (boundary >= 0) {
              const block = buffer.slice(0, boundary);
              buffer = buffer.slice(boundary + 2);
              if (block.trim()) handleSSEBlock(block);
              boundary = buffer.indexOf("\n\n");
            }
          }
          buffer += decoder.decode();
          if (buffer.trim()) handleSSEBlock(buffer);
        } finally {
          window.clearTimeout(timeoutId);
        }
        if (!content.trim())
          throw new Error("AI agent belum mengirim jawaban.");
      } catch (err) {
        setContextMaintenanceStatus(null);
        // Don't show error or rollback if user manually stopped
        if (err instanceof DOMException && err.name === "AbortError") {
          // User stopped streaming - keep what we have
          return;
        }
        setError(err instanceof Error ? err.message : "Gagal menghubungi AI.");
        setMessages((curr) => curr.slice(0, -1));
        setInput(trimmed);
      } finally {
        setIsSending(false);
        abortControllerRef.current = null;
      }
    },
    [isSending, pathname, sessionId, sessionStorageKey],
  );

  const stopStreaming = useCallback(() => {
    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
    }
  }, []);

  const [confirmClear, setConfirmClear] = useState(false);
  const [clearingHistory, setClearingHistory] = useState(false);

  // Clear chat history. Hard-deletes the current session so the next
  // message starts fresh — no prior context bleeding into the model
  // prompt. Backend cascades to ai_messages, ai_pending_actions,
  // ai_task_states. Local state and per-scope localStorage entry are
  // wiped here. The user gets back the suggestion welcome state.
  const handleClearHistory = useCallback(async () => {
    if (!sessionId) {
      setMessages(initialMessages);
      setError(null);
      setConfirmClear(false);
      return;
    }
    setClearingHistory(true);
    try {
      const csrfToken = getCsrfToken() || "";
      const res = await fetch(
        `${getAPIBaseURL()}/api/v1/ai/sessions/${sessionId}`,
        {
          method: "DELETE",
          headers: { "X-CSRF-Token": csrfToken },
          credentials: "include",
        },
      );
      if (!res.ok) throw new Error("delete failed");
      if (typeof window !== "undefined") {
        localStorage.removeItem(sessionStorageKey);
      }
      setSessionId(null);
      setMessages(initialMessages);
      setError(null);
      setConfirmClear(false);
    } catch {
      setError("Gagal menghapus riwayat chat.");
    } finally {
      setClearingHistory(false);
    }
  }, [sessionId, sessionStorageKey]);

  function handleSubmit(e: React.SubmitEvent) {
    e.preventDefault();
    void sendMessage(input);
  }

  if (!open) return null;

  return (
    // Width comes from --ai-chat-width (set by AppShell, adjustable via the
    // drag handle) so the panel and the main area's padding never disagree.
    <aside className="fixed inset-0 z-50 flex flex-col bg-[var(--shell)] text-[var(--shell-foreground)] md:inset-y-0 md:left-auto md:right-0 md:w-[var(--ai-chat-width,360px)] md:bg-transparent">
      {/* Header */}
      <div className="shrink-0 px-4 py-3">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-[var(--shell-active)]">
              <Bot className="h-4 w-4 text-[var(--shell-foreground)]" />
            </div>
            <div>
              <div className="flex items-center gap-1.5">
                <p className="text-[12px] font-bold text-[var(--shell-foreground)]">
                  MORFOSCHOOLS AI
                </p>
                <span className="inline-flex items-center gap-0.5 rounded-full bg-[var(--success)]/10 px-1.5 py-0.5 text-[8px] font-bold uppercase tracking-wider text-[var(--success)]">
                  <Sparkles className="h-2 w-2" /> Live
                </span>
              </div>
              <p className="text-[10px] text-[var(--shell-muted)]">
                School operations assistant
              </p>
            </div>
          </div>
          <div className="flex items-center gap-1">
            {messages.length > 1 && (
              <button
                onClick={() => setConfirmClear(true)}
                title="Hapus riwayat chat"
                aria-label="Hapus riwayat chat"
                className="flex h-7 w-7 items-center justify-center rounded-lg text-[var(--shell-muted)] hover:text-[var(--destructive)] hover:bg-[var(--shell-hover)] transition-colors"
              >
                <Trash2 size={13} />
              </button>
            )}
            <button
              onClick={onClose}
              className="flex h-7 w-7 items-center justify-center rounded-lg text-[var(--shell-muted)] hover:text-[var(--shell-foreground)] hover:bg-[var(--shell-hover)] transition-colors"
            >
              <X size={14} />
            </button>
          </div>
        </div>
      </div>

      {/* Messages */}
      <div
        ref={scrollRef}
        onClick={handleMessagesClick}
        className="min-h-0 flex-1 overflow-y-auto px-4 py-3 space-y-3"
      >
        {/* Suggestions */}
        {messages.length <= 1 && (
          <div className="rounded-xl bg-[var(--shell-input-bg)] border border-[var(--shell-input-border)] p-3 space-y-1.5">
            <p className="text-[9px] font-bold uppercase tracking-wider text-[var(--shell-muted)] mb-2">
              <GraduationCap className="inline h-3 w-3 mr-1" /> Suggested
            </p>
            {suggestions.map((s) => (
              <button
                key={s.title}
                type="button"
                disabled={isSending}
                onClick={() => void sendMessage(s.prompt)}
                className="w-full rounded-lg bg-[var(--shell-input-bg)] border border-[var(--shell-input-border)] px-3 py-2 text-left text-[11px] font-medium text-[var(--shell-foreground)] hover:border-[var(--brand)] transition-colors disabled:opacity-50"
              >
                {s.title}
              </button>
            ))}
          </div>
        )}

        {/* Chat messages */}
        {messages.map((msg, i) => (
          <MessageBubble
            key={i}
            msg={msg}
            index={i}
            isLastMessage={i === messages.length - 1}
            onQuickSend={sendMessage}
          />
        ))}

        {isSending && (
          <div className="flex justify-start">
            <div className="inline-flex items-center gap-3 rounded-2xl px-4 py-3">
              <div className="flex items-center gap-1 h-2">
                <span className="h-1 w-1 rounded-full bg-[var(--brand)] animate-bounce [animation-delay:0ms]" />
                <span className="h-1 w-1 rounded-full bg-[var(--brand)] animate-bounce [animation-delay:150ms]" />
                <span className="h-1 w-1 rounded-full bg-[var(--brand)] animate-bounce [animation-delay:300ms]" />
              </div>
              <span className="text-[10px] text-[var(--shell-muted)]">
                {contextMaintenanceStatus ?? "Menyusun jawaban..."}
              </span>
            </div>
          </div>
        )}

        {!isSending && contextMaintenanceStatus && (
          <div className="flex justify-start">
            <div className="rounded-full border border-[var(--shell-border,var(--border))] bg-[var(--shell-hover)]/60 px-3 py-1 text-[10px] text-[var(--shell-muted)]">
              {contextMaintenanceStatus}
            </div>
          </div>
        )}
      </div>

      {/* Error */}
      {error && (
        <div className="mx-4 mb-2 rounded-lg bg-[var(--danger-soft)] border border-[var(--danger)]/20 px-3 py-2 text-[10px] text-[var(--danger)]">
          {error}
        </div>
      )}

      {/* Input area */}
      <form onSubmit={handleSubmit} className="shrink-0 p-3 pt-0">
        <ScopeBadge scopeKey={scopeKey} title={activePageTitle} />
        <div className="rounded-xl bg-[var(--shell-input-bg)] border border-[var(--shell-input-border)] ring-0">
          <textarea
            ref={textareaRef}
            rows={1}
            value={input}
            disabled={isSending}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                void sendMessage(input);
              }
            }}
            placeholder="Tanya tentang ujian, kelas, siswa..."
            className="w-full resize-none bg-transparent px-3.5 pt-3 pb-1.5 text-[12px] leading-relaxed text-[var(--shell-foreground)] outline-none placeholder:text-[var(--shell-muted)] disabled:opacity-50 min-h-[36px] max-h-[120px]"
          />
          {/* Toolbar */}
          <div className="flex items-center justify-between px-2.5 pb-2.5 pt-0.5">
            <div className="flex items-center gap-1">
              <AttachMenu />
              <ModelSelector />
            </div>
            {isSending ? (
              <button
                type="button"
                onClick={stopStreaming}
                className="flex h-7 items-center gap-1.5 rounded-lg bg-red-600 px-2.5 text-[11px] font-semibold text-white hover:bg-red-700 transition-all active:scale-[0.97]"
              >
                <StopCircle className="h-3 w-3" />
                <span className="hidden sm:inline">Stop</span>
              </button>
            ) : (
              <button
                type="submit"
                disabled={!input.trim()}
                className="flex h-7 items-center gap-1.5 rounded-lg bg-[var(--brand)] px-2.5 text-[11px] font-semibold text-white hover:opacity-90 disabled:opacity-40 transition-all active:scale-[0.97]"
              >
                <SendHorizontal className="h-3 w-3" />
                <span className="hidden sm:inline">Send</span>
              </button>
            )}
          </div>
        </div>
      </form>
      <ConfirmDialog
        open={confirmClear}
        title="Hapus riwayat chat?"
        description="Seluruh riwayat chat AI di scope ini akan dihapus permanen. Konteks akan dimulai dari awal."
        confirmLabel="Hapus"
        cancelLabel="Batal"
        destructive
        loading={clearingHistory}
        onConfirm={handleClearHistory}
        onCancel={() => setConfirmClear(false)}
      />
    </aside>
  );
}

// parseActiveEntities walks the current pathname and extracts the
// entity IDs the user is looking at. The backend uses these to enrich
// the AI system prompt with concrete state (e.g. when the user is on
// /app/exams/{id} the AI sees the exam title, section + question
// count, blueprint kisi-kisi slots) so suggestions stay grounded in
// the page and don't duplicate existing items.
//
// Recognised shapes (UUID validated to avoid leaking junk):
//   /app/exams/{examId}              → { view: 'exam-detail',     examId }
//   /app/blueprints/{templateId}     → { view: 'blueprint-detail', templateId }
//   /app/courses/{courseId}          → { view: 'course-detail',   courseId }
//   /app/stimuli/{stimulusId}        → { view: 'stimulus-detail', stimulusId }
// Anything else → { view: '<segment>' } so the model can still see
// where the user is.
function parseActiveEntities(pathname: string): Record<string, string> {
  if (!pathname) return {};
  const segments = pathname.split("/").filter(Boolean);
  // strip the leading 'app'
  const after = segments[0] === "app" ? segments.slice(1) : segments;
  if (after.length === 0) return { view: "home" };

  const entities: Record<string, string> = { view: after.join(":") };
  const uuid =
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

  // Match shape /app/{collection}/{id}
  if (after.length >= 2 && uuid.test(after[1])) {
    const collection = after[0];
    const id = after[1];
    switch (collection) {
      case "exams":
        entities.view = "exam-detail";
        entities.examId = id;
        break;
      case "blueprints":
        entities.view = "blueprint-detail";
        entities.templateId = id;
        break;
      case "courses":
        entities.view = "course-detail";
        entities.courseId = id;
        break;
      case "stimuli":
        entities.view = "stimulus-detail";
        entities.stimulusId = id;
        break;
      case "programs":
        entities.view = "program-detail";
        entities.programId = id;
        break;
      default:
        entities.view = `${collection}-detail`;
        entities.resourceId = id;
    }
  } else {
    // List / static page — just record the path so the model knows
    // "the user is on /app/exams" and can ask for a specific item.
    entities.view = after.join(":");
  }
  return entities;
}

// deriveScopeKey produces a stable session-scoping identifier from
// active page entities. Mirrors the backend's deriveScopeKey: the
// chat session is keyed per resource so navigating between exams
// (or blueprints) loads the conversation specific to that resource
// instead of leaking residue across resources. The 'global' bucket
// catches the dashboard, list pages, and unrecognised routes.
function deriveScopeKey(active: Record<string, string>): string {
  if (active.examId) return `exam:${active.examId}`;
  if (active.templateId) return `blueprint:${active.templateId}`;
  if (active.courseId) return `course:${active.courseId}`;
  if (active.programId) return `program:${active.programId}`;
  return "global";
}
