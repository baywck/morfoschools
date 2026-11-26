"use client";

/**
 * RichEditor — TipTap-based rich text editor with LaTeX support.
 *
 * Used by the exam authoring surfaces (question content, explanation,
 * stimulus body) so teachers can paste formatted prose and inline math
 * notation. The editor stores HTML via TipTap's getHTML(); KaTeX-
 * rendered math is preserved in the document JSON via the math
 * extension's data attributes so re-loading the HTML re-renders the
 * formula intact.
 *
 * Storage shape: HTML string. Display-side rendering uses the
 * companion RenderedContent component (DOMPurify-sanitized).
 *
 * Toolbar: Bold / Italic / Underline / Bullet / Numbered / H2 / H3 /
 * Link / Image / Math (inline) / Math (block) / Clear formatting.
 */

import { useEffect, useRef, useState } from "react";
import {
  useEditor,
  EditorContent,
  NodeViewWrapper,
  ReactNodeViewRenderer,
  type Editor,
  type NodeViewProps,
} from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import Image from "@tiptap/extension-image";
import { mergeAttributes } from "@tiptap/core";
import Link from "@tiptap/extension-link";
import Placeholder from "@tiptap/extension-placeholder";
import Table from "@tiptap/extension-table";
import TableRow from "@tiptap/extension-table-row";
import TableHeader from "@tiptap/extension-table-header";
import TableCell from "@tiptap/extension-table-cell";
import { MathExtension } from "@aarkue/tiptap-math-extension";
import "katex/dist/katex.min.css";
import { usePrompt } from "@/components/ui/prompt-dialog";
import {
  Bold,
  Italic,
  Underline as UnderlineIcon,
  List,
  ListOrdered,
  Heading2,
  Heading3,
  Link as LinkIcon,
  Image as ImageIcon,
  Sigma,
  FunctionSquare,
  Eraser,
} from "lucide-react";
import { cn } from "@/lib/cn";
import { isHtmlContent } from "@/components/ui/rendered-content";
import { uploadExamImage } from "@/lib/modules-api";
import { useToast } from "@/components/ui/toast";

export interface RichEditorProps {
  value: string;
  onChange: (html: string) => void;
  placeholder?: string;
  minRows?: number;
  error?: string;
  disabled?: boolean;
  /** Optional aria label for the editor surface. */
  ariaLabel?: string;
  /** Enables direct image upload to the exam's R2 folder. */
  examId?: string;
}

const TOOLBAR_BTN_BASE =
  "inline-flex h-7 w-7 items-center justify-center rounded-md text-[var(--muted-foreground)] transition-colors hover:bg-[var(--muted)] hover:text-[var(--foreground)] focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--brand)]/40 disabled:cursor-not-allowed disabled:opacity-40";

const TOOLBAR_BTN_ACTIVE =
  "bg-[var(--brand-soft)] text-[var(--brand)] hover:bg-[var(--brand-soft)] hover:text-[var(--brand)]";

