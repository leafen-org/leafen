// The window "#채널에 템플릿 추가": on the left the bundles (seven, then all
// with "템플릿 모두 표시"), on the right the one picked as it will be — a tab
// for each canvas and list and one for its workflows —; "다음" says what it is
// and lists its parts, each checked to be added; "채널에 추가" closes the
// window, and the channel shows it being set up until all of it is made, then
// says to the reader alone what it has (apply.ts).
import { useEffect, useMemo, useState } from "react";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { AT, channelTextOf, ChannelWordsOf, MarkOf } from "../channelMark";
import { canvasPath, listPath, toolsPath } from "../address";
import { Over } from "../Confirm";
import { GuideLink } from "../guide";
import * as I from "../icons";
import { useSignedInID } from "../kept";
import { sayAloneBlocks } from "../remind";
import type { Words } from "../words";
import { addBundle, partsOf, said, type Made } from "./apply";
import { BUNDLES } from "./bundles";
import { CanvasPreview, FlowsPreview, ListPreview } from "./Preview";
import { settingUp } from "./setting";
import { templateWords, type TemplateWords } from "./words";
import "./templates.css";

const MARKS = { canvas: I.Canvas, list: I.ListTable, workflow: I.Workflow };

// The team an address of the messenger is in (…/client/<team>/…, …/docs/<team>/…).
const teamHere = () => /\/(?:client|docs|lists)\/([^/]+)/.exec(window.location.pathname)?.[1] ?? "";

