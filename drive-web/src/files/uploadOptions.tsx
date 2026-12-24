// What an upload finds already where it goes. A file or a folder with a
// name an item there has waits for a question — take its place as a new
// version, or keep both — while the rest go up at once.
import { fileNameInLine, shownFileName } from "@leafen/shared-web/fileNames";
import { useState } from "react";
import { api, FOLDER, quoted, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { useDrive } from "../state";

/** How long a query of names gets, in letters, before the next one takes the rest. */
const QUERY_LETTERS = 3000;

/**
 * The items in a folder with any of these names, by the name asked: the last
 * changed of those alike. Each is asked as the drive keeps a name
 * (shownFileName): a name from the person's computer may hold what no kept
 * name has — a zero-width space, a direction mark, a space at its end — and
 * the item it meets is the one it would stand beside.
 */
export async function itemsNamed(names: string[], parent: string): Promise<Map<string, DriveFile>> {
  const kept = new Map(names.map((name) => [name, shownFileName(name)]));
  const found = new Map<string, DriveFile>();
  const wanted = [...new Set(kept.values())];
  while (wanted.length) {
    const terms: string[] = [];
    let letters = 0;
    while (wanted.length && terms.length < 100 && letters < QUERY_LETTERS) {
      const term = `name = ${quoted(wanted.shift() ?? "")}`;
      terms.push(term);
      letters += term.length;
    }
    let token: string | undefined;
    do {
      const page = await api.list(`${quoted(parent)} in parents and trashed = false and (${terms.join(" or ")})`, "modifiedTime desc", token);
      for (const file of page.files) if (!found.has(file.name)) found.set(file.name, file);
      token = page.nextPageToken;
    } while (token);
  }
  return new Map([...kept].flatMap(([name, as]): [string, DriveFile][] => {
    const item = found.get(as);
    return item ? [[name, item]] : [];
  }));
}

/**
 * The names with the first free number each, by the name asked: "plan.docx"
 * is "plan (1).docx" beside one there, numbered as the drive keeps the name
 * (shownFileName).
 */
export async function freeNames(names: string[], parent: string, folders: boolean): Promise<Map<string, string>> {
  const free = new Map<string, string>();
  const given = new Set<string>();
  for (let number = 1, left = [...new Set(names)]; left.length; number++) {
    const numbered = (asked: string) => {
      const name = shownFileName(asked);
      const dot = folders ? -1 : name.lastIndexOf(".");
      return dot > 0 ? `${name.slice(0, dot)} (${number})${name.slice(dot)}` : `${name} (${number})`;
    };
    const taken = await itemsNamed(left.map(numbered), parent);
    left = left.filter((name) => {
      const candidate = numbered(name);
      if (taken.has(candidate) || given.has(candidate)) return true;
      given.add(candidate);
      free.set(name, candidate);
      return false;
    });
  }
  return free;
}

/** Whether an upload may take this item's place: a file it may change, or a folder it may add to. */
export function replaceable(item: DriveFile, folder: boolean): boolean {
  if (folder) return item.mimeType === FOLDER && item.capabilities?.canAddChildren !== false;
  return item.mimeType !== FOLDER && item.capabilities?.canModifyContent !== false;
}

/** The upload options: once for all the names an upload met; closed otherwise than by its upload, the answer is null. */
export function UploadOptions({ one, onAnswer }: { one?: { name: string; folder: boolean }; onAnswer: (replace: boolean | null) => void }) {
  const { closeDialog } = useDrive();
  const [replace, setReplace] = useState(true);
  const cancel = () => (closeDialog(), onAnswer(null));
  const choice = (value: boolean, label: string) => (
    <label className="radio-row">
      <input type="radio" name="upload-option" checked={replace === value} autoFocus={value} onChange={() => setReplace(value)} />
      {label}
    </label>
  );
  return (
    <Dialog
      title={t("uploadOptions.title")}
      wide="options"
      onClose={cancel}
      actions={
        <>
          <button className="text-button" onClick={cancel}>
            {t("dialog.cancel")}
          </button>
          <button className="pill-button primary" onClick={() => (closeDialog(), onAnswer(replace))}>
            {t("uploadOptions.upload")}
          </button>
        </>
      }
    >
      <p className="upload-options-said">{one ? t(one.folder ? "uploadOptions.oneFolder" : "uploadOptions.one", { name: fileNameInLine(one.name) }) : t("uploadOptions.several")}</p>
      <div role="radiogroup" aria-label={t("uploadOptions.title")}>
        {choice(true, t(!one ? "uploadOptions.replaceItems" : one.folder ? "uploadOptions.replaceFolder" : "uploadOptions.replaceFile"))}
        {choice(false, t(!one ? "uploadOptions.keepItems" : one.folder ? "uploadOptions.keepFolders" : "uploadOptions.keepBoth"))}
      </div>
    </Dialog>
  );
}