function ResizableImageView({ node, selected, updateAttributes }: NodeViewProps) {
  const imageRef = useRef<HTMLImageElement | null>(null);

  function startResize(event: React.PointerEvent<HTMLButtonElement>) {
    event.preventDefault();
    event.stopPropagation();
    const image = imageRef.current;
    if (!image) return;
    const startX = event.clientX;
    const startWidth = image.getBoundingClientRect().width;
    const parentWidth = image.parentElement?.parentElement?.getBoundingClientRect().width ?? startWidth;

    const move = (pointer: PointerEvent) => {
      const width = Math.max(120, Math.min(parentWidth, startWidth + pointer.clientX - startX));
      image.style.width = `${width}px`;
    };
    const stop = () => {
      const width = image.getBoundingClientRect().width;
      updateAttributes({ width: `${Math.round((width / parentWidth) * 100)}%` });
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop, { once: true });
  }

  return (
    <NodeViewWrapper className="my-2 flex max-w-full justify-center" data-drag-handle>
      <span
        className={cn(
          "group/image relative inline-block max-w-full cursor-move rounded-md",
          selected && "ring-2 ring-[var(--brand)] ring-offset-2 ring-offset-[var(--card)]",
        )}
      >
        <img
          ref={imageRef}
          src={node.attrs.src}
          alt={node.attrs.alt ?? ""}
          title={node.attrs.title ?? undefined}
          draggable={false}
          className="block h-auto max-w-full rounded-md"
          style={{ width: node.attrs.width || "100%" }}
        />
        {selected && (
          <>
            <span className="pointer-events-none absolute -left-1.5 -top-1.5 h-3 w-3 rounded-sm border-2 border-white bg-[var(--brand)] shadow" />
            <span className="pointer-events-none absolute -right-1.5 -top-1.5 h-3 w-3 rounded-sm border-2 border-white bg-[var(--brand)] shadow" />
            <span className="pointer-events-none absolute -bottom-1.5 -left-1.5 h-3 w-3 rounded-sm border-2 border-white bg-[var(--brand)] shadow" />
            <button
              type="button"
              contentEditable={false}
              onPointerDown={startResize}
              className="absolute -bottom-2 -right-2 h-4 w-4 cursor-nwse-resize rounded-sm border-2 border-white bg-[var(--brand)] shadow-md touch-none"
              aria-label="Resize gambar"
              title="Tarik untuk mengubah ukuran"
            />
            <span className="pointer-events-none absolute left-1/2 top-2 -translate-x-1/2 rounded-md bg-black/70 px-2 py-0.5 text-[9px] font-semibold text-white shadow-sm">
              Drag untuk pindah · tarik sudut untuk resize
            </span>
          </>
        )}
      </span>
    </NodeViewWrapper>
  );
}

const ResizableImage = Image.extend({
  draggable: true,
  addAttributes() {
    return {
      ...this.parent?.(),
      width: {
        default: "100%",
        parseHTML: (element) => element.getAttribute("width") || element.style.width || "100%",
        renderHTML: (attributes) => ({ width: attributes.width, style: `width:${attributes.width};height:auto` }),
      },
    };
  },
  renderHTML({ HTMLAttributes }) {
    return ["img", mergeAttributes(this.options.HTMLAttributes, HTMLAttributes)];
  },
  addNodeView() {
    return ReactNodeViewRenderer(ResizableImageView);
  },
});

/**
 * Pre-render raw `$...$` / `$$...$$` LaTeX delimiters in saved HTML
 * into the math-node span shape that @aarkue/tiptap-math-extension
 * expects. Without this, content saved as plain text containing
 * dollar-delimited LaTeX (typical for AI-generated questions or
 * legacy data) is loaded into the editor verbatim and never
 * upgraded into a math node — so KaTeX never renders.
 *
 * Strategy:
 *  - Walk the HTML as text outside of existing math node spans
 *    (avoid double-wrapping pre-converted nodes)
 *  - Replace `$$ ... $$` with display=yes spans first (longer wins)
 *  - Then replace `$ ... $` with inline (display=no) spans
 *  - Skip code/pre regions (LaTeX inside code blocks is intentional)
 *  - Escape attribute payload so quotes in latex don't break HTML
 */
