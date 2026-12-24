// What stands around a file opened large: on dark over the page, who sent it,
// when and where, its name and ✕ at the top; ← and → to the message's files
// beside it; at the bottom what its kind has on the left (turning and zooming a
// picture) and, on the right, downloading it, its words (ALT), its message's
// thread and its details at the side, a window of its own and its ⋮. ←→ go
// between the files; Esc closes, a menu or a window over it first.
import { useEffect, type ReactNode } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

import * as I from "./icons";
import { mediaKey } from "./mediaKeys";
import type { ShownFile } from "./MessageFiles";
import { Avatar, IconButton } from "./ui";
import { fromNow } from "./useTodos";
import { setViewerSide } from "./viewerSide";
import type { Words } from "./words";

export type ViewerSide = "" | "thread" | "details";

// What a key is typed into: the thread's box at the side.
const WRITTEN_IN = "input:not([type=range]), textarea, select, [contenteditable=true]";
// What is asked before a file opens: its password. Nothing of it is lost by Esc, which closes the file as anywhere in it.
const PASSWORD = "input[type=password]";

export function ViewerFrame(props: {
  t: Words;
  language: string;
  file: ShownFile;
  sender: string;
  at?: Date;
  // The channel it was sent in, none for a direct message.
  where?: string;
  onClose: () => void;
  // To the file before and the one after, where there is one.
  onBefore?: () => void;
  onAfter?: () => void;
  left?: ReactNode;
  // What it has beside the rest: its words, and its ⋮.
  words?: ReactNode;
  menu?: ReactNode;
  side: ViewerSide;
  onSide: (side: ViewerSide) => void;
  // Whether its message has a thread to show.
  threaded: boolean;
  details?: ReactNode;
  children: ReactNode;
}) {
  const { t, file, side, onSide, onClose, onBefore, onAfter } = props;
  useEffect(() => {
    const keys = (event: KeyboardEvent) => {
      if (document.querySelector(".m-viewer .m-menu-catch, .m-modal-back")) return;
      const typed = event.target instanceof Element ? event.target.closest(WRITTEN_IN) : null;
      // A box under the window, the focus left in it, is none of the window's.
      if (event.key === "Escape" && (!typed?.closest(".m-viewer") || typed.matches(PASSWORD))) (event.stopPropagation(), onClose());
      if (typed || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      if (event.key === backKey()) onBefore?.();
      if (event.key === aheadKey()) onAfter?.();
      // A clip's own keys, over the window (mediaKeys.ts).
      if (mediaKey(event, document.querySelector<HTMLMediaElement>(".m-viewer-main :is(video, audio)"))) (event.preventDefault(), event.stopPropagation());
    };
    // Before what stands under it hears the key.
    window.addEventListener("keydown", keys, true);
    return () => window.removeEventListener("keydown", keys, true);
  }, [onClose, onBefore, onAfter]);
  const ago = props.at ? fromNow(props.language, props.at.getTime() / 1000) : "";
  const when = ago && props.where ? t("sentIn", { ago, channel: props.where }) : ago;
  const toggle = (what: ViewerSide) => onSide(side ? "" : what);
  return (
    <div className="m-viewer-back" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className={side ? "m-viewer m-viewer-beside" : "m-viewer"} role="dialog" aria-label={file.name}>
        <div className="m-viewer-main">
          <div className="m-viewer-head">
            <Avatar name={props.sender} size={36} id={file.user || undefined} />
            <span className="m-viewer-who">
              <strong>{props.sender}</strong>
              <small>{when ? `${when} – ${fileNameInLine(file.title || file.name)}` : file.title || file.name}</small>
            </span>
            {!side && <IconButton label={t("close")} onClick={onClose}><I.Close size={20} /></IconButton>}
          </div>
          <div className="m-viewer-body">
            {props.children}
            {onBefore && <button type="button" className="m-viewer-step" data-before="" aria-label={t("fileBefore")} title={t("fileBefore")} onClick={onBefore}><I.ArrowLeft size={20} /></button>}
            {onAfter && <button type="button" className="m-viewer-step" data-after="" aria-label={t("fileAfter")} title={t("fileAfter")} onClick={onAfter}><I.ArrowRight size={20} /></button>}
          </div>
          <div className="m-viewer-bar">
            {props.left}
            <span className="m-viewer-gap" />
            <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={20} /></a>
            {props.words}
            {(props.threaded || props.details) && (
              <button type="button" className="m-icon-button" aria-label={t(props.threaded ? "showThread" : "fileDetailsView")} title={t(props.threaded ? "showThread" : "fileDetailsView")} aria-pressed={Boolean(side)}
                onClick={() => toggle(props.threaded ? "thread" : "details")}><I.SidePane size={20} /></button>
            )}
            <a className="m-icon-button" href={file.url} target="_blank" rel="noreferrer" aria-label={t("openInNewWindow")} title={t("openInNewWindow")}><I.OpenInNew size={20} /></a>
            {props.menu}
          </div>
        </div>
        {side && (
          <div className="m-viewer-side">
            <div className="m-viewer-tabs" role="tablist">
              {props.threaded && <button type="button" role="tab" aria-selected={side === "thread"} onClick={() => onSide("thread")}>{t("thread")}</button>}
              {props.details && <button type="button" role="tab" aria-selected={side === "details"} onClick={() => onSide("details")}>{t("detailsWord")}</button>}
              <span className="m-viewer-gap" />
              <IconButton label={t("close")} onClick={onClose}><I.Close size={20} /></IconButton>
            </div>
            {side === "thread" ? <div className="m-viewer-thread" ref={setViewerSide} /> : props.details}
          </div>
        )}
      </div>
    </div>
  );
}
