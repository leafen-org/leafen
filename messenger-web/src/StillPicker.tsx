// The window that picks a video's still picture: the video at the moment chosen,
// and under it a strip of five of its pictures to move along. A clip's is picked
// as it is recorded, a video file's from its ⋮ (useVideoStill).
import { useEffect, useRef, useState, type ReactNode } from "react";

import { act, sayCant } from "./act";
import { Over } from "./Confirm";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { stillOf } from "./recorder";
import { upload } from "./useAttachments";
import { whyWords } from "./FailedLine";
import type { Words } from "./words";

export function StillPicker(props: { t: Words; url: string; duration: number; onClose: () => void; onPick: (still: Blob | null) => void }) {
  const { t } = props;
  // A file that didn't say how long it lasts says it once it is read.
  const [read, setRead] = useState(0);
  const duration = props.duration || read;
  const video = useRef<HTMLVideoElement>(null);
  const [at, setAt] = useState(100);
  const [film, setFilm] = useState<string[]>([]);
  useEffect(() => {
    let alive = true;
    if (!duration) return;
    const reader = document.createElement("video");
    reader.muted = true;
    reader.preload = "auto";
    reader.src = props.url;
    const urls: string[] = [];
    reader.onloadeddata = async () => {
      for (let i = 0; i < 5 && alive; i++) {
        const still = await stillOf(reader, ((i + 0.1) / 5) * (duration / 1000));
        if (still) urls.push(URL.createObjectURL(still));
        if (alive) setFilm([...urls]);
      }
    };
    return () => {
      alive = false;
      for (const url of urls) URL.revokeObjectURL(url);
    };
  }, [props.url, duration]);
  useEffect(() => {
    if (video.current) video.current.currentTime = at / 1000;
  }, [at]);
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-still-dialog" role="dialog" aria-label={t("pickStill")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("pickStill")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <video ref={video} src={props.url} muted playsInline preload="auto"
          onLoadedMetadata={(event) => Number.isFinite(event.currentTarget.duration) && setRead(event.currentTarget.duration * 1000)} />
        <div className="m-film">
          {film.map((url) => <img key={url} src={url} alt="" />)}
          <input type="range" min={0} max={duration} step={50} value={at} aria-label={t("pickStill")} onChange={(event) => setAt(Number(event.target.value))} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" onClick={() => video.current && void stillOf(video.current, at / 1000).then(props.onPick)}>{t("pickWord")}</button>
        </div>
      </div>
    </Over>
  );
}

/** Picking the still of a video one put up: what asks for it, and its window. */
export function useVideoStill(t: Words): { ask: (file: ShownFile) => void; window: ReactNode } {
  const [of, setOf] = useState<ShownFile | null>(null);
  const picked = async (file: ShownFile, still: Blob | null) => {
    setOf(null);
    if (!still) return;
    const went = await upload(still, "still.jpg");
    if (!("id" in went)) return sayCant(whyWords(t, went.why));
    await act("files.edit", { file: file.id, thumb: went.id });
  };
  return { ask: setOf, window: of && <StillPicker t={t} url={of.url} duration={of.clip?.duration ?? 0} onClose={() => setOf(null)} onPick={(still) => void picked(of, still)} /> };
}
