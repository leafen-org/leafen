// A conversation's message box while it features workflows: in its place their
// buttons — one alone green, more outlined, those past the box's room under a
// count — and "메시지 보내기" ("초안 편집" while a draft waits there), which
// opens the box to write in, the caret in it, with the buttons in a row above
// it and ✕ to put it back, the draft kept.
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

import * as I from "../icons";
import { Under } from "../Under";
import type { Words } from "../words";
import { startListed } from "./ChannelWorkflowLine";
import { useChannelList, type Listed } from "./channelLists";

import "./channelLists.css";

/** The buttons, as many as the row has room for, the rest under a count. */
function Buttons(props: { t: Words; featured: Listed[]; green: boolean; tail?: ReactNode }) {
  const { t, featured } = props;
  const row = useRef<HTMLDivElement>(null);
  const [fit, setFit] = useState(Infinity);
  const [width, setWidth] = useState(0);
  const [open, setOpen] = useState(false);
  useLayoutEffect(() => {
    const bar = row.current;
    if (!bar) return;
    const seen = new ResizeObserver(() => setWidth(bar.clientWidth));
    seen.observe(bar);
    return () => seen.disconnect();
  }, []);
  // Measured again whenever the buttons or the room change: drawn whole
  // first, then cut where the room ends, room left for the count.
  const measured = useRef("");
  const key = `${featured.map((one) => one.title).join("|")}|${width}`;
  useLayoutEffect(() => {
    const bar = row.current;
    if (!bar || measured.current === key) return;
    if (fit !== Infinity) return void setFit(Infinity);
    measured.current = key;
    const drawn = [...bar.querySelectorAll<HTMLElement>("[data-featured-at]")];
    const { start } = sidesOf(bar.getBoundingClientRect());
    const room = bar.clientWidth - (bar.querySelector<HTMLElement>("[data-featured-tail]")?.offsetWidth ?? 0);
    const end = (one: HTMLElement) => sidesOf(one.getBoundingClientRect()).end - start;
    if (drawn.every((one) => end(one) <= room)) return;
    setFit(Math.max(1, drawn.findIndex((one) => end(one) > room - 64)));
  });
  const shown = featured.slice(0, fit), past = featured.slice(fit);
  return (
    <div className="m-featured-row" ref={row}>
      {shown.map((one, at) => (
        <button key={`${one.origin ?? ""}${one.id}`} type="button" data-featured-at={at} className={props.green && featured.length === 1 ? "m-green" : "m-outline"}
          aria-label={one.title} onClick={() => startListed(one)}>
          <I.Play size={18} />
          <span>{one.title}</span>
        </button>
      ))}
      {past.length > 0 && (
        <span className="m-menu-holder">
          <button type="button" className="m-featured-count" aria-haspopup="menu" aria-expanded={open} aria-label={t("more")} onClick={() => setOpen(!open)}>
            <span>{past.length}</span>
            <I.Caret size={15} />
          </button>
          {open && (
            <Under label={t("more")} className="m-featured-past" onClose={() => setOpen(false)}>
              <div role="menu">
                {past.map((one) => (
                  <button key={`${one.origin ?? ""}${one.id}`} type="button" role="menuitem" onClick={() => (setOpen(false), startListed(one))}>
                    <I.Play size={16} />
                    <span>{one.title}</span>
                  </button>
                ))}
              </div>
            </Under>
          )}
        </span>
      )}
      <span className="m-featured-tail" data-featured-tail>{props.tail}</span>
    </div>
  );
}

export function FeaturedBox(props: { t: Words; channel: string; drafted: boolean; children: (opensToWrite: boolean) => ReactNode }) {
  const { t } = props;
  const featured = useChannelList("featured", props.channel).items;
  // Open to write in, by a press (the caret goes in).
  const [writing, setWriting] = useState(false);
  if (featured.length === 0) return <>{props.children(false)}</>;
  if (!writing) {
    return (
      <div className="m-featured-box">
        <Buttons t={t} featured={featured} green tail={(
          <button type="button" className="m-featured-write" onClick={() => setWriting(true)}>
            {props.drafted ? <I.Edit size={18} /> : <I.Thread size={18} />}
            {t(props.drafted ? "wfEditDraft" : "wfSendInstead")}
          </button>
        )} />
      </div>
    );
  }
  return (
    <div className="m-featured-writing">
      <div className="m-featured-strip">
        <Buttons t={t} featured={featured} green={false} tail={(
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => setWriting(false)}>
            <I.Close size={20} />
          </button>
        )} />
      </div>
      {props.children(true)}
    </div>
  );
}
