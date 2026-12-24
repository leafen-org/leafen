// The template galleries, a template beside the list of them, to see before
// using: the lists' (리스트 › 템플릿에서 시작) — ours, then those made here —
// each shown as its columns on a sheet over the theme's color, its name, what
// it is for and who made it along the foot with "템플릿 사용"; and the
// canvases' (캔버스 템플릿, 템플릿 찾아보기, 템플릿으로 시작) — those made
// here, the reader's own first under "내 템플릿", then ours under the
// messenger's name (builtInTemplates.ts), found by a search over the list —,
// each read whole as it stands: at its head who last edited one made here and
// when, or that it is ours; at the foot "템플릿 사용", and "편집" for one the
// reader may edit — ours shown alone has its name in a band instead.
import { lazy, Suspense, useEffect, useState } from "react";

import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { builtInCanvas, builtInHTML, CANVAS_TEMPLATES } from "./canvas/builtInTemplates";
import { EmojiWords } from "./EmojiFace";
import type { FileObject } from "./filesWire.generated";
import * as I from "./icons";
import { listOf, TEMPLATES } from "./list/templates";
import { broadcast } from "./liveBus";
import { ReadEnd } from "./ReadEnd";
import { useSoon } from "./readFiles";
import { useSignedInID } from "./kept";
import { useRead } from "./useRead";
import { editedBy } from "./editedBy";
import type { Words } from "./words";
import "./templateGallery.css";

const CanvasRead = lazy(() => import("./canvas/CanvasRead"));

/** The templates made here, a page at a time; none asked for while off. */
export function useTemplates(kind: "canvas" | "list", find = "", off = false) {
  return useRead<FileObject>(off ? "" : `${kind}|templates|${find}`, async (cursor) => {
    const page = Number(cursor || 1);
    const answer = await callMethod("files.list", { types: kind, count: "50", page: String(page), query: find, templates: "true" });
    if (!answer.ok) return { why: answer.error };
    const files = answer.files ?? [];
    return { items: files, next: files.length === 50 ? String(page + 1) : "" };
  });
}

const Close = ({ t, onClose }: { t: Words; onClose: () => void }) => (
  <button type="button" className="m-icon-button m-gallery-close" aria-label={t("close")} title={t("close")} onClick={onClose}><I.Close size={20} /></button>
);