function preprocessLatexDelimiters(html: string): string {
  if (!html) return html;
  if (!html.includes("$")) return html;

  // Skip if already contains math nodes — saved-by-editor content
  // already has the proper spans, no need to re-walk.
  if (html.includes('data-type="inlineMath"')) return html;

  // Tokenize on existing tags to avoid mutating attributes / inner HTML
  // of code blocks. Cheap heuristic: split on `<code...>...</code>`,
  // `<pre...>...</pre>`, and existing `<span data-type="inlineMath"...>...</span>`
  // and only transform the gaps between.
  const guardRe = /(<code\b[^>]*>[\s\S]*?<\/code>|<pre\b[^>]*>[\s\S]*?<\/pre>|<span\b[^>]*data-type="inlineMath"[^>]*>[\s\S]*?<\/span>)/gi;

  const escapeAttr = (s: string) =>
    s.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

  const transformChunk = (chunk: string): string => {
    // Display math: $$ ... $$ (non-greedy, must not contain inner $$)
    chunk = chunk.replace(/\$\$([\s\S]+?)\$\$/g, (_, latex: string) => {
      const trimmed = latex.trim();
      if (!trimmed) return `$$${latex}$$`;
      return `<span data-type="inlineMath" data-latex="${escapeAttr(trimmed)}" data-display="yes"></span>`;
    });
    // Inline math: $ ... $ (single-line, no nested $, no leading/trailing space)
    chunk = chunk.replace(/(?<![\\$])\$(?!\s)([^\n$]+?)(?<!\s)\$(?!\$)/g, (_, latex: string) => {
      const trimmed = latex.trim();
      if (!trimmed) return `$${latex}$`;
      return `<span data-type="inlineMath" data-latex="${escapeAttr(trimmed)}" data-display="no"></span>`;
    });
    return chunk;
  };

  const out: string[] = [];
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = guardRe.exec(html)) !== null) {
    if (m.index > last) {
      out.push(transformChunk(html.slice(last, m.index)));
    }
    out.push(m[0]);
    last = m.index + m[0].length;
  }
  if (last < html.length) {
    out.push(transformChunk(html.slice(last)));
  }
  return out.join("");
}


/**
 * Composed preprocessor for any value flowing INTO TipTap. Handles:
 *  1. Plain text from AI / legacy storage — escape HTML, split on
 *     blank lines into <p> blocks, single \n becomes <br>
 *  2. Raw `$...$` / `$$...$$` delimiters — expand into math node spans
 *
 * This is the single entry point for all RichEditor content so every
 * consumer (question editor, stimulus editor, options) benefits.
 * Exported so other surfaces (e.g. read-only viewers built on the
 * same input shape) can reuse it.
 */
export function prepareEditorContent(raw: string): string {
  if (!raw) return "";
  let html = raw;
  if (!isHtmlContent(html)) {
    const escapeText = (s: string) =>
      s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
    html = html
      .split(/\n{2,}/)
      .map((para) => {
        const escaped = escapeText(para);
        return `<p>${escaped.replace(/\n/g, "<br>")}</p>`;
      })
      .join("");
  }
  return preprocessLatexDelimiters(html);
}

