// What an editor's head says of the file being kept: a cloud once the drive has everything, its
// words beside it while a change is on its way and a moment after, and for as long as something
// isn't in the drive. Pressed, it says so in full, and whether this device has the file to open
// without a connection — or, at a plain http address, that no browser keeps files there.
import { useEffect, useRef, useState } from "react";
import { OfflineIcon, OnDeviceIcon, RefreshIcon, WarningIcon } from "@leafen/shared-web/icons";
import { ask, isAsked, isHere, onlyReadHere, readOffline, useOffline } from "@leafen/shared-web/offlineMarks";
import { t, type MessageKey } from "./i18n";
import { SavedIcon } from "./menus/icons";
import { ownPlaceLink } from "@leafen/shared-web/ownPlaces";
import { sidesOf } from "@leafen/shared-web/readingSides";
import type { SaveFailure } from "./saveFailure";
import type { SaveState } from "./saves";

/** `away`: what is saved is on this device, the drive not reached (offline.ts). `readOnly`: nothing here is kept, the page only reads. */
export type FileState = SaveState | "away" | "readOnly";

const words: Record<FileState, MessageKey> = {
  saved: "editor.saved", saving: "editor.saving", unsaved: "editor.unsaved", failed: "editor.saveFailed", away: "offline.saved", readOnly: "editor.readOnly",
};
const marks = { saved: SavedIcon, saving: RefreshIcon, unsaved: WarningIcon, failed: WarningIcon, away: OfflineIcon };
/** How long "Saved to Drive" stands before the cloud is alone. */
const stands = 3_000;

export function FileStatus({ fileId, state, failing = null, owner, keeps, edits }: {
  fileId: string;
  state: FileState;
  /** Why what was changed isn't saved, where that isn't the connection (saveFailure.ts). */
  failing?: SaveFailure | null;
  /** Whose device it is. */
  owner: string;
  /** The file may be kept on this device. */
  keeps: boolean;
  /** The person may change the file, not only read it. */
  edits: boolean;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const [at, setAt] = useState<DOMRect | null>(null);
  // The file opens with the cloud alone; a change saved is said a moment.
  const [rested, setRested] = useState(true);
  const before = useRef(state);
  useEffect(() => {
    if (state === before.current) return;
    before.current = state;
    setRested(false);
    if (state !== "saved") return;
    const timer = window.setTimeout(() => setRested(true), stands);
    return () => window.clearTimeout(timer);
  }, [state]);
  if (state === "readOnly") return <span className="save-state" role="status">{t(words[state])}</span>;
  const Mark = marks[state];
  return (
    <>
      <button ref={button} className={`file-status state-${state}`} aria-haspopup="dialog" aria-expanded={at !== null}
        aria-label={t("status.label", { state: t(words[state]) })} title={t("status.check")}
        onClick={() => setAt(at ? null : button.current!.getBoundingClientRect())}>
        <Mark size={18} />
        <span className={`save-state${state === "saved" && rested ? " at-rest" : ""}`} role="status">{t(words[state])}</span>
      </button>
      {at && <StatusCard fileId={fileId} state={state} failing={failing} owner={owner} keeps={keeps} edits={edits} at={at} opener={button} onClose={() => setAt(null)} />}
    </>
  );
}

function StatusCard({ fileId, state, failing, owner, keeps, edits, at, opener, onClose }: {
  fileId: string; state: Exclude<FileState, "readOnly">; failing: SaveFailure | null; owner: string; keeps: boolean; edits: boolean; at: DOMRect;
  opener: React.RefObject<HTMLButtonElement | null>; onClose: () => void;
}) {
  const card = useRef<HTMLDivElement>(null);
  const offline = useOffline();
  useEffect(() => void readOffline(owner).catch(() => undefined), [owner]);
  useEffect(() => {
    const away = (event: Event) => {
      const on = event.target as Node;
      if (!card.current?.contains(on) && !opener.current?.contains(on)) onClose();
    };
    const key = (event: KeyboardEvent) => event.key === "Escape" && (event.stopPropagation(), onClose());
    // A press in an editor's frame says nothing here but that this window lost the keys.
    const left = () => document.activeElement instanceof HTMLIFrameElement && onClose();
    window.addEventListener("pointerdown", away, true);
    window.addEventListener("keydown", key, true);
    window.addEventListener("blur", left);
    (card.current?.querySelector<HTMLElement>("button, a") ?? card.current)?.focus();
    return () => {
      window.removeEventListener("pointerdown", away, true);
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("blur", left);
    };
  }, [onClose, opener]);
  const Mark = marks[state];
  // Here once its bytes and what opens it are (offlineKeeping.ts), and on its way from when it was asked for.
  const kept = isHere(fileId) ? "here" : isAsked(fileId) ? "coming" : "not";
  const titles = { here: "status.here", coming: "status.coming", not: "status.notHere" } as const;
  const said: MessageKey = kept === "coming" ? "status.comingWhat"
    : kept === "here" ? (edits && !onlyReadHere(fileId) ? "status.hereWhat" : "status.hereRead")
      : !offline.possible ? "offline.notPossible" : edits ? "status.notHereWhat" : "status.notHereRead";
  const insetInlineStart = Math.max(8, Math.min(sidesOf(at).start, window.innerWidth - 338));
  return (
    <div className="status-card" ref={card} role="dialog" aria-label={t("status.check")} tabIndex={-1} style={{ insetInlineStart, top: at.bottom }}>
      <h2><Mark size={20} /> {t(state === "saved" ? "status.allSaved" : words[state])}</h2>
      {failing && (
        <div className="status-offline">
          <p>{t(failing.why)}</p>
          {failing.go && <a className="pill primary" href={failing.go.at} target="_blank" rel="noopener">{t(failing.go.label)}</a>}
        </div>
      )}
      {!failing && keeps && (
        <div className="status-offline" aria-live="polite">
          <h3>{kept === "not" ? <WarningIcon size={20} /> : <OnDeviceIcon size={20} filled={kept === "here"} />} {t(titles[kept])}</h3>
          <p>{t(said)}</p>
          {kept === "not" && offline.possible && (offline.on
            ? <button className="pill primary" onClick={() => void ask([fileId], true)}>{t("status.turnOn")}</button>
            : <a className="pill primary" {...ownPlaceLink("/drive/settings")} onClick={onClose}>{t("status.turnOn")}</a>)}
        </div>
      )}
    </div>
  );
}
