// A file opened large, as Slack's (its frame, ViewerFrame.tsx): a picture —
// turned, zoomed out and in with a slider between, put back as it was —, a
// video that plays, or a document's pages (DocumentStage.tsx); and, between
// them, the message's other files that open so.
import { useState, type ReactNode } from "react";

import { VideoClip } from "./ClipPlayer";
import { OfficeStage, PdfStage } from "./DocumentStage";
import { isPdf, openingOf } from "./fileOpening";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { useFresh } from "./useFresh";
import { ViewerFrame, type ViewerSide } from "./ViewerFrame";
import type { Words } from "./words";

/** Where a picture is zoomed from and to, 100 its own size in the view. */
const LEAST = 100;
const MOST = 400;

export function FileViewer(props: {
  t: Words;
  language: string;
  // The files it goes between, and the one opened.
  files: ShownFile[];
  start: number;
  sender: string;
  at?: Date;
  where?: string;
  // Closed; threaded, with the message's thread read here, which goes with it.
  onClose: (threaded: boolean) => void;
  // Has the message's thread read for the side; none without one.
  onThread?: () => void;
  words: (file: ShownFile) => ReactNode;
  menu: (file: ShownFile) => ReactNode;
  details: (file: ShownFile) => ReactNode;
}) {
  const { t } = props;
  const files = useFresh(props.files);
  const [at, setAt] = useState(props.start);
  const [zoom, setZoom] = useState(LEAST);
  const [turn, setTurn] = useState(0);
  const [side, setSide] = useState<ViewerSide>("");
  const [threaded, setThreaded] = useState(false);
  const file = files[at] ?? files[0]!;
  const opening = openingOf(file);
  const go = (to: number) => (setAt(to), setZoom(LEAST), setTurn(0));
  const moved = zoom !== LEAST || turn !== 0;
  return (
    <ViewerFrame
      t={t}
      language={props.language}
      file={file}
      sender={props.sender}
      at={props.at}
      where={props.where}
      onClose={() => props.onClose(threaded)}
      onBefore={at > 0 ? () => go(at - 1) : undefined}
      onAfter={at < files.length - 1 ? () => go(at + 1) : undefined}
      side={side}
      onSide={(next) => {
        if (next === "thread") (props.onThread?.(), setThreaded(true));
        setSide(next);
      }}
      threaded={Boolean(props.onThread)}
      words={props.words(file)}
      menu={props.menu(file)}
      details={props.details(file)}
      left={opening === "picture" && (
        <>
          <button type="button" className="m-viewer-button" aria-label={t("rotate")} title={t("rotate")} onClick={() => setTurn((turn + 90) % 360)}><I.Rotate size={18} /></button>
          <span className="m-viewer-zoom">
            <button type="button" aria-label={t("zoomOut")} title={t("zoomOut")} disabled={zoom <= LEAST} onClick={() => setZoom(Math.max(LEAST, zoom - 25))}>−</button>
            <input type="range" min={LEAST} max={MOST} step={5} value={zoom} aria-label={t("zoom")} onChange={(event) => setZoom(Number(event.target.value))} />
            <button type="button" aria-label={t("zoomIn")} title={t("zoomIn")} disabled={zoom >= MOST} onClick={() => setZoom(Math.min(MOST, zoom + 25))}>+</button>
          </span>
          {moved && <button type="button" className="m-viewer-button" aria-label={t("zoomReset")} title={t("zoomReset")} onClick={() => (setZoom(LEAST), setTurn(0))}><I.Refresh size={18} /></button>}
        </>
      )}
    >
      {opening === "picture" ? (
        <div className="m-viewer-stage" key={file.id}>
          <img className="m-viewer-glow" src={file.url} alt="" aria-hidden="true" />
          <img className="m-viewer-picture" src={file.url} alt={file.alt || file.title} style={{ transform: `rotate(${turn}deg) scale(${zoom / 100})` }} />
        </div>
      ) : opening === "video" ? (
        <div className="m-viewer-stage" key={file.id}><VideoClip t={t} file={file} /></div>
      ) : isPdf(file) ? (
        <PdfStage key={file.id} t={t} file={file} />
      ) : (
        <OfficeStage key={file.id} t={t} language={props.language} file={file} />
      )}
    </ViewerFrame>
  );
}