export default function ChannelTemplates(props: { t: Words; language: string; channel: string; name: string; onClose: () => void }) {
  const { t, channel } = props;
  const [words, setWords] = useState<TemplateWords | null>(null);
  const [all, setAll] = useState(false);
  const [picked, setPicked] = useState(BUNDLES[0]!.key);
  const [step, setStep] = useState<"pick" | "parts">("pick");
  const [tab, setTab] = useState(0);
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const me = useSignedInID();
  useEffect(() => {
    let live = true;
    void templateWords(props.language).then((read) => live && setWords(read));
    return () => void (live = false);
  }, [props.language]);
  const bundle = BUNDLES.find((one) => one.key === picked)!;
  const own = words?.bundles[bundle.key];
  const parts = useMemo(() => (own ? partsOf(bundle, own) : []), [bundle, own]);
  const pick = (key: string) => {
    setPicked(key);
    setTab(0);
  };
  const next = () => {
    setChosen(new Set(parts.map((part) => part.id)));
    setStep("parts");
  };
  const add = async () => {
    if (!words || chosen.size === 0) return;
    props.onClose();
    settingUp(channel, "running");
    const made = await addBundle({ bundle, words, chosen, channel, me });
    settingUp(channel, "done");
    if (made.length > 0) sayAloneBlocks(channel, t("ctReadyHas"), readyNote(t, made, me, channel));
  };
  const said = t("ctAddTo", { channel: `#${AT}` }), title = channelTextOf(channel, said, props.name);
  // The preview's tabs: each canvas and list, then the workflows.
  const tabs = [...bundle.canvases.map((key) => ({ kind: "canvas", key })), ...bundle.lists.map((list) => ({ kind: "list", key: list.key })), { kind: "workflows", key: "" }];
  const shown = tabs[Math.min(tab, tabs.length - 1)]!;
  const listed = all ? BUNDLES : BUNDLES.filter((one) => !one.more);
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-ct" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-ct-side">
          {step === "pick" ? (
            <div className="m-ct-side-top">
              <h2><ChannelWordsOf id={channel} said={said} name={props.name} size={18} /></h2>
              <p className="m-ct-about">{t("ctAbout")} <GuideLink to="channel-templates">{t("ctLearnMore")}</GuideLink></p>
              <div className="m-ct-bundles" role="listbox" aria-label={title}>
                {listed.map((one) => (
                  <button key={one.key} type="button" role="option" aria-selected={one.key === picked} onClick={() => pick(one.key)}>
                    {words?.bundles[one.key]?.name ?? ""}
                  </button>
                ))}
                {!all && <button type="button" className="m-ct-all" onClick={() => setAll(true)}>{t("ctShowAll")}</button>}
              </div>
            </div>
          ) : (
            <div className="m-ct-side-top">
              <button type="button" className="m-ct-back" onClick={() => setStep("pick")}><I.CaretLeft size={16} /> {t("stepBack")}</button>
              <h2>{own?.name}</h2>
              <p className="m-ct-said">{own?.about}</p>
              <h3>{t("ctParts")}</h3>
              <ul className="m-ct-parts" aria-label={t("ctParts")}>
                {parts.map((part) => {
                  const Mark = MARKS[part.kind];
                  return (
                    <li key={part.id}>
                      <label>
                        <input type="checkbox" checked={chosen.has(part.id)}
                          onChange={(event) => setChosen((now) => { const next = new Set(now); if (event.target.checked) next.add(part.id); else next.delete(part.id); return next; })} />
                        <span className="m-ct-part-mark" data-kind={part.kind}><Mark size={17} /></span>
                        <span>{part.title}</span>
                      </label>
                    </li>
                  );
                })}
              </ul>
            </div>
          )}
          <div className="m-ct-side-foot">
            {step === "pick"
              ? <button type="button" className="m-green" aria-disabled={!words || undefined} onClick={() => words && next()}>{t("next")}</button>
              : <button type="button" className="m-green" aria-disabled={chosen.size === 0 || undefined} onClick={() => void add()}>{t("ctAddToChannel")}</button>}
          </div>
        </div>
        <button type="button" className="m-icon-button m-ct-close" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        <div className="m-ct-show">
          {own && words && (
            <div className="m-ct-card">
              <div className="m-ct-card-head">
                <strong><MarkOf id={channel} size={18} />{props.name}</strong>
                <div className="m-ct-tabs" role="tablist">
                  {tabs.map((one, at) => (
                    <button key={`${one.kind}:${one.key}`} type="button" role="tab" aria-selected={one === shown} onClick={() => setTab(at)}>
                      {one.kind === "canvas" ? own.canvases[one.key]?.title : one.kind === "list" ? own.lists[one.key]?.title : t("ctWorkflows")}
                    </button>
                  ))}
                </div>
              </div>
              <div className="m-ct-card-body" role="tabpanel">
                {shown.kind === "canvas" && own.canvases[shown.key] && <CanvasPreview title={own.canvases[shown.key]!.title} body={own.canvases[shown.key]!.body} />}
                {shown.kind === "list" && <ListPreview t={t} spec={bundle.lists.find((one) => one.key === shown.key)!} words={own} all={words} />}
                {shown.kind === "workflows" && <FlowsPreview bundle={bundle} words={own} />}
              </div>
            </div>
          )}
        </div>
      </div>
    </Over>
  );
}

/** What the reader alone hears once a bundle is in a channel: the channel is
 * ready, and what it has now, each a link with what it is for, as rich text. */
function readyNote(t: Words, made: Made[], me: string, channel: string): unknown[] {
  const team = teamHere();
  const link = (one: Made) => {
    const path = one.kind === "canvas" ? canvasPath(team, one.id) : one.kind === "list" ? listPath(team, one.id) : toolsPath(team, one.id);
    return { type: "link", url: `${linkOrigin()}${path}`, text: one.title, style: { bold: true } };
  };
  const word = { canvas: "ctReadyCanvas", list: "ctReadyList", workflow: "ctReadyWorkflow" } as const;
  const section = (elements: unknown[]) => ({ type: "rich_text_section", elements });
  return [{
    type: "rich_text",
    elements: [
      section([...said(t("ctReady", { person: "{person}", channel: "{channel}" }), { person: { type: "user", user_id: me }, channel: { type: "channel", channel_id: channel } }), { type: "text", text: "\n" + t("ctReadyHas") }]),
      { type: "rich_text_list", style: "bullet", elements: [section(said(t("ctReadyMessages"), {})), ...made.map((one) => section(said(one.ready ?? t(word[one.kind], { link: "{link}" }), { link: link(one) })))] },
      section([{ type: "text", text: t("ctReadyEnd") }]),
    ],
  }];
}