export function RichEditor({
  value,
  onChange,
  placeholder,
  minRows = 3,
  error,
  disabled = false,
  ariaLabel,
  examId,
}: RichEditorProps) {
  // Track the last value emitted from the editor so external resets
  // (e.g. parent wipes the value back to "") force a setContent without
  // triggering an infinite onChange loop.
  const lastEmittedRef = useRef<string>(value);

  const editor = useEditor({
    extensions: [
      StarterKit.configure({
        heading: { levels: [2, 3] },
      }),
      ResizableImage.configure({ inline: false, allowBase64: false }),
      Link.configure({
        openOnClick: false,
        HTMLAttributes: { target: "_blank", rel: "noopener noreferrer" },
      }),
      Placeholder.configure({
        placeholder: placeholder ?? "Tulis di sini...",
        emptyEditorClass:
          "before:content-[attr(data-placeholder)] before:text-[var(--muted-foreground)] before:float-left before:pointer-events-none before:h-0",
      }),
      MathExtension.configure({
        evaluation: false,
        addInlineMath: true,
        renderTextMode: "raw-latex",
      }),
      // Tables: AI-authored stimuli/questions carry <table> HTML; without
      // these extensions TipTap silently DROPS tables on edit.
      Table.configure({ resizable: false }),
      TableRow,
      TableHeader,
      TableCell,
    ],
    content: prepareEditorContent(value || ""),
    editable: !disabled,
    immediatelyRender: false,
    editorProps: {
      attributes: {
        class: cn(
          "prose prose-sm max-w-none w-full px-3 py-2 text-[13px] leading-relaxed text-[var(--foreground)] outline-none",
          "[&_p]:my-1 [&_h2]:mt-2 [&_h2]:mb-1 [&_h3]:mt-2 [&_h3]:mb-1",
          "[&_ul]:list-disc [&_ul]:pl-5 [&_ol]:list-decimal [&_ol]:pl-5",
          "[&_a]:text-[var(--brand)] [&_a]:underline",
          "[&_img]:rounded-md [&_img]:max-w-full",
          "[&_table]:my-2 [&_table]:w-full [&_table]:border-collapse",
          "[&_th]:border [&_th]:border-[var(--border)] [&_th]:bg-[var(--accent)]/40 [&_th]:px-2 [&_th]:py-1 [&_th]:text-left [&_th]:font-semibold",
          "[&_td]:border [&_td]:border-[var(--border)] [&_td]:px-2 [&_td]:py-1",
        ),
        ...(ariaLabel ? { "aria-label": ariaLabel } : {}),
      },
    },
    onUpdate: ({ editor: ed }) => {
      const html = ed.getHTML();
      lastEmittedRef.current = html;
      onChange(html);
    },
  });

  // External value sync — when the parent forcibly resets the value
  // (e.g. clearing a draft), push it into the editor without nuking
  // the user's mid-edit state.
  useEffect(() => {
    if (!editor) return;
    if (value === lastEmittedRef.current) return;
    if (value === editor.getHTML()) return;
    editor.commands.setContent(prepareEditorContent(value || ""), false);
    lastEmittedRef.current = value;
  }, [value, editor]);

  // Disabled state passes through to TipTap.
  useEffect(() => {
    if (!editor) return;
    editor.setOptions({ editable: !disabled });
  }, [disabled, editor]);

  const minHeight = Math.max(minRows, 2) * 22 + 16;

  return (
    <div
      className={cn(
        "rounded-lg border bg-[var(--card)] transition-colors",
        error
          ? "border-[var(--danger)] focus-within:border-[var(--danger)]"
          : "border-[var(--border)] focus-within:border-[var(--brand)] focus-within:ring-2 focus-within:ring-[var(--field-ring)]",
        disabled && "opacity-60 cursor-not-allowed",
      )}
    >
      <Toolbar editor={editor} disabled={disabled} examId={examId} />
      <div
        className="overflow-y-auto"
        style={{ minHeight }}
        onClick={() => editor?.chain().focus().run()}
      >
        <EditorContent editor={editor} />
      </div>
      {error && (
        <p
          className="border-t border-[var(--danger)]/30 px-3 py-1.5 text-[11px] font-medium text-[var(--danger)]"
          role="alert"
        >
          {error}
        </p>
      )}
    </div>
  );
}