/** The lists' gallery: picking one makes a list of it (args for slackLists.create). */
// A template pressed on its own (the Files tab's row of them) is shown alone,
// without the others beside it.
export function ListTemplates(props: { t: Words; names: Record<string, string>; first?: string; alone?: boolean; onClose: () => void; onPick: (args: Record<string, string>) => void }) {
  const { t } = props;
  const own = useTemplates("list");
  const [chosen, setChosen] = useState(props.first ?? TEMPLATES[0]!.key);
  const ours = TEMPLATES.find((one) => one.key === chosen);
  const made = own.items.find((one) => one.id === chosen);
  const title = ours ? t(ours.title) : made?.title || t("untitledList");
  const use = () => props.onPick(ours ? listOf(t, ours) : { copy_from_list_id: chosen, include_copied_list_records: "true" });
  const pick = (key: string, words: string) => (
    <button key={key} type="button" role="option" aria-selected={chosen === key} onClick={() => setChosen(key)}><span><EmojiWords text={words} /></span></button>
  );
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-gallery m-list-gallery" role="dialog" aria-label={t("templatesWord")} onClick={(event) => event.stopPropagation()}>
        <div className="m-gallery-side" hidden={props.alone}>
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

/** Who last edited a template made here and when (Unix seconds), as its head
 * says it, and whether the reader may edit it: asked as it is shown. */
function useLastEdit(id: string) {
  const [info, setInfo] = useState<{ id: string; by: string; at: number; writes: boolean } | null>(null);
  useEffect(() => {
    if (!id) return;
    let alive = true;
    void callMethod("canvases.info", { canvas_id: id }).then((answer) => {
      if (!alive || !answer.ok) return;
      const canvas = answer.canvas as { updated?: number; updated_by?: string; owner?: string; access?: string };
      setInfo({ id, by: canvas.updated_by || canvas.owner || "", at: Number(canvas.updated ?? 0), writes: canvas.access === "owner" || canvas.access === "write" });
    });
    return () => {
      alive = false;
    };
  }, [id]);
  return info?.id === id ? info : null;
}

/** The canvases' gallery: those made here, then ours, read whole before one is
 * used; onPick has a template made here by its ID, ours by its key. */
export function CanvasTemplates(props: {
  t: Words; names: Record<string, string>; except?: string; first?: string; alone?: boolean; onClose: () => void; onPick: (id: string) => void;
}) {
  const { t } = props;
  const [find, setFind] = useState("");
  const asked = useSoon(find.trim());
  const read = useTemplates("canvas", asked);
  const me = useSignedInID();
  const all = read.items.filter((one) => one.id !== props.except);
  const mine = all.filter((one) => one.user === me);
  const others = all.filter((one) => one.user !== me);
  const ours = CANVAS_TEMPLATES.filter((one) => !asked || t(one.title).toLowerCase().includes(asked.toLowerCase()));
  const keys = [...mine, ...others].map((one) => one.id).concat(ours.map((one) => one.key));
  const [chosen, setChosen] = useState(props.first ?? "");
  // The first of them once those made here are known, so nothing moves under the reader.
  const at = keys.includes(chosen) ? chosen : read.known || all.length > 0 ? (keys[0] ?? "") : "";
  const made = all.find((one) => one.id === at);
  const builtIn = builtInCanvas(at);
  const edit = useLastEdit(made?.id ?? "");
  // Ours pressed on its own (the Files tab's row) reads so there: its name and
  // whose it is in a band along its foot.
  const banner = props.alone ? builtIn : undefined;
  const by = t("templatesMadeBy", { name: t("systemName") });
  const none = read.known && !read.left && !read.why && keys.length === 0;
  const line = (key: string, title: string) => (
    <button key={key} type="button" role="option" aria-selected={key === at} onClick={() => setChosen(key)}>
      <span><EmojiWords text={title} /></span>
    </button>
  );
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-gallery m-canvas-gallery" role="dialog" aria-label={t("canvasTemplates")} onClick={(event) => event.stopPropagation()}>
        <div className="m-gallery-side" hidden={props.alone}>
          <label className="m-gallery-find">
            <I.Search size={16} />
            <input autoFocus value={find} placeholder={t("searchAllTemplates")} onChange={(event) => setFind(event.target.value)} />
          </label>
          <div className="m-gallery-picks" role="listbox" aria-label={t("canvasTemplates")}>
            {mine.length > 0 && <span className="m-gallery-group"><I.Edit size={16} /> {t("myTemplates")}</span>}
            {mine.map((one) => line(one.id, one.title || t("untitled")))}
            {others.length > 0 && <span className="m-gallery-group"><I.Canvas size={16} /> {t("templatesHere")}</span>}
            {others.map((one) => line(one.id, one.title || t("untitled")))}
            <ReadEnd t={t} read={read} words={t("templatesFailed")} />
            {ours.length > 0 && <span className="m-gallery-group"><img src={serviceIconUrl("messenger", 32)} width={16} height={16} alt="" /> {by}</span>}
            {ours.map((one) => line(one.key, t(one.title)))}
            {none && <p className="m-gallery-none">{t(asked ? "noTemplatesFound" : "noTemplates")}</p>}
          </div>
        </div>
        <div className="m-gallery-show">
          <Close t={t} onClose={props.onClose} />
          <div className={`m-gallery-sheet m-gallery-canvas${banner ? " m-gallery-alone" : ""}`}>
            {(made || builtIn) && (
              <>
                {!banner && (
                  <div className="m-gallery-canvas-head">
                    <strong><EmojiWords text={builtIn ? t(builtIn.title) : made?.title || t("untitled")} /></strong>
                    <span>{builtIn ? by : edit ? editedBy(t, props.names[edit.by] ?? edit.by, edit.at) : ""}</span>
                  </div>
                )}
                <div className="m-gallery-canvas-body">
                  <Suspense fallback={<div className="m-older" aria-busy="true" />}>
                    <CanvasRead key={at} t={t} id={at} built={builtIn && { title: t(builtIn.title), html: builtInHTML(t, builtIn) }} />
                  </Suspense>
                </div>
              </>
            )}
          </div>
          {banner ? (
            <div className="m-gallery-banner m-gallery-canvas-banner">
              <div>
                <h2><EmojiWords text={t(banner.title)} /></h2>
                <span className="m-gallery-by"><img src={serviceIconUrl("messenger", 32)} width={15} height={15} alt="" /> {t("galleryBy", { name: t("systemName") })}</span>
              </div>
              <button type="button" className="m-green" onClick={() => props.onPick(banner.key)}>{t("useTemplate")}</button>
            </div>
          ) : (
            <div className="m-gallery-foot">
              {edit?.writes && made && (
                <button type="button" className="m-plain" onClick={() => (props.onClose(), broadcast({ type: "open_canvas", file: made.id }))}>{t("edit")}</button>
              )}
              <button type="button" className="m-green" disabled={!at} onClick={() => at && props.onPick(at)}>{t("useTemplate")}</button>
            </div>
          )}
        </div>
      </div>
    </Over>
  );
}
