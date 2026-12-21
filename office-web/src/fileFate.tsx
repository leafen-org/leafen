// What becomes of an open file elsewhere while an editor has it, told as the
// original's editor tells it within seconds — in the editors of every kind,
// the Hangul one too. The editor hears the drive's changes the way the drive's
// lists do (shared-web driveChanges.ts), looks at the file again as a save of
// it is refused, and once as it opens (from a list read before it went):
// - Put in the trash: a window over the file, which no one edits from there —
//   its owner may take it out of the trash, and anyone else may make a copy
//   to keep it. What was typed before it went is saved in it, as the
//   original's file has all that was typed until then; taken out, the window
//   goes and the person goes on.
// - Renamed: the head shows its new name.
// - Out of the person's reach — no longer theirs to change, or to see, or
//   deleted for good: a band over the head and a window saying their access
//   changed. The file is let go of, and what they changed here and the drive
//   couldn't take is kept in a copy in their My Drive, which the window names
//   and opens, as Leafen keeps changes the file can no longer take — on this
//   device till the copy is made (unsentCopies.ts), and as a download too
//   where the copy waits or this device can't keep it.
// - Its pages wanted for its readers, who may see it and not take it — barred
//   from that on another screen or by an agent, or one of them waiting for
//   them: the editor makes them (`pagesWanted`, pages.ts), as it does as it
//   opens, within moments rather than once the file is next opened.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { followDriveChanges, someLeft } from "@leafen/shared-web/driveChanges";
import { FolderIcon, InfoIcon } from "@leafen/shared-web/icons";
import { fileNameInLine, shownFileName } from "@leafen/shared-web/fileNames";
import type { Leaving } from "./AccountMenu";
import { copyVersion, driveGet, folderOf, trash } from "./api";
import { copyName } from "./copyName";
import { download } from "./download";
import { DriveDialog, type Folder } from "./DriveDialog";
import { forgetEntered } from "./enteredCells";
import { holdKeys } from "./holdKeys";
import { t } from "./i18n";
import { editorAddress, homeAddress, homeOf, kindInfo } from "./kinds";
import { letGoHere, sendLeftSaves } from "./leftSaves";
import { Refusal, saidOf } from "./refusals";
import type { SaveState } from "./saves";
import { TRASH_GUIDE } from "./trashGuide";
import { keepInCopy, sendKeptCopies, type Copied } from "./unsentCopies";
import { signedInAs } from "./whose";
import type { DriveFacts } from "./wopi";
import "./copy.css";

type Facts = { name?: string; trashed?: boolean; capabilities?: { canEdit?: boolean; canUntrash?: boolean }; leafenPagesWanted?: boolean };
type Fate = { kind: "here" } | { kind: "trashed"; mine: boolean } | { kind: "lost" };
type Kept = Copied | "nothing" | "waits" | "lost" | null;

const FIELDS = "name,trashed,capabilities(canEdit,canUntrash),leafenPagesWanted";
const pause = (ms: number) => new Promise((done) => window.setTimeout(done, ms));
/** The files put in the trash from their own page's File menu, which tells it in its own window (useFilePage.tsx), as the original's. */
export const trashedHere = new Set<string>();

/**
 * Follows the open file for an editor's page and answers what the page draws
 * of it: nothing while it is as it was. `unsent` is what the last save that
 * failed had; `leaving` saves what is unsaved and lets the file go.
 */
