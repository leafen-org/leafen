// What a canvas shows of the messenger's own things where they stand in it: a
// clip played in place across the page, a list as its live table under its
// name, a workflow by a card that starts it.
import { useContext, useMemo, useState } from "react";
import { createPortal } from "react-dom";

import { copyText } from "@leafen/shared-web/copyText";

import { acted, sayDone } from "../act";
import type { CardFile } from "../cardFile";
import { SoundControls, VideoClip } from "../ClipPlayer";
import { isVideo } from "../fileOpening";
import { useGivenCard, type GivenLink } from "../givenLinks";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { MenuParts } from "../MenuParts";
import { Under } from "../Under";
import { PeopleContext } from "../usePeople";
import { KnownHere } from "../workflow/context";
import { ShareDialog } from "../workflow/ShareDialog";
import { WorkflowMark } from "../workflow/WorkflowMark";
import { asName, type Word } from "../words";
import { useNames } from "./canvasNames";
import { GoneCard } from "./GoneCard";
import "./things.css";

/** A video or a sound in a canvas, played where it stands. */
export function ClipBlock({ file }: { file: CardFile }) {
  const { t } = useNames();
  if (isVideo(file)) return <VideoClip t={t} file={file} />;
  return (
    <SoundControls t={t} file={file} name={file.clip ? t("audioClipWord") : file.title || file.name}>
      <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>
    </SoundControls>
  );
}

/** A list in a canvas: its name, pressed or by its ⧉ opened, and its table, changed there as on its own page. */
export function ListBlock({ file }: { file: CardFile }) {
  const { t, drawList } = useNames();
  const [title, setTitle] = useState(file.title);
  const [gone, setGone] = useState(false);
  const open = () => broadcast({ type: "open_list", file: file.id });
  useLive((event) => {
    if (gone && event.type === "file_change" && event.file_id === file.id) setGone(false);
  });
  if (gone) return <GoneCard file={file.id} known="list" />;
  return (
    <>
      <div className="m-canvas-list-head">
        <button type="button" onClick={open}>{title || t("untitledList")}</button>
        <button type="button" className="m-icon-button" aria-label={t("openWord")} title={t("openWord")} onClick={open}><I.OpenInNew size={16} /></button>
      </div>
      {drawList?.(file.id, setTitle, () => setGone(true))}
    </>
  );
}

/** What a card's ⋮ does with it where it stands in the canvas: none of it where the canvas is only shown. */
export type CardActs = {
  comment?: (quote: string) => void;
  react?: (quote: string, at: DOMRect) => void;
  // Its address as words in its place; in a callout, or out of the one it is in.
  asUrl?: () => void;
  callout?: () => void;
  boxed?: boolean;
  remove?: () => void;
};

/** A workflow in a canvas, its card: its picture, name, what it says of itself and what starts it; over it, sharing it and its ⋮. */
export function WorkflowBlock({ one, url, acts }: { one: GivenLink; url: string; acts: CardActs }) {
  const { t, id, language, names, channels } = useNames();
  const { users } = useContext(PeopleContext);
  const people = useMemo(() => Object.values(users).filter((user) => !user.deleted && !user.is_bot).map((user) => ({ id: user.id, name: names[user.id] ?? user.id })), [users, names]);
  const card = useGivenCard(one);
  const [open, setOpen] = useState(false);
  const [sharing, setSharing] = useState(false);
  if (!card || !("workflow" in card)) {
    return <div className="m-canvas-card"><span className="m-file-mark"><I.Workflow size={18} /></span><span className="m-attached-words"><strong>{card === null ? t("why_workflow_not_found") : "…"}</strong></span></div>;
  }
  const start = () => broadcast(card.origin ? { type: "start_workflow", link: card.link, origin: card.origin, title: card.title } : { type: "start_workflow", workflow: card.workflow, title: card.title, canvas: id });
  const duplicate = async () => {
    const answer = await acted("workflows.duplicate", { workflow_id: card.workflow, title: asName(t("copyOf", { name: card.title })).slice(0, 70) });
    if (answer.ok) broadcast({ type: "open_tools", open: String(answer.workflow_id) });
  };
  const row = (word: Word, run: (at: DOMRect) => void) => (
    <button type="button" role="menuitem" onClick={(event) => {
      const at = event.currentTarget.getBoundingClientRect();
      setOpen(false);
      run(at);
    }}><span>{t(word)}</span></button>
  );
  return (
    <div className="m-canvas-workflow">
      <div className="m-canvas-workflow-head">
        <WorkflowMark workflow={card} size={36} />
        <strong>{card.title}</strong>
        <span className="m-canvas-workflow-tools">
          {!card.origin && <button type="button" className="m-icon-button" aria-label={t("wfShare")} title={t("wfShare")} onClick={() => setSharing(true)}><I.Forward size={18} /></button>}
          <span className="m-menu-holder">
            <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
            {open && (
              <Under label={t("moreActions")} onClose={() => setOpen(false)}>
                <MenuParts t={t} menu="workflow" rows={{
                  start: row("wfStart", start),
                  react: acts.react && row("reactToSection", (at) => acts.react!(card.title, at)),
                  comment: acts.comment && row("addComment", () => acts.comment!(card.title)),
                  "show-as": acts.asUrl && row("showAsUrl", acts.asUrl),
                  callout: acts.callout && row(acts.boxed ? "removeCallout" : "addCallout", acts.callout),
                  "copy-link": row("wfCopyLink", () => void copyText(url).then((copied) => copied && sayDone(t("linkCopied")))),
                  details: row("wfSeeDetails", () => broadcast(card.origin ? { type: "open_workflow", link: card.link, origin: card.origin } : { type: "open_workflow_details", workflow: card.workflow })),
                  duplicate: !card.origin && row("wfDuplicate", () => void duplicate()),
                  remove: acts.remove && row("remove", acts.remove),
                }} />
              </Under>
            )}
          </span>
        </span>
      </div>
      {card.description && <p>{card.description}</p>}
      <button type="button" className="m-green" onClick={start}><I.Play size={16} /> {t("wfStart")}</button>
      {sharing && createPortal(
        <KnownHere t={t} language={language} people={people} names={names} channels={channels ?? []} definition={{ trigger: {}, steps: [] }}>
          <ShareDialog workflow={{ id: card.workflow, title: card.title, description: card.description, image: card.image, trigger: "", is_published: true, can_manage: false, created: 0, updated: 0 }}
            link={`/messenger/shortcuts/${one.id}`} say={sayDone} onClose={() => setSharing(false)} />
        </KnownHere>,
        document.body,
      )}
    </div>
  );
}
