// The reader's own sections of files in the Files tab: made, named and filled
// from a file's menu ("섹션에 추가 ›") or a canvas's and a list's ☆, beside
// Starred; kept as one of their preferences (file_sections), so every device of
// theirs has them. A file is in one section of theirs at most, and in Starred
// or not.
import { useState, type ReactNode } from "react";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import { sayDone } from "./act";
import { EmojiFace } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import { MoveLines, StarButton, type MovePlaces } from "./HeaderMenus";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { setListed, setMyPref, useMyPref } from "./myPrefs";
import { SectionNameDialog } from "./Sections";
import { useNamedFiles, type StarredFile } from "./useStarredFiles";
import type { Words } from "./words";

export type FileSection = { id: string; name: string; emoji: string; files: string[] };

/** The sections as the preference keeps them; what it can't read is none. */
export function fileSectionsOf(kept: string): FileSection[] {
  if (!kept) return [];
  try {
    const all = JSON.parse(kept) as FileSection[];
    return Array.isArray(all) ? all.filter((one) => one && typeof one.id === "string" && Array.isArray(one.files)) : [];
  } catch {
    return [];
  }
}

const keep = (sections: FileSection[]) => void setMyPref("file_sections", sections.length > 0 ? JSON.stringify(sections) : "");

export function useFileSections() {
  const sections = fileSectionsOf(useMyPref("file_sections"));
  const without = (file: string) => sections.map((one) => ({ ...one, files: one.files.filter((other) => other !== file) }));
  return {
    sections,
    /** Puts a file in a section, out of the one it was in; null for none. */
    move: (file: string, section: string | null) => keep(without(file).map((one) => (one.id === section ? { ...one, files: [...one.files, file] } : one))),
    /** Makes a section, the files given in it (out of those they were in). */
    make: (name: string, emoji: string, files: string[] = []) =>
      keep([...sections.map((one) => ({ ...one, files: one.files.filter((other) => !files.includes(other)) })),
        { id: randomUUID().replaceAll("-", "").slice(0, 12), name, emoji, files }]),
    /** Puts files in a section together, out of those they were in; null for none. */
    place: (files: string[], section: string | null) =>
      keep(sections.map((one) => ({ ...one, files: [...one.files.filter((other) => !files.includes(other)), ...(one.id === section ? files : [])] }))),
    rename: (section: string, name: string, emoji: string) => keep(sections.map((one) => (one.id === section ? { ...one, name, emoji } : one))),
    drop: (section: string) => keep(sections.filter((one) => one.id !== section)),
  };
}

/** What a file's "다음으로 이동..." lists: Starred, the reader's sections and
 * making one. Put in Starred, it is said with a way to undo it; taken out, nothing is said. */
function useFilePlaces(t: Words, file: string, name: string) {
  const starred = useMyPref("starred_files").split(",").includes(file);
  const { sections, move } = useFileSections();
  const places: MovePlaces = {
    places: sections.map(({ id, name, emoji, files }) => ({ id, name, emoji, here: files.includes(file) })),
    onMove: (section) => move(file, section),
    onNewSection: () => broadcast({ type: "new_file_section", file }),
  };
  const onStar = (on: boolean) =>
    void setListed("starred_files", file, on).then((went) => went && on && sayDone(t("fileStarredToast", { name: fileNameInLine(name) }), () => void setListed("starred_files", file, false)));
  return { t, starred, onStar, move: places, starredWord: t("filesStarred"), newWord: t("fileSectionNew") };
}

/** Those lines in a file's own menu. */
export function FileSectionLines({ t, file, name, onDone }: { t: Words; file: string; name: string; onDone: () => void }) {
  return <MoveLines {...useFilePlaces(t, file, name)} onDone={onDone} />;
}

/** A canvas's or a list's ☆ ("파일 이동"), in its head and at the foot of its details. */
export function FileStar({ t, file, name }: { t: Words; file: string; name: string }) {
  return <StarButton {...useFilePlaces(t, file, name)} named={t("fileMove")} />;
}

/** The window a new section is named in, wherever it was asked for; renaming
 * one is the same window. */
export function useFileSectionWindow(t: Words): ReactNode {
  const [open, setOpen] = useState<{ files?: string[]; section?: FileSection } | null>(null);
  const { make, rename } = useFileSections();
  useLive((event) => {
    // A file's menu names one; the bulk management several.
    if (event.type === "new_file_section") setOpen({ files: typeof event.file === "string" ? [event.file] : Array.isArray(event.files) ? (event.files as string[]) : [] });
    if (event.type === "rename_file_section") setOpen({ section: event.section as FileSection });
  });
  if (!open) return null;
  const { section, files } = open;
  return (
    <SectionNameDialog
      t={t}
      plain
      suggested={section && { name: section.name, emoji: section.emoji }}
      onClose={() => setOpen(null)}
      onDone={(name, emoji) => {
        setOpen(null);
        if (section) rename(section.id, name, emoji);
        else make(name, emoji, files);
      }}
    />
  );
}

/** A section in the Files tab: its name with renaming and deleting it, and
 * its files, each drawn by the list it stands in. */
export function FileSectionRows(o: { t: Words; section: FileSection; on: boolean; onDrop: () => void; row: (file: StarredFile) => ReactNode }) {
  const { t, section } = o;
  const files = useNamedFiles(o.on, section.files);
  const [open, setOpen] = useState(false);
  return (
    <>
      <h2 className="m-files-section">
        {section.emoji ? <EmojiFace name={section.emoji} /> : <I.Folder size={16} />}
        <span>{section.name}</span>
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("sectionMenuOf", { section: section.name })} title={t("sectionMenuOf", { section: section.name })} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={14} /></button>
          {open && (
            <>
              <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
              <div className="m-menu" role="menu">
                <button type="button" role="menuitem" onClick={() => (setOpen(false), broadcast({ type: "rename_file_section", section }))}><span>{t("sectionRenameTitle")}</span></button>
                <button type="button" role="menuitem" className="m-menu-danger" onClick={() => (setOpen(false), o.onDrop())}><span>{t("sectionDelete")}</span></button>
              </div>
            </>
          )}
        </span>
      </h2>
      {files.files.map(o.row)}
      {files.failed && <ReadFailed t={t} why={files.failed.why} words={t("filesNotRead")} onRetry={files.failed.again} />}
    </>
  );
}
