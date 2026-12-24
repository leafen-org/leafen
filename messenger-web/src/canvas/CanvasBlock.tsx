// A canvas standing in a canvas: a box of one height whatever it holds — its
// mark, its name and what it is, over how it begins —, pressed anywhere to
// open it; over it, sharing it and its ⋮.
import { useState, type ReactNode } from "react";
import { createPortal } from "react-dom";

import { copyText } from "@leafen/shared-web/copyText";

import { sayDone } from "../act";
import type { CardFile } from "../cardFile";
import { EmojiWords } from "../EmojiFace";
import { openFileDetails } from "../fileOpening";
import { GivenBegins } from "../GivenCards";
import { GivenFace } from "../GivenFace";
import { useGivenCard } from "../givenLinks";
import { useGivenSharing } from "../GivenLine";
import * as I from "../icons";
import { fileTodo } from "../list/ListHead";
import { MenuParts } from "../MenuParts";
import { Under } from "../Under";
import type { Word } from "../words";
import { useNames } from "./canvasNames";
import type { CardActs } from "./things";

export function CanvasBlock({ file, acts }: { file: CardFile; acts: CardActs & { asTitle?: () => void } }) {
  const { t, language, names, channelName, openCanvas, me = "", workspace = "", link: held = "" } = useNames();
  const card = useGivenCard({ kind: "canvas", id: file.id });
  const title = card?.title || file.title || t("untitled");
  // The canvas's own address, beside the one it stands in.
  const link = held.replace(/[^/]+$/, file.id);
  const { may, look, ask, window: sharing } = useGivenSharing({ t, kind: "canvas", id: file.id, me, mine: file.user === me, names, channelName, workspace, link });
  const [open, setOpen] = useState(false);
  const row = (word: Word, run: (at: DOMRect) => void) => (
    <button type="button" role="menuitem" onClick={(event) => {
      const at = event.currentTarget.getBoundingClientRect();
      setOpen(false);
      run(at);
    }}><span>{t(word)}</span></button>
  );
  const rows: Record<string, ReactNode> = {
    react: acts.react && row("reactToSection", (at) => acts.react!(title, at)),
    comment: acts.comment && row("addComment", () => acts.comment!(title)),
    share: may && row("rowShareCanvas", ask),
    "copy-link": link && row("rowCopyCanvasLink", () => void copyText(link).then((copied) => copied && sayDone(t("linkCopied")))),
    details: row("fileDetailsView", () => openFileDetails(file, names[file.user] ?? file.user, new Date((file.created ?? 0) * 1000))),
    todo: row("addTodo", () => fileTodo(t, file.id, sayDone)),
    "show-as": acts.asUrl && <>{acts.asTitle && row("showAsTitle", acts.asTitle)}{row("showAsUrl", acts.asUrl)}</>,
    callout: acts.callout && row(acts.boxed ? "removeCallout" : "addCallout", acts.callout),
    remove: acts.remove && row("remove", acts.remove),
  };
  return (
    <div className="m-canvas-inside" onMouseEnter={may ? undefined : look} onFocus={may ? undefined : look}>
      <div className="m-canvas-inside-head">
        <button type="button" onClick={() => openCanvas(file.id)}>
          <GivenFace kind="canvas" size={20} />
          <span>
            <span><strong><EmojiWords text={title} /></strong>{file.template && <span className="m-template-badge">{t("templateBadge")}</span>}</span>
            <small>{t(file.template ? "templateBadge" : "canvas")}</small>
          </span>
        </button>
        <span className="m-canvas-workflow-tools">
          {may && <button type="button" className="m-icon-button" aria-label={t("rowShareCanvas")} title={t("rowShareCanvas")} onClick={ask}><I.Forward size={18} /></button>}
          <span className="m-menu-holder">
            <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
            {open && <Under label={t("moreActions")} onClose={() => setOpen(false)}><MenuParts t={t} menu="given" rows={rows} /></Under>}
          </span>
        </span>
      </div>
      <div className="m-canvas-inside-begins" onClick={(event) => !(event.target as HTMLElement).closest("a, button") && openCanvas(file.id)}>
        {card && <GivenBegins t={t} language={language} names={names} me={me} card={card} channelName={channelName} />}
      </div>
      {sharing && createPortal(sharing, document.body)}
    </div>
  );
}
