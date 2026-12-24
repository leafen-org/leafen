// What an archive holds: its folders to go into and its files, with each one's
// date and size; a file's name to copy.
import { useEffect, useMemo, useRef, useState } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { formatFull, formatSize, kindOf } from "../format";
import { t } from "../i18n";
import { KindIcon, Icon } from "../icons";
import { Menu } from "../Menu";
import { useDrive } from "../state";
import { failureOf, type ViewerProps } from "./viewer";
import { Waiting } from "./Waiting";
import { previewApi, type ArchiveEntry } from "./previewApi";

type Row = { name: string; folder: boolean; size?: string; modifiedTime?: string };

/** A folder of the archive: the folders in it, made or only named by what is under them, then its files. */
function rowsIn(entries: ArchiveEntry[], folder: string): Row[] {
  const found = new Map<string, Row>();
  for (const entry of entries) {
    if (!entry.path.startsWith(folder) || entry.path === folder) continue;
    const inner = entry.path.slice(folder.length);
    const slash = inner.indexOf("/");
    const name = slash < 0 ? inner : inner.slice(0, slash);
    const inside = slash >= 0 || entry.folder;
    const key = `${inside ? "/" : ""}${name}`;
    if (inside) {
      if (!found.has(key) || (slash < 0 && entry.modifiedTime)) found.set(key, { name, folder: true, modifiedTime: slash < 0 ? entry.modifiedTime : found.get(key)?.modifiedTime });
    } else found.set(key, { name, folder: false, size: entry.size, modifiedTime: entry.modifiedTime });
  }
  const order = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
  return [...found.values()].sort((a, b) => Number(b.folder) - Number(a.folder) || order.compare(a.name, b.name));
}

/** A kind by a name alone, as an archive says no more of its files. */
function kindByName(name: string) {
  const ending = name.slice(name.lastIndexOf(".") + 1).toLowerCase();
  const types: Record<string, string> = {
    png: "image/", jpg: "image/", jpeg: "image/", gif: "image/", webp: "image/", svg: "image/", heic: "image/", bmp: "image/", pdf: "application/pdf",
    mp4: "video/", mov: "video/", webm: "video/", avi: "video/", mkv: "video/", mp3: "audio/", wav: "audio/", m4a: "audio/", flac: "audio/", ogg: "audio/",
    doc: "application/msword", docx: "wordprocessingml", xls: "application/vnd.ms-excel", xlsx: "spreadsheetml", csv: "text/csv", ppt: "application/vnd.ms-powerpoint", pptx: "presentationml",
    hwp: "application/x-hwp", hwpx: "application/hwp+zip", zip: "application/zip", "7z": "application/x-7z", rar: "application/x-rar", tar: "application/x-tar", gz: "application/gzip",
    txt: "text/plain", md: "text/markdown", json: "application/json", xml: "application/xml", html: "text/html", css: "text/css", js: "text/javascript", ts: "text/plain", py: "text/plain", go: "text/plain",
  };
  return kindOf(types[ending] ?? "");
}

export function ArchiveView({ file, onDrawn, onFailed }: ViewerProps) {
  const { notify } = useDrive();
  const [listed, setListed] = useState<{ entries: ArchiveEntry[]; incomplete: boolean } | null>(null);
  const [folder, setFolder] = useState("");
  const [menu, setMenu] = useState<{ name: string; x: number; y: number } | null>(null);
  const tell = useRef({ onDrawn, onFailed });
  tell.current = { onDrawn, onFailed };
  useEffect(() => {
    let live = true;
    setListed(null);
    setFolder("");
    previewApi.archiveContents(file.id).then(
      (found) => live && (setListed(found), tell.current.onDrawn()),
      // Another kind of archive (7z, RAR) is only downloaded.
      (error: unknown) => live && tell.current.onFailed((error as { reason?: string }).reason === "badRequest" ? undefined : failureOf(error)),
    );
    return () => {
      live = false;
    };
  }, [file.id, file.headRevisionId]);
  const rows = useMemo(() => rowsIn(listed?.entries ?? [], folder), [listed, folder]);
  if (!listed) return <Waiting />;
  const title = folder ? folder.slice(0, -1).split("/").pop() : file.name;
  return (
    <section className="pv-archive" aria-label={title}>
      <header>
        {folder && (
          <button className="icon-button small" aria-label={t("preview.archiveUp")} onClick={() => setFolder(folder.slice(0, folder.slice(0, -1).lastIndexOf("/") + 1))}>
            <Icon name="left" size={18} />
          </button>
        )}
        <h2 title={title}>{title}</h2>
        <span>{t("preview.archiveCount", { count: rows.length })}</span>
      </header>
      {listed.incomplete && <p className="pv-archive-note">{t("preview.archiveCut")}</p>}
      <table>
        <thead>
          <tr>
            <th scope="col">{t("column.name")}</th>
            <th scope="col">{t("preview.archiveModified")}</th>
            <th scope="col">{t("column.size")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={`${row.folder}${row.name}`}
              tabIndex={0}
              onClick={(event) => (row.folder ? setFolder(`${folder}${row.name}/`) : setMenu({ name: row.name, x: event.clientX, y: event.clientY }))}
              onKeyDown={(event) => {
                if (event.key !== "Enter") return;
                const box = event.currentTarget.getBoundingClientRect();
                if (row.folder) setFolder(`${folder}${row.name}/`);
                else setMenu({ name: row.name, x: fromStart(sidesOf(box).start + 40), y: box.bottom });
              }}
            >
              <td>
                <KindIcon kind={row.folder ? "folder" : kindByName(row.name)} size={16} /> <span title={row.name}>{row.name}</span>
              </td>
              <td>{row.modifiedTime ? formatFull(row.modifiedTime) : "-"}</td>
              <td>{row.size === undefined ? "-" : formatSize(row.size)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {menu && (
        <Menu
          items={[{ label: t("preview.copyFileName"), icon: "copy", onSelect: () => void copyText(menu.name).then((copied) => copied && notify(t("preview.fileNameCopied"))) }]}
          x={menu.x}
          y={menu.y}
          onClose={() => setMenu(null)}
        />
      )}
    </section>
  );
}