export function useFileFate({ user, fileId, name, facts, phase, released, state, unsent, leaving, onNamed, pagesWanted }: {
  /** Whose the editor is: what it couldn't save goes in a copy of theirs. */
  user: string;
  fileId: string;
  name: string;
  facts: DriveFacts | null;
  phase: string;
  released: boolean;
  state: SaveState;
  unsent: { bytes: Uint8Array; name: string } | null;
  leaving: () => Leaving | null;
  onNamed: (name: string) => void;
  /** Has the file's pages made, as the drive says they are wanted of the person. */
  pagesWanted: { readonly current: () => void };
}): ReactNode {
  const [fate, setFate] = useState<Fate>({ kind: "here" });
  const [kept, setKept] = useState<Kept>(null);
  // Copies a page that went before it made them are made now, and saves pages left on the way sent (but this file's, its opening's).
  useEffect(() => sendKeptCopies(user), [user]);
  const opening = useRef(fileId).current;
  useEffect(() => sendLeftSaves(user, opening), [user, opening]);
  const shown = phase === "editing" || phase === "reading";
  const now = useRef({ name, editing: phase === "editing" && !released, onNamed, pagesWanted, unsent });
  now.current = { name, editing: phase === "editing" && !released, onNamed, pagesWanted, unsent };
  // The file as the drive has it now, null where the person can't reach it; one out of reach stays so.
  const judge = useCallback((file: Facts | null) => {
    // Its name as it shows (shownFileName): the fields asked of it here carry no MIME type for its answer to be read so.
    const named = shownFileName(file?.name ?? "");
    if (named && named !== now.current.name) now.current.onNamed(named);
    setFate((was): Fate => {
      if (was.kind === "lost" || !file || (file.capabilities?.canEdit === false && now.current.editing && !file.trashed)) return { kind: "lost" };
      if (file.trashed) return was.kind === "trashed" ? was : { kind: "trashed", mine: file.capabilities?.canUntrash === true };
      return was.kind === "here" ? was : { kind: "here" };
    });
  }, []);
  const look = useCallback(async () => {
    // Asked as another account signed in here since, the drive says what is there for them (whose.ts).
    if (!signedInAs(user)) return;
    try {
      judge(await driveGet<Facts>(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=${FIELDS}`));
    } catch (error) {
      // Only the drive's own word that it isn't there for them: a network away says nothing of the file.
      if (!signedInAs(user)) return;
      if (error instanceof Refusal && (error.status === 404 || error.status === 403)) judge(null);
    }
  }, [fileId, judge, user]);
  useEffect(() => {
    if (!shown) return;
    // Read again though its facts were read as it began to open: what became of it while its editor came is in no change
    // heard from here on, as the list is followed from where it is now.
    void look();
    return followDriveChanges<Facts>(driveGet, FIELDS, (changes) => {
      const last = changes.filter((one) => one.fileId === fileId).at(-1);
      if (last?.file?.leafenPagesWanted) now.current.pagesWanted.current();
      // Something else gone from the person's reach may be a folder or a shared drive the file was in.
      if (last && signedInAs(user)) void (last.removed || !last.file ? look() : judge(last.file));
      else if (someLeft(changes)) void look();
    });
  }, [shown, fileId, look, judge, user]);
  // A save refused may be the file gone from under the editor.
  useEffect(() => void (state === "failed" && shown && look()), [state, shown, look]);
  // In the trash, the file is no one's to edit from here: what was typed before is saved, and the keys stay off it.
  useEffect(() => {
    if (fate.kind !== "trashed") return;
    void leaving()?.settle();
    return holdKeys();
  }, [fate.kind, leaving]);
  // Out of reach: the file let go, and what it couldn't take kept in a copy of the person's own.
  useEffect(() => {
    if (fate.kind !== "lost") return;
    let live = true;
    void (async () => {
      const at = leaving();
      const all = at ? await at.finish() : true;
      await at?.letGo();
      if (all) return void (live && setKept("nothing"));
      // The save that failed leaves what it had a moment after it does.
      for (let wait = 0; wait < 20 && !now.current.unsent; wait++) await pause(50);
      const left = now.current.unsent;
      const copy = left ? await keepInCopy(user, fileId, left.bytes, left.name, facts?.mimeType ?? "") : "lost";
      // A workbook's cells kept here till a save had them are in the copy now, or waiting with it.
      if (copy !== "lost") await Promise.all([forgetEntered(user, fileId), letGoHere(user, fileId)]);
      if (live) setKept(copy);
    })();
    const free = holdKeys();
    return () => {
      live = false;
      free();
    };
  }, [fate.kind, leaving, facts?.mimeType, user, fileId]);
  const home = facts ? homeOf(facts.mimeType) : null;
  if (fate.kind === "trashed" && fate.mine && trashedHere.has(fileId)) return null;
  if (fate.kind === "trashed") return fate.mine
    ? <InTrash name={name} home={home} onTakeOut={() => void trash(fileId, false).then(() => setFate({ kind: "here" }), () => undefined)} />
    : <InOwnersTrash fileId={fileId} name={name} home={home} mayShare={facts?.capabilities?.canShare === true} settle={() => leaving()?.finish() ?? Promise.resolve(true)} />;
  if (fate.kind === "lost") return <AccessChanged kept={kept} home={home} unsent={unsent} />;
  return null;
}

const reload = () => window.location.reload();

/** The person's own file, put in the trash in another tab or by an agent. */
function InTrash({ name, home, onTakeOut }: { name: string; home: ReturnType<typeof homeOf>; onTakeOut: () => void }) {
  return (
    <div className="scrim">
      <div className="dialog" role="alertdialog" aria-modal="true" aria-labelledby="fate-title">
        <h2 id="fate-title">{t("fate.inTrash")}</h2>
        <div className="fate-words">
          <p>{t("fate.inTrashSaid", { name })}</p>
          <p>{t("fate.takeOutToOpen")} <a href={TRASH_GUIDE} target="_blank" rel="noreferrer noopener">{t("fate.learnMore")}</a></p>
        </div>
        <div className="dialog-buttons">
          {home && <a className="pill text" href={homeAddress(home)}>{t("menu.toKindHome", { kind: t(kindInfo[home].title) })}</a>}
          <button type="button" className="pill primary" autoFocus onClick={onTakeOut}>{t("menu.takeOut")}</button>
        </div>
      </div>
    </div>
  );
}

/** Someone else's file the person edits, put in its owner's trash: a copy keeps it, as the original's window offers. */
function InOwnersTrash({ fileId, name, home, mayShare, settle }: {
  fileId: string; name: string; home: ReturnType<typeof homeOf>; mayShare: boolean; settle: () => Promise<boolean>;
}) {
  const [folder, setFolder] = useState<Folder | null>(null);
  const [picking, setPicking] = useState(false);
  const [same, setSame] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const picked = useCallback(() => setPicking(false), []);
  useEffect(() => void folderOf(undefined).then((found) => setFolder((chosen) => chosen ?? found), () => undefined), []);
  const make = async () => {
    if (!folder || busy) return;
    setBusy(true);
    try {
      await settle();
      const made = await copyVersion(fileId, null, copyName(name), folder.id, same && mayShare, true);
      const kind = homeOf(made.mimeType);
      window.location.assign(kind ? editorAddress(kind, made.id) : `/drive/file/d/${encodeURIComponent(made.id)}/view`);
    } catch (error) {
      setFailed(t("home.failed", { message: saidOf(error) }));
      setBusy(false);
    }
  };
  return (
    <div className="scrim">
      <div className="dialog copy-window" role="alertdialog" aria-modal="true" aria-labelledby="fate-title" tabIndex={-1} autoFocus>
        <h2 id="fate-title">{t("fate.ownersTrash")}</h2>
        <p>{t("fate.ownersTrashSaid")}</p>
        <p className="field-note">{t(home === "document" ? "copy.commentsAndSuggestions" : "copy.comments")}</p>
        <div className="field">
          <span>{t("versions.folder")}</span>
          <button type="button" className="pill folder-chip" onClick={() => setPicking(true)}>
            <FolderIcon size={18} />
            {folder?.name ?? t("app.loading")}
          </button>
        </div>
        {mayShare && (
          <label className="check-line">
            <input type="checkbox" checked={same} onChange={(event) => setSame(event.target.checked)} />
            {t("versions.samePeople")}
          </label>
        )}
        {failed && <p role="alert">{failed}</p>}
        <div className="dialog-buttons">
          {home && <a className="pill" href={homeAddress(home)}>{t("menu.toHome")}</a>}
          <button type="button" className="pill primary" disabled={busy || !folder} onClick={() => void make()}>{t("versions.makeCopy")}</button>
        </div>
      </div>
      {picking && <DriveDialog fileId={fileId} which="folder" onClose={picked} onFolder={setFolder} />}
    </div>
  );
}

/** The person can no longer change the file, or reach it: the original's band and window, and where what wasn't saved went. */
function AccessChanged({ kept, home, unsent }: { kept: Kept; home: ReturnType<typeof homeOf>; unsent: { bytes: Uint8Array; name: string } | null }) {
  const copy = kept && typeof kept === "object" ? kept : null;
  return (
    <>
      <div className="office-banner fate-band" role="alert">
        <InfoIcon size={20} />
        <span>{t("fate.accessChanged")}</span>
        <button type="button" className="pill" onClick={reload}>{t("fate.reload")}</button>
      </div>
      <div className="scrim">
        <div className="dialog" role="alertdialog" aria-modal="true" aria-labelledby="fate-title" tabIndex={-1} autoFocus>
          <h2 id="fate-title">{t("fate.expired")}</h2>
          <p>{t("fate.expiredSaid")}</p>
          {copy && <p>{t("fate.keptInCopy", { name: fileNameInLine(copy.name) })}</p>}
          {kept === "waits" && <p>{t("fate.keptHere")}</p>}
          {kept === "lost" && <p>{t("fate.notKept")}</p>}
          <div className="dialog-buttons">
            {copy && <a className="pill" href={editorAddress(home ?? "document", copy.id)}>{t("fate.openCopy")}</a>}
            {(kept === "waits" || kept === "lost") && unsent && <button type="button" className="pill" onClick={() => download(unsent.bytes, unsent.name)}>{t("menu.download")}</button>}
            <button type="button" className="pill primary" onClick={reload}>{t("fate.reload")}</button>
          </div>
        </div>
      </div>
    </>
  );
}
