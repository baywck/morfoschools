const compactHeaderPattern = /^(no|nomor|#|id|urut|posisi|position|level|cognitive|kognitif|difficulty|kesulitan|bobot|poin|points|skor|score|kode|code|kd|cp|fase|kelas|semester|tipe|type|bentuk|status)$/i;
const narrativeHeaderPattern = /\b(materi|indikator|deskripsi|description|tujuan|tp|capaian|kompetensi|question|pertanyaan|catatan|notes|ringkasan|summary|rumus|formula)\b/i;

function normalizeHeader(label: string) {
  return label.toLowerCase().replace(/[^a-z0-9\s]/g, " ").replace(/\s+/g, " ").trim();
}

function splitMarkdownTableCells(line: string) {
  const trimmed = line.trim();
  const body = trimmed.startsWith("|") ? trimmed.slice(1) : trimmed;
  const withoutTrailingDelimiter = body.endsWith("|") ? body.slice(0, -1) : body;
  const cells: string[] = [];
  let current = "";

  for (let i = 0; i < withoutTrailingDelimiter.length; i += 1) {
    const char = withoutTrailingDelimiter[i];
    const next = withoutTrailingDelimiter[i + 1];
    if (char === "\\" && next === "|") {
      current += "|";
      i += 1;
      continue;
    }
    if (char === "|") {
      cells.push(current.trim());
      current = "";
      continue;
    }
    current += char;
  }
  cells.push(current.trim());
  return cells;
}

export function isMarkdownTableLine(line: string) {
  const trimmed = line.trim();
  return trimmed.startsWith("|") && trimmed.includes("|");
}

export function isMarkdownTableSeparator(line: string) {
  // GFM only requires one dash per column (":--:" is a valid centered
  // column); requiring 3+ rejected real separators the model emits.
  return /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$/.test(line);
}

// Some models (observed with deepseek-v4-flash-free) emit a blank line
// between every table row instead of tight GFM rows. A real table still
// needs recognising in that shape, so lookups skip over blank lines rather
// than requiring the next line to be adjacent.
function nextNonBlankIndex(lines: string[], index: number) {
  let i = index;
  while (i < lines.length && (lines[i] || "").trim() === "") i += 1;
  return i;
}

export function isMarkdownTableStart(lines: string[], index: number) {
  if (!isMarkdownTableLine(lines[index] || "")) return false;
  const separatorIndex = nextNonBlankIndex(lines, index + 1);
  return isMarkdownTableSeparator(lines[separatorIndex] || "");
}

export function collectMarkdownTableLines(lines: string[], startIndex: number) {
  const separatorIndex = nextNonBlankIndex(lines, startIndex + 1);
  const tableLines = [lines[startIndex] || "", lines[separatorIndex] || ""];
  const header = parseMarkdownTableRow(lines[startIndex] || "");
  const expectedCells = header.length;
  let index = separatorIndex + 1;
  let lastConsumedIndex = separatorIndex;

  while (index < lines.length) {
    const line = lines[index] || "";

    if (line.trim() === "") {
      // A blank line only continues the table if a data row follows it;
      // otherwise it's the table's actual end and must not be consumed.
      const peekIndex = nextNonBlankIndex(lines, index);
      if (peekIndex < lines.length && isLikelyMarkdownTableDataLine(lines[peekIndex] || "")) {
        index = peekIndex;
        continue;
      }
      break;
    }

    if (isLikelyMarkdownTableDataLine(line)) {
      tableLines.push(line);
      lastConsumedIndex = index;
      index += 1;
      continue;
    }

    if (shouldAppendTableContinuation(line, tableLines, expectedCells)) {
      tableLines[tableLines.length - 1] = `${tableLines[tableLines.length - 1]} ${line.trim()}`;
      lastConsumedIndex = index;
      index += 1;
      continue;
    }

    break;
  }

  return { tableLines, endIndex: lastConsumedIndex };
}

function isLikelyMarkdownTableDataLine(line: string) {
  const trimmed = line.trim();
  return isMarkdownTableLine(trimmed) || /^\d+\s*\|/.test(trimmed);
}

function shouldAppendTableContinuation(line: string, tableLines: string[], expectedCells: number) {
  const trimmed = line.trim();
  if (!trimmed || tableLines.length <= 2) return false;
  const previous = tableLines[tableLines.length - 1] || "";
  const previousCellCount = splitMarkdownTableCells(previous).length;
  const hasCellDeficit = previousCellCount < expectedCells;
  const hasUnclosedBold = ((previous.match(/\*\*/g) || []).length % 2) === 1;
  const hasDanglingEscape = /\\\s*$/.test(previous);
  return hasCellDeficit || hasUnclosedBold || hasDanglingEscape;
}

export function parseMarkdownTableRow(line: string, expectedCells?: number, header: string[] = []) {
  const cells = splitMarkdownTableCells(line);
  if (!expectedCells || cells.length === expectedCells) return cells;
  if (cells.length < expectedCells) return [...cells, ...Array.from({ length: expectedCells - cells.length }, () => "")];
  return repairOverflowCells(cells, expectedCells, header);
}

function repairOverflowCells(cells: string[], expectedCells: number, header: string[]) {
  const overflow = cells.length - expectedCells;
  const mergeSpan = overflow + 1;
  let best = cells.slice(0, expectedCells);
  let bestScore = Number.NEGATIVE_INFINITY;

  for (let mergeIndex = 0; mergeIndex <= cells.length - mergeSpan; mergeIndex += 1) {
    const merged = cells.slice(mergeIndex, mergeIndex + mergeSpan).join(" | ").trim();
    const candidate = [
      ...cells.slice(0, mergeIndex),
      merged,
      ...cells.slice(mergeIndex + mergeSpan),
    ];
    if (candidate.length !== expectedCells) continue;
    const score = scoreRepairedRow(candidate, header, mergeIndex, merged);
    if (score > bestScore) {
      bestScore = score;
      best = candidate;
    }
  }

  return best;
}

function scoreRepairedRow(candidate: string[], header: string[], mergeIndex: number, merged: string) {
  let score = 0;
  const mergeHeader = normalizeHeader(header[mergeIndex] || "");

  if (narrativeHeaderPattern.test(mergeHeader)) score += 5;
  if (compactHeaderPattern.test(mergeHeader)) score -= 6;
  if (mergeIndex === 0 || mergeIndex === candidate.length - 1) score -= 4;
  if (/P\s*\([^)]*$|P\s*\([^)]*\)|[∩∪≤≥=]|\\frac|\$/.test(merged)) score += 4;
  if ((merged.match(/\*\*/g) || []).length >= 2) score += 1;

  for (let i = 0; i < candidate.length; i += 1) {
    const label = normalizeHeader(header[i] || "");
    const value = candidate[i].trim();
    const compact = compactHeaderPattern.test(label);
    const narrative = narrativeHeaderPattern.test(label);

    if (/^(no|nomor|#|urut|posisi|position)$/.test(label)) score += /^\d{1,4}$/.test(value) ? 3 : -3;
    if (/\b(level|cognitive|kognitif)\b/.test(label)) score += /^C[1-6]$/i.test(value) ? 4 : value.length <= 12 ? 1 : -4;
    if (/\b(tipe|type|bentuk|status|fase|kelas|semester|kode|code|kd|cp)\b/.test(label)) score += value.length <= 28 ? 2 : -2;
    if (compact && value.length > 36) score -= 2;
    if (narrative && value.length >= 18) score += 2;
  }

  return score;
}

export function getSmartTableColumnWidths(header: string[], rows: string[][]) {
  const weights = header.map((label, index) => smartColumnWeight(label, rows.map((row) => row[index] || "")));
  const total = weights.reduce((sum, weight) => sum + weight, 0) || 1;
  return weights.map((weight) => `${Math.max(5, Math.round((weight / total) * 100))}%`);
}

function smartColumnWeight(label: string, values: string[]) {
  const normalized = normalizeHeader(label);
  const samples = values.slice(0, 12).map((value) => value.trim()).filter(Boolean);
  const avgLength = samples.length ? samples.reduce((sum, value) => sum + value.length, 0) / samples.length : label.length;
  const maxLength = samples.reduce((max, value) => Math.max(max, value.length), label.length);

  if (/^(no|nomor|#|id|urut|posisi|position)$/.test(normalized)) return 0.45;
  if (/\b(level|cognitive|kognitif|difficulty|kesulitan|bobot|poin|points|skor|score)\b/.test(normalized) && maxLength <= 16) return 0.75;
  if (/\b(kode|code|kd|cp|fase|kelas|semester|tipe|type|bentuk|status)\b/.test(normalized) && maxLength <= 22) return 0.95;
  if (narrativeHeaderPattern.test(normalized)) return avgLength > 80 ? 3.2 : 2.4;
  if (avgLength <= 4 && maxLength <= 8) return 0.6;
  if (avgLength <= 12 && maxLength <= 20) return 1;
  if (avgLength <= 40) return 1.5;
  return 2.2;
}
