import { describe, expect, it } from "vitest";
import { collectMarkdownTableLines, isMarkdownTableStart, parseMarkdownTableRow } from "./ai-chat-table-utils";

describe("AI chat markdown table parsing", () => {
  const headerLine = "| No | Elemen | Materi | Tujuan Pembelajaran | Indikator Soal | Level |";
  const header = parseMarkdownTableRow(headerLine);

  it("keeps escaped conditional probability pipes inside the same table cell", () => {
    const row = parseMarkdownTableRow(
      "| 46 | Analisis Data dan Peluang | (sama dengan sebelumnya) | Siswa dapat menganalisis peluang bersyarat **dari data kejadian pada suatu percobaan acak menggunakan rumus P(A\\|B)=P(A∩B)/P(B) secara tepat**. | Menganalisis kejadian bersyarat dan menghitung peluangnya berdasarkan data yang diberikan | C4 |",
      header.length,
      header,
    );

    expect(row).toHaveLength(header.length);
    expect(row[3]).toContain("P(A|B)=P(A∩B)/P(B)");
    expect(row[4]).toBe("Menganalisis kejadian bersyarat dan menghitung peluangnya berdasarkan data yang diberikan");
    expect(row[5]).toBe("C4");
  });

  it("repairs unescaped conditional probability pipes without shifting trailing columns", () => {
    const row = parseMarkdownTableRow(
      "| 46 | Analisis Data dan Peluang | (sama dengan sebelumnya) | Siswa dapat menganalisis peluang bersyarat **dari data kejadian pada suatu percobaan acak menggunakan rumus P(A | B)=P(A∩B)/P(B) secara tepat**. | Menganalisis kejadian bersyarat dan menghitung peluangnya berdasarkan data yang diberikan | C4 |",
      header.length,
      header,
    );

    expect(row).toHaveLength(header.length);
    expect(row[3]).toContain("P(A | B)=P(A∩B)/P(B)");
    expect(row[4]).toBe("Menganalisis kejadian bersyarat dan menghitung peluangnya berdasarkan data yang diberikan");
    expect(row[5]).toBe("C4");
  });

  it("keeps loose markdown table rows in the same table block when a row misses trailing pipe", () => {
    const lines = [
      "| No | Elemen | Capaian Pembelajaran (CP) | Tujuan Pembelajaran (TP) – ABCD | Indikator Soal | Level | Bentuk Soal |",
      "| --- | --- | --- | --- | --- | --- | --- |",
      "| 45 | Analisis Data dan Peluang | Menganalisis data bivariat, korelasi, regresi, dan peluang untuk menarik kesimpulan. | Siswa dapat menentukan peluang kejadian majemuk dengan benar. | Menentukan peluang kejadian majemuk | C4 | PG",
      "46 | Analisis Data dan Peluang | Menganalisis data bivariat, korelasi, regresi, dan peluang untuk menarik kesimpulan. | Siswa dapat menganalisis peluang bersyarat **dari data kejadian pada suatu percobaan acak menggunakan rumus P(A\\|B)=P(A∩B)/P(B) secara tepat**. | Menganalisis kejadian bersyarat dan menghitung peluangnya berdasarkan data yang diberikan | C4 | Essay |",
      "Catatan setelah tabel.",
    ];

    const collected = collectMarkdownTableLines(lines, 0);
    expect(collected.endIndex).toBe(3);
    expect(collected.tableLines).toHaveLength(4);

    const collectedHeader = parseMarkdownTableRow(collected.tableLines[0]);
    const rows = collected.tableLines.slice(2).map((line) => parseMarkdownTableRow(line, collectedHeader.length, collectedHeader));

    expect(rows).toHaveLength(2);
    expect(rows[0][0]).toBe("45");
    expect(rows[0][6]).toBe("PG");
    expect(rows[1][0]).toBe("46");
    expect(rows[1][5]).toBe("C4");
    expect(rows[1][6]).toBe("Essay");
  });

  it("recognises a table whose rows are separated by blank lines", () => {
    // deepseek-v4-flash-free emits this shape: every row on its own paragraph
    // with a blank line before and after, instead of tight GFM rows. Without
    // handling it, isMarkdownTableStart never fires and the raw "| a | b |"
    // text is shown to the teacher verbatim.
    const lines = [
      "| Exam | PG | Uraian | Total |",
      "",
      "|------|:--:|:------:|:-----:|",
      "",
      "| Ulangan Eksponen dan Logaritma | 8 | 2 | 10 |",
      "",
      "| Ulangan Barisan dan Deret | 8 | 2 | 10 |",
      "",
      "| TOTAL | 16 | 4 | 20 |",
      "",
      "Catatan setelah tabel.",
    ];

    expect(isMarkdownTableStart(lines, 0)).toBe(true);

    const collected = collectMarkdownTableLines(lines, 0);
    expect(collected.endIndex).toBe(8);
    expect(collected.tableLines).toHaveLength(5);

    const header = parseMarkdownTableRow(collected.tableLines[0]);
    const rows = collected.tableLines.slice(2).map((line) => parseMarkdownTableRow(line, header.length, header));
    expect(rows).toHaveLength(3);
    expect(rows[0]).toEqual(["Ulangan Eksponen dan Logaritma", "8", "2", "10"]);
    expect(rows[2]).toEqual(["TOTAL", "16", "4", "20"]);
  });

  it("does not swallow trailing prose as table rows after a blank line ends the table", () => {
    const lines = [
      "| A | B |",
      "| --- | --- |",
      "| 1 | 2 |",
      "",
      "Ini bukan baris tabel, ini paragraf biasa.",
    ];

    const collected = collectMarkdownTableLines(lines, 0);
    expect(collected.endIndex).toBe(2);
    expect(collected.tableLines).toEqual(["| A | B |", "| --- | --- |", "| 1 | 2 |"]);
  });
});
