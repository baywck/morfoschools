"use client";

/**
 * RenderedContent — read-only renderer for HTML produced by the
 * RichEditor. Sanitizes via DOMPurify before injecting; KaTeX styles
 * are loaded once at module level so math rendered into the HTML
 * (span.katex / span.katex-display) keeps its layout.
 *
 * Plain-text fallback: legacy questions stored content as raw text.
 * isHtmlContent() inspects the leading characters; when the string
 * doesn't look like HTML we wrap it in a <p> with whitespace
 * preservation so line breaks survive.
 */

import { useEffect, useMemo, useRef } from "react";
import DOMPurify from "dompurify";
import katex from "katex";
import "katex/dist/katex.min.css";
import { cn } from "@/lib/cn";

export interface RenderedContentProps {
  html: string;
  className?: string;
}

const SANITIZER_CONFIG = {
  ALLOWED_TAGS: [
    "p",
    "br",
    "strong",
    "em",
    "u",
    "s",
    "code",
    "pre",
    "blockquote",
    "h1",
    "h2",
    "h3",
    "h4",
    "h5",
    "h6",
    "ul",
    "ol",
    "li",
    "a",
    "img",
    "span",
    "div",
    "hr",
    "table",
    "thead",
    "tbody",
    "tr",
    "th",
    "td",
    // KaTeX-rendered math leaves behind these. Allow them all so the
    // rendered output keeps its layout — DOMPurify still strips event
    // handlers, scripts, and unknown protocols.
    "math",
    "annotation",
    "semantics",
    "mrow",
    "mi",
    "mo",
    "mn",
    "ms",
    "mtext",
    "mspace",
    "mfrac",
    "msup",
    "msub",
    "msubsup",
    "msqrt",
    "mroot",
    "munder",
    "mover",
    "munderover",
    "mtable",
    "mtr",
    "mtd",
    "mstyle",
    "mpadded",
    "mphantom",
    "mglyph",
    "menclose",
  ],
  ALLOWED_ATTR: [
    "href",
    "src",
    "alt",
    "title",
    "target",
    "rel",
    "class",
    "style",
    "data-latex",
    "data-evaluate",
    "data-display",
    "data-type",
    "aria-hidden",
    "aria-label",
    "role",
    "colspan",
    "rowspan",
    "scope",
    "width",
    "height",
  ],
  ALLOW_DATA_ATTR: true,
};

// DOMPurify 3.x ships its own typings; @types/dompurify has stale
// types that disagree with the runtime API. We cast at the call site
// so the strict ALLOWED_ATTR list keeps its narrow literal types
// without leaking that into DOMPurify's union.
type DomPurifyConfig = Parameters<typeof DOMPurify.sanitize>[1];

// Matches a real opening/closing tag anywhere in the string, so content
// that starts with prose but carries markup ("Judul:<br><em>…") is still
// treated as HTML instead of being escaped into visible tags. Requires a
// letter right after `<` and a closing `>`, so "a < b" stays plain text.
const HTML_TAG_RE = /<\/?[a-z][a-z0-9-]*(\s[^<>]*)?\/?>/i;

export function isHtmlContent(s: string): boolean {
  if (!s) return false;
  if (s.trimStart().startsWith("<")) return true;
  return HTML_TAG_RE.test(s);
}

