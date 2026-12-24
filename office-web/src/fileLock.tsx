// A file locked against changes — by hand, or as its last reviewer approved
// it — where one who edits it has it open to read. A lock says so: at the head
// of a document, among the tools of a workbook or a presentation, where 'View
// only' stands for one who reads (menus/reading.tsx). Pressed, it tells who may
// change the file again and offers to let go of the lock, asked once more; the
// drive answers, and the page opens again to edit the file as it is by then.
// Only who may let go of it has the lock: anyone else who edits the file is
// told that it is locked. Let go of elsewhere — in the drive, by another, by an
// agent —, nothing says any longer that it is locked, and a notice that stays
// offers to edit it: what is read isn't turned over under the reader, and it
// is the drive's newest version that opens.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { isFileLocked } from "@leafen/shared-web/approvalStanding";
import { LockIcon } from "@leafen/shared-web/icons";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { FateFacts } from "./fileFate";
import type { FileChange } from "./filesWire.generated";
import { t, type MessageKey } from "./i18n";
import { saidOf } from "./refusals";
import { answerOf, onPhone, type DriveFacts } from "./wopi";
import { toastFor } from "./motion";
import "./file-lock.css";

const letGoOf = async (fileId: string) => void (await answerOf(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=id`, {
  method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ contentRestrictions: [{ readOnly: false }] } satisfies FileChange),
})));

export type FileMark = { mark: string; kindClass: string };

/**
 * What stands of the file's lock: `banner`, the page's own but for what the
 * lock now says; `lock`, the lock for the head or the tools, null where there
 * is none to let go of; `over`, what it asks and tells over the page; and
 * `heard`, which takes the file as the drive has it at each change of it.
 */
export function useFileLock({ fileId, name, mark, facts, reading, banner, approving }: {
  fileId: string; name: string; mark: FileMark | null;
  /** The file as it was when it was opened. */
  facts: DriveFacts | null;
  reading: boolean; banner: MessageKey | null;
  /** An approval of it is under way, which goes on whether it is locked or not. */
  approving: boolean;
}): { banner: MessageKey | null; lock: (at: "head" | "tools") => ReactNode; over: ReactNode; heard: (file: FateFacts) => void } {
  const [now, setNow] = useState<FateFacts | null>(null);
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const heard = useCallback((file: FateFacts) => setNow(file), []);
  useEffect(() => {
    if (!failed) return;
    const timer = window.setTimeout(() => setFailed(""), toastFor);
    return () => window.clearTimeout(timer);
  }, [failed]);
  const file = now ?? facts;
  // Opened locked, where the drive says how it is: one kept on this device says it as before.
  const opened = reading && banner === "editor.locked" && Boolean(file?.contentRestrictions || now);
  const locked = opened && file !== null && isFileLocked(file);
  const may = locked && file?.capabilities?.canRemoveContentRestriction === true && !onPhone();
  const free = opened && !locked && !now?.trashed && now?.capabilities?.canEdit === true;
  const ask = useCallback(() => setAsking(true), []);
  const locks = useMemo(() => (may ? { head: <Lock approving={approving} at="head" onAsk={ask} />, tools: <Lock approving={approving} at="tools" onAsk={ask} /> }
    : { head: null, tools: null }), [may, approving, ask]);
  const lock = useCallback((at: "head" | "tools") => locks[at], [locks]);
  const go = () => {
    setBusy(true);
    letGoOf(fileId).then(() => window.location.reload(), (error: unknown) => (setBusy(false), setAsking(false), setFailed(saidOf(error))));
  };
  return {
    heard, lock,
    banner: !opened ? banner : locked ? (may ? null : "lock.readOnly") : free && onPhone() ? "editor.onPhone" : null,
    over: (
      <>
        {asking && (may || busy) && (
          <div className="scrim" onMouseDown={(event) => event.target === event.currentTarget && !busy && setAsking(false)}>
            <div className="dialog lock-window" role="alertdialog" aria-modal="true" aria-labelledby="lock-title" onKeyDown={(event) => event.key === "Escape" && !busy && setAsking(false)}>
              <h2 id="lock-title"><LockIcon size={20} />{t("lock.askTitle")}</h2>
              <p>{t("lock.askSaid")}</p>
              <span className="lock-file">{mark && <span className={`kind-mark small ${mark.kindClass}`} aria-hidden>{mark.mark}</span>}<span>{name}</span></span>
              <div className="dialog-buttons">
                <button type="button" className="pill" disabled={busy} onClick={() => setAsking(false)}>{t("home.cancel")}</button>
                <button type="button" className="pill primary" autoFocus disabled={busy} onClick={go}>{t("lock.letGo")}</button>
              </div>
            </div>
          </div>
        )}
        {free && !busy && !onPhone() && (
          <div className="toast mode-toast lock-gone" role="alert">
            {t("lock.gone")}
            <button type="button" onClick={() => window.location.reload()}>{t("presence.editNow")}</button>
          </div>
        )}
        {failed && <div className="toast" role="alert">{failed}</div>}
      </>
    ),
  };
}

/** The lock itself, and under it, pressed, what it says and the way to let go of it. */
function Lock({ approving, at, onAsk }: { approving: boolean; at: "head" | "tools"; onAsk: () => void }) {
  const button = useRef<HTMLButtonElement>(null);
  const card = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<{ start: number; top: number } | null>(null);
  useEffect(() => {
    if (!place) return;
    const away = (event: PointerEvent) => {
      if (!card.current?.contains(event.target as Node) && !button.current?.contains(event.target as Node)) setPlace(null);
    };
    document.addEventListener("pointerdown", away, true);
    return () => document.removeEventListener("pointerdown", away, true);
  }, [place]);
  // Beside its button's start, kept in the window.
  const open = () => {
    const box = button.current!.getBoundingClientRect();
    setPlace(place ? null : { start: Math.max(8, Math.min(sidesOf(box).start, window.innerWidth - 254)), top: box.bottom });
  };
  return (
    <>
      <button ref={button} type="button" className={at === "head" ? "head-lock" : "reading-pill"} aria-haspopup="dialog" aria-expanded={place !== null} aria-label={t("lock.name")} title={t("lock.name")} onClick={open}>
        <LockIcon size={20} />
        {at === "head" ? <span className="tool-under" aria-hidden>▾</span> : t("lock.word")}
      </button>
      {place && (
        <div ref={card} className="reading-card lock-card" role="dialog" aria-labelledby="lock-card-title" style={{ insetInlineStart: place.start, top: place.top }}
          onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), setPlace(null), button.current?.focus())}>
          <h2 id="lock-card-title">{t("lock.title")}</h2>
          <p>{t("lock.said")}</p>
          {approving && <p>{t("lock.approving")}</p>}
          <button type="button" className="pill primary" autoFocus onClick={() => (setPlace(null), onAsk())}>{t("lock.letGoFile")}</button>
        </div>
      )}
    </>
  );
}
