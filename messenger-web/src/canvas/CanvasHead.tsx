// The line over a canvas open on a page of its own: its star (moving it to the
// Files tab's Starred), its name — a template's marked —, when it was last
// edited, using and publishing a template, sharing it, its details beside it
// (ⓘ) and its ⋮. A template not published yet has that in sharing's place. In a
// conversation's tab the conversation's head stands there, and the canvas keeps
// its ⋮ alone at its top.
import type { ReactNode } from "react";

import { EditedAgo } from "../EditedAgo";
import { EmojiWords } from "../EmojiFace";
import { GivenDetails } from "../GivenDetails";
import { FileStar } from "../FileSections";
import * as I from "../icons";
import { useNameRules } from "../quick";
import { PublishTemplate, UseTemplate } from "../TemplateHead";
import { CanvasMenu, useCanvasShares, type CanvasMenuProps } from "./CanvasMenu";
import type { CanvasProps } from "./CanvasPane";
import { useTypedTitle } from "./typedTitle";

export function CanvasHead(props: CanvasMenuProps & { canvas: CanvasProps; details: boolean; state: ReactNode; onClose?: () => void }) {
  const { t, info, canvas } = props;
  const shares = useCanvasShares(info, props.access), rules = useNameRules();
  const publishes = shares && info.is_template && !info.everyone;
  const title = useTypedTitle()(info.id, info.title) || t("untitled");
  // In a split view: ☆, its name, ⋮ and ✕.
  if (props.onClose)
    return (
      <div className="m-given-head m-split-head">
        <FileStar t={t} file={info.id} name={title} />
        <h1 className="m-given-name"><EmojiWords text={title} /></h1>
        <span className="m-viewer-gap" />
        {props.state}
        <CanvasMenu {...props} />
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
    );
  return (
    <div className="m-given-head" data-view-head="">
      <FileStar t={t} file={info.id} name={title} />
      <h1 className="m-given-name"><EmojiWords text={title} /></h1>
      {info.is_template && <span className="m-template-badge">{t("templateBadge")}</span>}
      <span className="m-viewer-gap" />
      {props.state}
      {info.updated > info.created && (
        <EditedAgo t={t} at={info.updated} by={canvas.names[info.updated_by ?? ""]} onVersions={rules.canvasVersions ? () => props.onWhat("versions") : undefined} />
      )}
      {info.is_template && <UseTemplate t={t} kind="canvas" id={info.id} />}
      {publishes && <PublishTemplate t={t} id={info.id} workspace={canvas.workspace} say={props.say} onDone={props.onInfo} />}
      {shares && !publishes && <button type="button" className="m-outline m-small" onClick={() => props.onWhat("share")}>{!info.everyone && <I.Lock size={14} />}{t("share")}</button>}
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
      template={info.is_template}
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
