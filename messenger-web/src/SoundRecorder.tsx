// "오디오 클립 기록": pressed, it records at once — the box dims, the
// microphone turns to a ✓ that ends it, and a small card over it shows the
// sound as moving bars and the clock, with ✕ to let it go.
import * as I from "./icons";
import { clockOf } from "./recorder";
import type { ClipFacts } from "./useAttachments";
import { barHeights, useSoundRecording } from "./useSoundRecording";
import type { Words } from "./words";

export function SoundRecorder({ t, onDone, onFailed }: { t: Words; onDone: (file: File, facts: ClipFacts) => void; onFailed: (why: string) => void }) {
  const { on, time, levels, begin, finish, letGo } = useSoundRecording({ t, onDone, onFailed });
  if (!on) {
    return <button type="button" className="m-icon-button" aria-label={t("audioClip")} title={t("audioClip")} onClick={() => void begin()}><I.Mic size={18} /></button>;
  }
  return (
    <span className="m-menu-holder m-sound-recorder" role="dialog" aria-label={t("soundRecorder")}>
      <span className="m-sound-card">
        <span className="m-wave" aria-hidden="true">
          {barHeights(levels).map((height, i) => <span key={i} className="m-played" style={{ height }} />)}
        </span>
        <span role="timer">{clockOf(time)}</span>
        <button type="button" className="m-sound-cancel" aria-label={t("cancelRecording")} title={t("cancelRecording")} onClick={letGo}><I.Close size={12} /></button>
      </span>
      <button type="button" className="m-sound-stop" autoFocus aria-label={t("stopRecording")} title={t("stopRecording")} onClick={() => void finish()}><I.Check size={18} /></button>
    </span>
  );
}
