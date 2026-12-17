// A picture opened large, as Slack's: over everything on dark, its sender,
// when and its name at the top with ✕; below, turning it, zooming out and
// in (a slider between), downloading it and opening it in a new window.
// ←→ go between the message's pictures; Esc closes.
import { useEffect, useState } from "react";

import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

export function FileViewer(props: { t: Words; language: string; files: ShownFile[]; start: number; sender: string; at?: Date; onClose: () => void }) {
  const { t, files } = props;
  const [at, setAt] = useState(props.start);
  const [zoom, setZoom] = useState(100);
  const [turn, setTurn] = useState(0);
  const file = files[at] ?? files[0]!;
  useEffect(() => {
    const keys = (event: KeyboardEvent) => {
      if (event.key === "Escape") props.onClose();
      if (event.key === "ArrowRight" && at < files.length - 1) (setAt(at + 1), setZoom(100), setTurn(0));
      if (event.key === "ArrowLeft" && at > 0) (setAt(at - 1), setZoom(100), setTurn(0));
    };
    window.addEventListener("keydown", keys);
    return () => window.removeEventListener("keydown", keys);
  }, [at, files.length]);
  const when = props.at ? new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric", ...clockShape() }).format(props.at) : "";
  return (
    <div className="m-viewer" role="dialog" aria-label={file.name}>
      <div className="m-viewer-head">
        <Avatar name={props.sender} size={36} />
        <span className="m-viewer-who">
          <strong>{props.sender}</strong>
          <small>{when ? `${when} – ${file.name}` : file.name}</small>
        </span>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
      </div>
      <div className="m-viewer-stage" onClick={props.onClose}>
        <img src={file.url} alt={file.title} style={{ transform: `rotate(${turn}deg) scale(${zoom / 100})` }} onClick={(event) => event.stopPropagation()} />
      </div>
      <div className="m-viewer-bar">
        <button type="button" className="m-icon-button" aria-label={t("rotate")} title={t("rotate")} onClick={() => setTurn((turn + 90) % 360)}>↻</button>
        <button type="button" className="m-icon-button" aria-label={t("zoomOut")} title={t("zoomOut")} onClick={() => setZoom(Math.max(25, zoom - 25))}>−</button>
        <input type="range" min={25} max={400} step={5} value={zoom} aria-label={t("zoom")} onChange={(event) => setZoom(Number(event.target.value))} />
        <button type="button" className="m-icon-button" aria-label={t("zoomIn")} title={t("zoomIn")} onClick={() => setZoom(Math.min(400, zoom + 25))}>+</button>
        <span className="m-viewer-gap" />
        {files.length > 1 && <span className="m-viewer-count">{at + 1} / {files.length}</span>}
        <a className="m-viewer-button" href={file.download} download={file.name}><I.Download size={16} />{t("download")}</a>
        <a className="m-viewer-button" href={file.url} target="_blank" rel="noreferrer">{t("openInNewWindow")}</a>
      </div>
    </div>
  );
}