export function RenderedContent({ html, className }: RenderedContentProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const sanitized = useMemo(() => {
    if (!html) return "";
    // Plain text path: escape HTML first, THEN run LaTeX preprocess so
    // dollar delimiters survive escaping (\$ stays \$ in the escaped
    // string). Wrapping in <p style=pre-wrap> preserves user newlines
    // for prose paragraphs.
    const prepared = isHtmlContent(html)
      ? preprocessLatexDelimiters(html)
      : preprocessLatexDelimiters(
          `<p style="white-space: pre-wrap;">${escapeHtml(html)}</p>`,
        );
    return DOMPurify.sanitize(prepared, SANITIZER_CONFIG as DomPurifyConfig);
  }, [html]);

  // After the sanitized HTML mounts, walk every math-node span and
  // render KaTeX into it. The math extension only renders inside
  // the TipTap editor (NodeViewRenderer); for read-only consumers we
  // need a one-shot render here so the saved HTML displays properly.
  useEffect(() => {
    const root = containerRef.current;
    if (!root) return;
    // `data-latex` is the canonical math marker. Do not also require
    // `data-type`: legacy/escaped editor HTML may lose or normalize it.
    const nodes = root.querySelectorAll<HTMLSpanElement>("span[data-latex]");
    nodes.forEach((node) => {
      if (node.dataset.katexRendered === "1") return;
      const latex = node.getAttribute("data-latex") ?? "";
      const display = node.getAttribute("data-display") === "yes";
      try {
        katex.render(latex, node, {
          displayMode: display,
          throwOnError: false,
          output: "html",
        });
        node.dataset.katexRendered = "1";
      } catch {
        // Leave latex source visible if KaTeX can't parse — better
        // than blanking the slot silently.
        node.textContent = display ? `$$${latex}$$` : `$${latex}$`;
      }
    });
  }, [sanitized]);

  if (!sanitized) {
    return (
      <span className={cn("italic text-[var(--muted-foreground)]", className)}>
        (kosong)
      </span>
    );
  }

  return (
    <div
      ref={containerRef}
      className={cn(
        "prose prose-sm max-w-none text-[13px] leading-relaxed text-[var(--foreground)]",
        "[&_p]:my-1 [&_h2]:mt-2 [&_h2]:mb-1 [&_h3]:mt-2 [&_h3]:mb-1",
        "[&_ul]:list-disc [&_ul]:pl-5 [&_ol]:list-decimal [&_ol]:pl-5",
        "[&_a]:text-[var(--brand)] [&_a]:underline",
        "[&_img]:rounded-md [&_img]:max-w-full",
        "[&_table]:my-2 [&_table]:w-full [&_table]:border-collapse",
        "[&_th]:border [&_th]:border-[var(--border)] [&_th]:bg-[var(--accent)]/40 [&_th]:px-2 [&_th]:py-1 [&_th]:text-left [&_th]:font-semibold",
        "[&_td]:border [&_td]:border-[var(--border)] [&_td]:px-2 [&_td]:py-1",
        className,
      )}
      // sanitized via DOMPurify above; safe to inject.
      dangerouslySetInnerHTML={{ __html: sanitized }}
    />
  );
}

/**
 * Pre-render raw `$...$` / `$$...$$` LaTeX delimiters into the math
 * node span shape used by @aarkue/tiptap-math-extension. Mirror of the
 * preprocessor in rich-editor.tsx so saved + raw content display
 * identically.
 */
function preprocessLatexDelimiters(html: string): string {
  if (!html) return html;

  // Persisted editor math spans are empty by design. Render them before
  // sanitizing so compact previews do not depend on a post-mount effect.
  html = html.replace(
    /<span\b([^>]*\bdata-latex=(?:"([^"]*)"|'([^']*)')[^>]*)>[\s\S]*?<\/span>/gi,
    (_, attrs: string, doubleQuoted: string | undefined, singleQuoted: string | undefined) => {
      const latex = decodeHtmlEntities(doubleQuoted ?? singleQuoted ?? "");
      const display = /\bdata-display=(?:"yes"|'yes')/i.test(attrs);
      return katex.renderToString(latex, {
        displayMode: display,
        throwOnError: false,
        output: "html",
      });
    },
  );

  if (!html.includes("$")) return html;
  const guardRe = /(<code\b[^>]*>[\s\S]*?<\/code>|<pre\b[^>]*>[\s\S]*?<\/pre>|<span\b[^>]*data-type="inlineMath"[^>]*>[\s\S]*?<\/span>)/gi;
  const renderMath = (latex: string, displayMode: boolean) =>
    katex.renderToString(decodeHtmlEntities(latex.trim()), {
      displayMode,
      throwOnError: false,
      output: "html",
    });
  const transformChunk = (chunk: string): string => {
    chunk = chunk.replace(/\$\$([\s\S]+?)\$\$/g, (_, latex: string) => {
      const trimmed = latex.trim();
      return trimmed ? renderMath(trimmed, true) : `$$${latex}$$`;
    });
    chunk = chunk.replace(/(?<![\\$])\$(?!\s)([^\n$]+?)(?<!\s)\$(?!\$)/g, (_, latex: string) => {
      const trimmed = latex.trim();
      return trimmed ? renderMath(trimmed, false) : `$${latex}$`;
    });
    return chunk;
  };
  const out: string[] = [];
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = guardRe.exec(html)) !== null) {
    if (m.index > last) out.push(transformChunk(html.slice(last, m.index)));
    out.push(m[0]);
    last = m.index + m[0].length;
  }
  if (last < html.length) out.push(transformChunk(html.slice(last)));
  return out.join("");
}

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

