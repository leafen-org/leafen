// Slack's template galleries, a template beside the list of them, to see
// before using: the lists' (리스트 › 템플릿에서 시작) — ours, then those made
// here — each shown as its columns on a sheet over the theme's color, its
// name, what it is for and who made it along the foot with "템플릿 사용";
// and the canvases' (캔버스 템플릿, 템플릿 찾아보기, 템플릿으로 시작) — those
// made here, found by a search over the list —, each read whole as it
// stands, who made it at its head and "템플릿 사용" at the foot. Slack's own
// pictures behind a template are its own (Leafen's color stands there).
import { lazy, Suspense, useState } from "react";

import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { EmojiWords } from "./EmojiFace";
import * as I from "./icons";
import { schemaOf, TEMPLATES } from "./list/templates";
import { ReadEnd } from "./ReadEnd";
import { useSoon } from "./readFiles";
import { useRead } from "./useRead";
import type { Words } from "./words";
import "./templateGallery.css";

const CanvasRead = lazy(() => import("./canvas/CanvasRead"));

type Listed = { id: string; title?: string; user?: string };

function useTemplates(kind: "canvas" | "list", find = "") {
  return useRead<Listed>(`${kind}|templates|${find}`, async (cursor) => {
    const page = Number(cursor || 1);
    const answer = await callMethod("files.list", { types: kind, count: "50", page: String(page), query: find, templates: "true" });
    if (!answer.ok) return { why: answer.error };
    const files = (answer.files as Listed[]) ?? [];
    return { items: files, next: files.length === 50 ? String(page + 1) : "" };
  });
}

const Close = ({ t, onClose }: { t: Words; onClose: () => void }) => (
  <button type="button" className="m-icon-button m-gallery-close" aria-label={t("close")} title={t("close")} onClick={onClose}><I.Close size={20} /></button>
);

/** The lists' gallery: picking one makes a list of it (args for slackLists.create). */
export function ListTemplates(props: { t: Words; names: Record<string, string>; onClose: () => void; onPick: (args: Record<string, string>) => void }) {
  const { t } = props;
  const own = useTemplates("list");
  const [chosen, setChosen] = useState(TEMPLATES[0]!.key);
  const ours = TEMPLATES.find((one) => one.key === chosen);
  const made = own.items.find((one) => one.id === chosen);
  const title = ours ? t(ours.title) : made?.title || t("untitledList");
  const use = () => props.onPick(ours ? { name: t(ours.title), todo_mode: "true", schema: schemaOf(t, ours.fields) } : { copy_from_list_id: chosen, include_copied_list_records: "true" });
  const pick = (key: string, words: string) => (
    <button key={key} type="button" role="option" aria-selected={chosen === key} onClick={() => setChosen(key)}><span><EmojiWords text={words} /></span></button>
  );
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-gallery m-list-gallery" role="dialog" aria-label={t("templatesWord")} onClick={(event) => event.stopPropagation()}>
        <div className="m-gallery-side">
          <h1>{t("templatesWord")}</h1>
          <div className="m-gallery-picks" role="listbox" aria-label={t("templatesWord")}>
            {TEMPLATES.map((one) => pick(one.key, t(one.title)))}
            {own.items.length > 0 && <div className="m-gallery-line" role="separator" />}
            {own.items.map((one) => pick(one.id, one.title || t("untitledList")))}
            <ReadEnd t={t} read={own} words={t("templatesFailed")} />
          </div>
        </div>
        <div className="m-gallery-show">
          <Close t={t} onClose={props.onClose} />
          <div className="m-gallery-sheet">
            <h2><EmojiWords text={title} /></h2>
            {ours && (
              <div className="m-gallery-table" style={{ gridTemplateColumns: `${ours.fields.map((_, at) => (at ? "150px" : "250px")).join(" ")}` }}>
                {ours.fields.map((field) => <span key={field.key} className="m-gallery-head">{t(field.word)}</span>)}
                {[0, 1, 2].map((row) => ours.fields.map((field, at) => (
                  <span key={`${row}${field.key}`} className="m-gallery-cell">
                    {at === 0 ? <I.CheckCircle size={18} /> : field.type === "user" ? <I.Person size={16} /> : field.type === "date" ? <I.Calendar size={16} /> : null}
                  </span>
                )))}
              </div>
            )}
          </div>
          <div className="m-gallery-banner">
            <div>
              <h2><EmojiWords text={title} /></h2>
              {ours && <p>{t(ours.about)}</p>}
              <span className="m-gallery-by">
                {ours ? <><img src={serviceIconUrl("messenger", 32)} width={14} height={14} alt="" /> {t("galleryBy", { name: t("systemName") })}</> : props.names[made?.user ?? ""] ?? ""}
              </span>
            </div>
            <button type="button" className="m-green" onClick={use}>{t("useTemplate")}</button>
          </div>
        </div>
      </div>
    </Over>
  );
}

/** The canvases' gallery: those made here, read whole before one is used. */
export function CanvasTemplates(props: { t: Words; names: Record<string, string>; except?: string; onClose: () => void; onPick: (id: string) => void }) {
  const { t } = props;
  const [find, setFind] = useState("");
  const asked = useSoon(find.trim());
  const read = useTemplates("canvas", asked);
  const shown = read.items.filter((one) => one.id !== props.except);
  const [chosen, setChosen] = useState("");
  const one = shown.find((each) => each.id === chosen) ?? shown[0];
  const none = read.known && !read.left && !read.why && shown.length === 0;
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-gallery m-canvas-gallery" role="dialog" aria-label={t("canvasTemplates")} onClick={(event) => event.stopPropagation()}>
        <div className="m-gallery-side">
          <label className="m-gallery-find">
            <I.Search size={16} />
            <input autoFocus value={find} placeholder={t("searchAllTemplates")} onChange={(event) => setFind(event.target.value)} />
          </label>
          <div className="m-gallery-picks" role="listbox" aria-label={t("canvasTemplates")}>
            {shown.length > 0 && <span className="m-gallery-group"><I.Canvas size={16} /> {t("templatesHere")}</span>}
            {shown.map((each) => (
              <button key={each.id} type="button" role="option" aria-selected={each.id === one?.id} onClick={() => setChosen(each.id)}>
                <span><EmojiWords text={each.title || t("untitled")} /></span>
              </button>
            ))}
            <ReadEnd t={t} read={read} words={t("templatesFailed")} />
            {none && <p className="m-gallery-none">{t(asked ? "noTemplatesFound" : "noTemplates")}</p>}
          </div>
        </div>
        <div className="m-gallery-show">
          <Close t={t} onClose={props.onClose} />
          <div className="m-gallery-sheet m-gallery-canvas">
            {one && (
              <>
                <div className="m-gallery-canvas-head"><strong><EmojiWords text={one.title || t("untitled")} /></strong><span>{props.names[one.user ?? ""] ?? ""}</span></div>
                <div className="m-gallery-canvas-body"><Suspense fallback={<div className="m-older" aria-busy="true" />}><CanvasRead key={one.id} t={t} id={one.id} /></Suspense></div>
              </>
            )}
          </div>
          <div className="m-gallery-foot">
            <button type="button" className="m-green" disabled={!one} onClick={() => one && props.onPick(one.id)}>{t("useTemplate")}</button>
          </div>
        </div>
      </div>
    </Over>
  );
}
