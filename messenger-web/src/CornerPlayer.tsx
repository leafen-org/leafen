// The sound or the video at the corner of the window (corner.ts), whatever the
// reader goes on to: its controls as in its message, a way back to that message,
// and ✕, both of which hand it back to its message where it is.
import { useEffect, useRef } from "react";

import { AudioClip, SoundFile, VideoClip } from "./ClipPlayer";
import { letGoOfCorner, playingOf, useCorner, type Held } from "./corner";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import type { Words } from "./words";
import "./cornerPlayer.css";

export function CornerPlayer({ t }: { t: Words }) {
  const held = useCorner();
  useLive((event) => {
    if (event.type === "file_deleted" && event.file_id === held?.file.id) letGoOfCorner();
  });
  return held && <Holding key={held.file.id} t={t} held={held} />;
}

function Holding({ t, held }: { t: Words; held: Held }) {
  const { file, from } = held;
  const box = useRef<HTMLDivElement>(null);
  // Its keys are heard as it is held.
  useEffect(() => box.current?.focus({ preventScroll: true }), []);
  const letGo = (on: boolean) => {
    const one = box.current?.querySelector<HTMLMediaElement>("audio, video");
    letGoOfCorner(one ? { ...playingOf(one), on: on && !one.paused } : undefined);
  };
  const large = file.clip?.kind === "video" || (!file.clip && !file.mimetype.startsWith("audio/"));
  const tools = (
    <span className="m-corner-tools">
      <button type="button" className="m-icon-button" aria-label={t("openMessage")} title={t("openMessage")}
        onClick={() => (letGo(true), broadcast({ type: "open_message", ...from }))}><I.ToChannel size={18} /></button>
      <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => letGo(false)}><I.Close size={18} /></button>
    </span>
  );
  return (
    <div ref={box} className={large ? "m-corner m-corner-video" : "m-corner"} role="region" aria-label={file.title || file.name} tabIndex={-1}>
      {large ? <VideoClip t={t} file={file} tools={tools} onOpen={held.onOpen} begin={held} />
        : file.clip ? <AudioClip t={t} file={file} tools={tools} begin={held} />
        : <SoundFile t={t} file={file} tools={tools} more={null} begin={held} />}
    </div>
  );
}