/**
 * Strip HTML tags from a value for use in a compact preview slot
 * (collapsed accordion header). Preserves spaces between block
 * elements and truncates to maxLen with an ellipsis.
 */
// Named entities seen in question content (mostly from Word/OOXML → HTML
// conversion and AI-authored math). This is rendered as plain JSX text, not
// dangerouslySetInnerHTML, so the browser never gets a chance to decode these
// itself the way it does inside RenderedContent/RichEditor — without this
// table, even well-formed entities like "&hellip;" show up as literal text.
const NAMED_ENTITIES: Record<string, string> = {
  amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " ",
  hellip: "…", minus: "−", times: "×", divide: "÷", plusmn: "±", deg: "°",
  frac12: "½", frac14: "¼", frac34: "¾", frac13: "⅓", frac23: "⅔",
  radic: "√", sup2: "²", sup3: "³", ne: "≠", le: "≤", ge: "≥", infin: "∞",
  rarr: "→", larr: "←", middot: "·", pi: "π", alpha: "α", beta: "β",
};

/** Decodes numeric (&#39; &#x27;) and known named HTML entities. Entities
 * with no match (e.g. a stray "&frac;" with no numeric suffix — not a real
 * HTML5 entity) are left as-is, same as how a browser's HTML parser treats
 * an unrecognized entity: it's a content defect, not something to paper
 * over with a guess. */
function decodeHtmlEntities(value: string): string {
  return value.replace(/&(#x?[0-9a-fA-F]+|[a-zA-Z]+);/g, (match, code: string) => {
    if (code[0] === "#") {
      const codePoint = code[1] === "x" || code[1] === "X"
        ? parseInt(code.slice(2), 16)
        : parseInt(code.slice(1), 10);
      return Number.isFinite(codePoint) ? String.fromCodePoint(codePoint) : match;
    }
    return NAMED_ENTITIES[code] ?? match;
  });
}

/** Unwrap legacy/AI content that persisted editor HTML as escaped text. */
export function normalizeEscapedHtml(value: string): string {
  if (!value || isHtmlContent(value)) return value;
  const decoded = decodeHtmlEntities(value);
  return isHtmlContent(decoded) ? decoded : value;
}

export function stripHtmlPreview(value: string, maxLen = 120): string {
  if (!value) return "";
  const normalized = normalizeEscapedHtml(value);
  if (!isHtmlContent(normalized)) {
    return normalized.length > maxLen ? normalized.slice(0, maxLen - 1) + "…" : normalized;
  }
  const withSpaces = normalized.replace(/<\/(p|div|li|h[1-6]|br)>/gi, " ");
  const stripped = decodeHtmlEntities(
    withSpaces.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim(),
  );
  if (!stripped) return "";
  return stripped.length > maxLen
    ? stripped.slice(0, maxLen - 1) + "…"
    : stripped;
}
