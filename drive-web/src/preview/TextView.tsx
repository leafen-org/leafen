// Text as it is, Markdown as it reads or as it is written, and a table of
// comma- or tab-separated values with the sheet's letters and numbers.
import { useEffect, useRef, useState } from "react";
import { readsFromRight } from "@leafen/shared-web/readingSides";
import { api } from "../api";
import { pictureOfPreview } from "../files/pictures";
import { formatSize } from "../format";
import { t } from "../i18n";
import { TEXT_MOST } from "./kinds";
import { Markdown } from "./markdown";
import { onlySeen, seenText } from "./seen";
import { failureOf, type ViewerProps } from "./viewer";
import { Waiting } from "./Waiting";

/** The most lines written Markdown is numbered by; a longer text is shown with no numbers. */
const NUMBERED_MOST = 10_000;
/** The most rows a table draws; the rest are the download's. */
const ROWS_MOST = 2000;
/** The most columns a table draws, A to ZZ; the rest are the download's, as the rows past ROWS_MOST. */
const COLUMNS_MOST = 702;

export function TextView({ file, zoom, onDrawn, onFailed, as }: ViewerProps & { as: "text" | "markdown" | "written" | "table" }) {
  const [read, setRead] = useState<{ text: string; cut: boolean } | null>(null);
  const tell = useRef({ onDrawn, onFailed });
  tell.current = { onDrawn, onFailed };
  useEffect(() => {
    let live = true;
    setRead(null);
    (onlySeen(file) ? seenText(file) : api.contentText(file.id, TEXT_MOST)).then(
      (found) => live && (setRead(found), pictureOfPreview(file, { text: found.text })),
      (error: unknown) => live && tell.current.onFailed(failureOf(error)),
    );
    return () => {
      live = false;
    };
  }, [file.id, file.headRevisionId]);
  useEffect(() => {
    if (read) tell.current.onDrawn();
  }, [read, zoom, as]);
  if (!read) return <Waiting />;
  const size = { fontSize: `${zoom}%` };
  const note = read.cut && <p className="pv-cut">{t("preview.textCut", { size: formatSize(TEXT_MOST) })}</p>;
  if (as === "table") return <Table text={read.text} tabs={file.mimeType.startsWith("text/tab")} zoom={zoom} note={note} />;
  // The band of a written text's numbers is as wide as the last of them.
  const sized = as === "written" ? { ...size, "--digits": String(read.text.split("\n").length).length } : size;
  return (
    <div className={`pv-paper ${as === "markdown" ? "pv-markdown" : as === "written" ? "pv-markdown pv-written" : "pv-text"}`}>
      {note}
      <div data-text="" style={sized} dir={as === "markdown" ? ownWay() : undefined}>
        {as === "markdown" ? <Markdown text={read.text} /> : as === "written" ? <Numbered text={read.text} /> : read.text}
      </div>
    </div>
  );
}

// A document reads its own way under a screen read from the right: an English one, or a table begun in English, from the left.
const ownWay = () => (readsFromRight() ? "auto" : undefined);

/** A text as it is written, its lines numbered. The numbers are the page's, not the text's: what is picked, found and commented on is the text alone. */
function Numbered({ text }: { text: string }) {
  const lines = text.split("\n");
  if (lines.length > NUMBERED_MOST) return <>{text}</>;
  return (
    <>
      {lines.map((line, at) => (
        <span key={at} className="pv-line" data-line={at + 1}>{at < lines.length - 1 ? `${line}\n` : line}</span>
      ))}
    </>
  );
}

/** A table's cells, as RFC 4180 writes them. */
export function cellsOf(text: string, separator: string, most: number): { rows: string[][]; cut: boolean } {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = "";
  let quoted = false;
  const body = text.replace(/^﻿/, "");
  for (let at = 0; at < body.length; at++) {
    const letter = body[at];
    if (quoted) {
      if (letter !== '"') cell += letter;
      else if (body[at + 1] === '"') (cell += '"'), at++;
      else quoted = false;
    } else if (letter === '"' && cell === "") quoted = true;
    else if (letter === separator) (row.push(cell), (cell = ""));
    else if (letter === "\n" || letter === "\r") {
      if (letter === "\r" && body[at + 1] === "\n") at++;
      rows.push([...row, cell]);
      row = [];
      cell = "";
      if (rows.length >= most) return { rows, cut: at + 1 < body.length };
    } else cell += letter;
  }
  if (cell || row.length) rows.push([...row, cell]);
  return { rows, cut: false };
}

/** A column's letters: A … Z, AA …. */
function letters(index: number): string {
  let name = "";
  for (let left = index + 1; left > 0; left = Math.floor((left - 1) / 26)) name = String.fromCharCode(65 + ((left - 1) % 26)) + name;
  return name;
}

function Table({ text, tabs, zoom, note }: { text: string; tabs: boolean; zoom: number; note: React.ReactNode }) {
  const { rows, cut } = cellsOf(text, tabs ? "\t" : ",", ROWS_MOST);
  const widest = rows.reduce((most, row) => Math.max(most, row.length), 1);
  const across = Math.min(widest, COLUMNS_MOST);
  return (
    <div className="pv-table-wrap">
      {note || (cut && <p className="pv-cut">{t("preview.rowsCut", { count: ROWS_MOST })}</p>)}
      {widest > COLUMNS_MOST && <p className="pv-cut">{t("preview.columnsCut", { count: COLUMNS_MOST })}</p>}
      <table className="pv-table" dir={ownWay()} style={{ zoom: zoom / 100 }}>
        <thead>
          <tr>
            <th aria-hidden />
            {Array.from({ length: across }, (_, index) => (
              <th key={index} scope="col">
                {letters(index)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody data-text="">
          {rows.map((row, index) => (
            <tr key={index}>
              <th scope="row">{index + 1}</th>
              {Array.from({ length: across }, (_, at) => {
                const value = row[at] ?? "";
                return (
                  <td key={at} className={value.trim() !== "" && Number.isFinite(Number(value)) ? "number" : undefined}>
                    {value}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
