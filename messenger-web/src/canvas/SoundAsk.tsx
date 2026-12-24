// "오디오 클립 기록" in a canvas: it records at once, a small window in the
// middle of the dimmed page showing the sound as moving bars and the clock,
// with ✕ to let it go and ✓ to put it in the canvas.
import { useEffect } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import { clockOf } from "../recorder";
import type { ClipFacts } from "../useAttachments";
import { barHeights, useSoundRecording } from "../useSoundRecording";
import type { Words } from "../words";

export function SoundAsk(props: { t: Words; onClose: () => void; onDone: (file: File, facts: ClipFacts) => void; onFailed: (why: string) => void }) {
  const { t, onClose } = props;
  const { time, levels, begin, finish } = useSoundRecording({ t, onDone: (file, facts) => (onClose(), props.onDone(file, facts)), onFailed: (why) => (onClose(), props.onFailed(why)) });
  useEffect(() => void begin(), []);
  return (
    // A press beside it doesn't let a recording go.
    <Over onClose={() => undefined}>
      <div className="m-canvas-sound" role="dialog" aria-label={t("soundRecorder")} onClick={(event) => event.stopPropagation()}>
        <span className="m-wave" aria-hidden="true">
          {barHeights(levels).map((height, i) => <span key={i} className="m-played" style={{ height }} />)}
        </span>
        <span role="timer">{clockOf(time)}</span>
        <button type="button" aria-label={t("cancelRecording")} title={t("cancelRecording")} onClick={onClose}><I.Close size={14} /></button>
        <button type="button" className="m-canvas-sound-stop" aria-label={t("stopRecording")} title={t("stopRecording")} onClick={() => void finish()}><I.Check size={18} /></button>
      </div>
    </Over>
  );
}
