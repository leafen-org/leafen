// What a canvas or a list made a template has about it: using it, and
// publishing a canvas's to everyone here, in the head over it; and, for whoever
// may write in it, the band that says it is a template they change, what is
// written standing on a sheet under it.
import { useRef, useState, type ReactNode, type UIEvent } from "react";

import { act } from "./act";
import { canvasFromTemplate } from "./canvas/builtInTemplates";
import { Confirm } from "./Confirm";
import { useFrontline } from "./guest";
import * as I from "./icons";
import { makeCanvas, makeList } from "./NewList";
import type { Words } from "./words";
import "./templateHead.css";

type Kind = "canvas" | "list";

/** Makes a canvas or a list of a template and opens it. */
export const startFrom = (t: Words, kind: Kind, id: string) =>
  kind === "list" ? makeList(t, { copy_from_list_id: id, include_copied_list_records: "true" }) : makeCanvas(() => canvasFromTemplate(t, id));

/** The button that does, in a template's head. */
export function UseTemplate({ t, kind, id }: { t: Words; kind: Kind; id: string }) {
  const frontline = useFrontline();
  return frontline ? null : <button type="button" className="m-outline m-small m-template-use" onClick={() => void startFrom(t, kind, id)}>{t("useTemplate")}</button>;
}

/** Publishes a canvas's template: everyone here reads it, and finds it among the templates. */
export function PublishTemplate(props: { t: Words; id: string; workspace: string; say: (text: string) => void; onDone: () => void }) {
  const { t } = props;
  const [asking, setAsking] = useState(false);
  const publish = async () => {
    setAsking(false);
    if (!(await act("canvases.access.set", { canvas_id: props.id, everyone: "true", access_level: "read" }))) return;
    props.onDone();
    props.say(t("templatePublished"));
  };
  return (
    <>
      <button type="button" className="m-outline m-small" onClick={() => setAsking(true)}>{t("wfPublish")}</button>
      {asking && <Confirm t={t} title={t("publishTemplateTitle")} help={t("publishTemplateHelp", { workspace: props.workspace })} yes={t("wfPublish")} onClose={() => setAsking(false)} onYes={() => void publish()} />}
    </>
  );
}

/** What is written, on a sheet under the band while it is a template the reader changes. */
export function TemplateFrame(props: { t: Words; kind: Kind; on: boolean; children: ReactNode }) {
  const { t } = props;
  const band = useRef<HTMLDivElement>(null);
  // The band goes up out of the way as what is written is scrolled, and is back at its top.
  const onScroll = (event: UIEvent) => {
    const at = event.target;
    if (band.current && at instanceof HTMLElement && at.matches(".m-canvas-page, .m-list-main")) band.current.style.marginBlockStart = `${-Math.min(at.scrollTop, band.current.offsetHeight)}px`;
  };
  return (
    <div className="m-template-frame" data-on={props.on ? "" : undefined} onScrollCapture={props.on ? onScroll : undefined}>
      {props.on && (
        <div className="m-template-band" role="note" ref={band}>
          <strong><I.Edit size={16} /> {t("templateEditing")}</strong>
          <span>{t(props.kind === "list" ? "templateEditingList" : "templateEditingCanvas")}</span>
        </div>
      )}
      <div className="m-template-sheet-of">{props.children}</div>
    </div>
  );
}