function Toolbar({
  editor,
  disabled,
  examId,
}: {
  editor: Editor | null;
  disabled: boolean;
  examId?: string;
}) {
  const prompt = usePrompt();
  const { toast } = useToast();
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [uploadProgress, setUploadProgress] = useState<number | null>(null);
  if (!editor) {
    return (
      <div
        className="flex items-center gap-0.5 border-b border-[var(--border)] bg-[var(--accent)]/40 px-1.5 py-1"
        aria-hidden
      >
        <div className="h-7 w-full" />
      </div>
    );
  }
  // After the early return TypeScript can't narrow `editor` inside
  // nested closures, so we re-bind it to a local const.
  const ed: Editor = editor;

  function btn(props: {
    onClick: () => void;
    active?: boolean;
    label: string;
    icon: React.ReactNode;
    forceDisabled?: boolean;
  }) {
    return (
      <button
        type="button"
        onClick={props.onClick}
        disabled={disabled || props.forceDisabled}
        aria-pressed={!!props.active}
        aria-label={props.label}
        title={props.label}
        className={cn(TOOLBAR_BTN_BASE, props.active && TOOLBAR_BTN_ACTIVE)}
      >
        {props.icon}
      </button>
    );
  }

  async function handleLink() {
    const previous = ed.getAttributes("link").href as string | undefined;
    const url = await prompt({
      title: previous ? "Edit link" : "Tambah link",
      label: "URL",
      defaultValue: previous ?? "https://",
      placeholder: "https://example.com",
      confirmLabel: previous ? "Update" : "Tambah",
    });
    if (url === null) return;
    if (url === "") {
      ed.chain().focus().extendMarkRange("link").unsetLink().run();
      return;
    }
    ed.chain().focus().extendMarkRange("link").setLink({ href: url }).run();
  }

  async function handleImageUpload(file: File) {
    if (!examId) return;
    setUploadProgress(0);
    const result = await uploadExamImage(examId, file, setUploadProgress);
    setUploadProgress(null);
    if (result.error || !result.data?.url) {
      toast({ tone: "error", title: "Gagal mengunggah gambar", description: result.error?.message });
      return;
    }
    ed.chain().focus().setImage({ src: result.data.url, alt: file.name }).updateAttributes("image", { width: "100%" }).run();
    toast({ tone: "success", title: "Gambar berhasil diunggah" });
  }

  async function handleImageURL() {
    const url = await prompt({
      title: "Sisipkan gambar dari URL",
      label: "URL gambar",
      defaultValue: "https://",
      placeholder: "https://example.com/image.png",
      confirmLabel: "Sisipkan",
    });
    if (url) ed.chain().focus().setImage({ src: url }).updateAttributes("image", { width: "100%" }).run();
  }

  async function handleInlineMath() {
    const latex = await prompt({
      title: "Math (inline)",
      description: "Tulis ekspresi LaTeX. Akan dirender inline dengan teks.",
      label: "LaTeX",
      defaultValue: "x^2 + y^2 = z^2",
      placeholder: "x^2 + y^2 = z^2",
      confirmLabel: "Sisipkan",
      multiline: true,
    });
    if (!latex) return;
    // Insert delimiter-wrapped text so the math extension's input
    // rule converts it into an inline-math node.
    ed.chain().focus().insertContent(`$${latex}$`).run();
  }

  async function handleBlockMath() {
    const latex = await prompt({
      title: "Math (block)",
      description:
        "Tulis ekspresi LaTeX. Akan dirender sebagai block math (centered, baris sendiri).",
      label: "LaTeX",
      defaultValue: "\\sum_{i=1}^{n} i = \\frac{n(n+1)}{2}",
      placeholder: "\\sum_{i=1}^{n} i = \\frac{n(n+1)}{2}",
      confirmLabel: "Sisipkan",
      multiline: true,
    });
    if (!latex) return;
    ed.chain().focus().insertContent(`$$${latex}$$`).run();
  }

  return (
    <div
      className="flex flex-wrap items-center gap-0.5 border-b border-[var(--border)] bg-[var(--accent)]/40 px-1.5 py-1"
      role="toolbar"
      aria-label="Format teks"
    >
      {btn({
        onClick: () => ed.chain().focus().toggleBold().run(),
        active: ed.isActive("bold"),
        label: "Bold",
        icon: <Bold size={13} />,
      })}
      {btn({
        onClick: () => ed.chain().focus().toggleItalic().run(),
        active: ed.isActive("italic"),
        label: "Italic",
        icon: <Italic size={13} />,
      })}
      {btn({
        onClick: () => ed.chain().focus().toggleStrike().run(),
        active: ed.isActive("strike"),
        label: "Strikethrough",
        icon: <UnderlineIcon size={13} />,
      })}
      <span className="mx-0.5 h-4 w-px bg-[var(--border)]" aria-hidden />
      {btn({
        onClick: () =>
          ed.chain().focus().toggleHeading({ level: 2 }).run(),
        active: ed.isActive("heading", { level: 2 }),
        label: "Heading 2",
        icon: <Heading2 size={13} />,
      })}
      {btn({
        onClick: () =>
          ed.chain().focus().toggleHeading({ level: 3 }).run(),
        active: ed.isActive("heading", { level: 3 }),
        label: "Heading 3",
        icon: <Heading3 size={13} />,
      })}
      <span className="mx-0.5 h-4 w-px bg-[var(--border)]" aria-hidden />
      {btn({
        onClick: () => ed.chain().focus().toggleBulletList().run(),
        active: ed.isActive("bulletList"),
        label: "Bullet list",
        icon: <List size={13} />,
      })}
      {btn({
        onClick: () => ed.chain().focus().toggleOrderedList().run(),
        active: ed.isActive("orderedList"),
        label: "Numbered list",
        icon: <ListOrdered size={13} />,
      })}
      <span className="mx-0.5 h-4 w-px bg-[var(--border)]" aria-hidden />
      {btn({
        onClick: handleLink,
        active: ed.isActive("link"),
        label: "Tambah link",
        icon: <LinkIcon size={13} />,
      })}
      {examId && (
        <>
          <input
            ref={fileRef}
            type="file"
            accept="image/png,image/jpeg,image/webp,image/gif"
            className="hidden"
            onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = "";
              if (file) void handleImageUpload(file);
            }}
          />
          {btn({
            onClick: () => fileRef.current?.click(),
            active: ed.isActive("image"),
            label: uploadProgress === null ? "Unggah gambar" : `Mengunggah ${uploadProgress}%`,
            icon: uploadProgress === null ? <ImageIcon size={13} /> : <span className="text-[9px] font-bold tabular-nums">{uploadProgress}%</span>,
            forceDisabled: uploadProgress !== null,
          })}
        </>
      )}
      {btn({
        onClick: handleImageURL,
        label: "Gambar dari URL",
        icon: <LinkIcon size={13} />,
      })}
      {ed.isActive("image") && (
        <div className="ml-1 flex items-center gap-0.5 border-l border-[var(--border)] pl-1" aria-label="Ukuran gambar">
          {(["25%", "50%", "75%", "100%"] as const).map((width) => (
            <button
              key={width}
              type="button"
              disabled={disabled}
              onClick={() => ed.chain().focus().updateAttributes("image", { width }).run()}
              className={cn(TOOLBAR_BTN_BASE, "w-auto px-1.5 text-[9px] font-bold", ed.getAttributes("image").width === width && TOOLBAR_BTN_ACTIVE)}
              aria-label={`Ukuran gambar ${width}`}
              title={`Ukuran ${width}`}
            >
              {width}
            </button>
          ))}
        </div>
      )}
      <span className="mx-0.5 h-4 w-px bg-[var(--border)]" aria-hidden />
      {btn({
        onClick: handleInlineMath,
        label: "Math (inline)",
        icon: <Sigma size={13} />,
      })}
      {btn({
        onClick: handleBlockMath,
        label: "Math (block)",
        icon: <FunctionSquare size={13} />,
      })}
      <span className="mx-0.5 h-4 w-px bg-[var(--border)]" aria-hidden />
      {btn({
        onClick: () =>
          ed.chain().focus().clearNodes().unsetAllMarks().run(),
        label: "Hapus formatting",
        icon: <Eraser size={13} />,
      })}
      {uploadProgress !== null && (
        <div className="mt-1 flex w-full items-center gap-2 border-t border-[var(--border)] px-1 pt-1" role="status" aria-live="polite">
          <div className="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-[var(--muted)]">
            <div className="h-full rounded-full bg-[var(--brand)] transition-[width]" style={{ width: `${uploadProgress}%` }} />
          </div>
          <span className="w-8 text-right text-[9px] font-bold tabular-nums text-[var(--brand)]">{uploadProgress}%</span>
        </div>
      )}
    </div>
  );
}
