// A picture's file details, as Slack's "파일 세부정보 편집": the picture on
// the left (turned and zoomed to look at it), its name and its description —
// its alt text, what it shows in words — on the right, kept on `완료`. After a
// message went with pictures that said nothing, the same window asks for each
// one's description in turn (`다음`, then `완료`). Any other file's has its
// name alone.
import { useState } from "react";

import { Over } from "./Confirm";
import * as I from "./icons";
import type { Words } from "./words";

export function FileDetails(o: {
  t: Words;
  picture: string;
  name: string;
  alt: string;
  // Without a name to change: a picture already sent.
  named?: boolean;
  // One more waits after this one.
  more?: boolean;
  onDone: (details: { name: string; alt: string }) => void;
  onClose: () => void;
}) {
  const { t } = o;
  const [name, setName] = useState(o.name);
  const [alt, setAlt] = useState(o.alt);
  const [turn, setTurn] = useState(0);
  const [zoom, setZoom] = useState(100);
  return (
    <Over onClose={o.onClose}>
      <form className="m-modal m-file-details" role="dialog" aria-label={t("fileDetails")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), o.onDone({ name: name.trim() || o.name, alt: alt.trim() }))}>
        <div className="m-dialog-head">
          <h2>{t("fileDetails")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-file-details-body">
          <div className="m-file-details-look">
            <div className="m-file-details-picture">
              <img src={o.picture} alt={alt || name} style={{ transform: `rotate(${turn}deg) scale(${zoom / 100})` }} />
            </div>
            <div className="m-file-details-tools">
              <button type="button" className="m-icon-button" aria-label={t("rotate")} title={t("rotate")} onClick={() => setTurn((turn + 90) % 360)}>↻</button>
              <span className="m-file-details-zoom">
                <button type="button" className="m-icon-button" aria-label={t("zoomOut")} onClick={() => setZoom(Math.max(50, zoom - 25))}>−</button>
                <input type="range" min={50} max={300} step={25} value={zoom} aria-label={t("zoom")} onChange={(event) => setZoom(Number(event.target.value))} />
                <button type="button" className="m-icon-button" aria-label={t("zoomIn")} onClick={() => setZoom(Math.min(300, zoom + 25))}>+</button>
              </span>
            </div>
          </div>
          <div className="m-file-details-fields">
            {o.named !== false && (
              <label className="m-app-field">
                <span>{t("fileName")}</span>
                <input value={name} maxLength={255} autoFocus onChange={(event) => setName(event.target.value)} />
              </label>
            )}
            <label className="m-app-field">
              <span>{t("fileDescription")}</span>
              <small className="m-dim">{t("fileDescriptionHelp")}</small>
              <textarea value={alt} maxLength={1000} autoFocus={o.named === false} placeholder={t("fileDescriptionExample")} onChange={(event) => setAlt(event.target.value)} />
            </label>
          </div>
        </div>
        <div className="m-dialog-foot">
          <button type="submit" className="m-green">{t(o.more ? "next" : "done")}</button>
        </div>
      </form>
    </Over>
  );
}

/** Any other file's details, as Slack's "파일 세부정보 편집" of a PDF: its name alone, kept on `완료`. */
export function FileNameDetails(o: { t: Words; name: string; onDone: (name: string) => void; onClose: () => void }) {
  const { t } = o;
  const [name, setName] = useState(o.name);
  return (
    <Over onClose={o.onClose}>
      <form className="m-modal m-file-name-details" role="dialog" aria-label={t("fileDetails")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), name.trim() ? o.onDone(name.trim()) : o.onClose())}>
        <div className="m-dialog-head">
          <h2>{t("fileDetails")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-app-field">
          <span>{t("fileName")}</span>
          <input value={name} maxLength={255} autoFocus onChange={(event) => setName(event.target.value)} />
        </label>
        <div className="m-dialog-foot">
          <button type="submit" className="m-green">{t("done")}</button>
        </div>
      </form>
    </Over>
  );
}
