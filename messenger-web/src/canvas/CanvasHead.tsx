// The line over a canvas open on a page of its own, as Slack's: its star
// (moving it to the Files tab's Starred), its name, when it was last edited
// (its versions), sharing it, its details beside it (ⓘ) and its ⋮. In a
// conversation's tab the conversation's head stands there, and the canvas
// keeps its ⋮ alone at its top.
import { useEffect, useState, type ReactNode } from "react";

import { EmojiWords } from "../EmojiFace";
import { GivenDetails } from "../GivenDetails";
import { FileStar } from "../FileSections";
import * as I from "../icons";
import { editedAgo } from "../list/ListHead";
import { useNameRules } from "../quick";
import { CanvasMenu, useCanvasShares, type CanvasMenuProps } from "./CanvasMenu";
import type { CanvasProps } from "./CanvasPane";
import { useTypedTitle } from "./typedTitle";

export function CanvasHead(props: CanvasMenuProps & { details: boolean; state: ReactNode; onClose?: () => void }) {
  const { t, info } = props;
  const [now, setNow] = useState(() => Date.now() / 1000);
  const shares = useCanvasShares(info, props.access);
  const rules = useNameRules();
  const title = useTypedTitle()(info.id, info.title) || t("untitled");
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now() / 1000), 60_000);
    return () => window.clearInterval(timer);
  }, []);
  useEffect(() => setNow(Date.now() / 1000), [info.updated]);
  const edited = editedAgo(t, info.updated, now);
  // In a split view, as Slack's: ☆, its name, ⋮ and ✕.
  if (props.onClose)
    return (
      <div className="m-given-head m-split-head">
        <FileStar t={t} file={info.id} />
        <h1 className="m-given-name"><EmojiWords text={title} /></h1>
        <span className="m-viewer-gap" />
        {props.state}
        <CanvasMenu {...props} />
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
    );
  return (
    <div className="m-given-head">
      <FileStar t={t} file={info.id} />
      <h1 className="m-given-name"><EmojiWords text={title} /></h1>
      <span className="m-viewer-gap" />
      {props.state}
      {rules.canvasVersions ? <button type="button" className="m-given-edited" onClick={() => props.onWhat("versions")}>{edited}</button> : <span className="m-given-edited">{edited}</span>}
      {shares && <button type="button" className="m-outline m-small" onClick={() => props.onWhat("share")}>{!info.everyone && <I.Lock size={14} />}{t("share")}</button>}
      <button type="button" className="m-icon-button" aria-pressed={props.details} aria-label={t("fileDetailsView")} title={t("fileDetailsView")} onClick={props.onDetails}><I.Info size={18} /></button>
      <CanvasMenu {...props} />
    </div>
  );
}

/** A canvas's details beside it (ⓘ), with sharing it and its ⋮ at their foot. */
export function CanvasDetails(props: CanvasMenuProps & { canvas: CanvasProps; onClose?: () => void }) {
  const { canvas, info } = props;
  const shares = useCanvasShares(info, props.access);
  return (
    <GivenDetails
      t={props.t}
      language={canvas.language}
      kind="canvas"
      id={info.id}
      title={info.title}
      owner={info.owner}
      created={info.created}
      me={canvas.me}
      names={canvas.names}
      channelName={canvas.channelName}
      onShare={shares ? () => props.onWhat("share") : undefined}
      onClose={props.onClose}
      viewers={info.viewers}
      openPerson={canvas.openPerson}
      openChannel={canvas.openChannel}
      menu={<CanvasMenu {...props} tab={false} />}
    />
  );
}
