// "오디오 클립 기록", as Slack's: pressed, it records at once — the box
// dims, the microphone turns to a ✓ that ends it, and a small card over it
// shows the sound as moving bars and the clock, with ✕ to let it go.
import { useEffect, useRef, useState } from "react";

import * as I from "./icons";
import { CLIP_MOST, clockOf, Recording } from "./recorder";
import type { ClipFacts } from "./useAttachments";
import type { Words } from "./words";

const BARS = 24;

export function SoundRecorder({ t, onDone, onFailed }: { t: Words; onDone: (file: File, facts: ClipFacts) => void; onFailed: (why: string) => void }) {
  const [on, setOn] = useState(false);
  const [time, setTime] = useState(0);
  const [levels, setLevels] = useState<number[]>([]);
  const recording = useRef<Recording | null>(null);
  const stream = useRef<MediaStream | null>(null);

  const letGo = () => {
    recording.current?.drop();
    recording.current = null;
    stream.current?.getTracks().forEach((track) => track.stop());
    stream.current = null;
    setOn(false);
    setTime(0);
    setLevels([]);
  };
  useEffect(() => letGo, []);
  const begin = async () => {
    try {
      stream.current = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch {
      onFailed(t("noMicrophone"));
      return;
    }
    recording.current = new Recording(stream.current, false);
    recording.current.start();
    setOn(true);
  };
  const finish = async () => {
    const one = recording.current;
    if (!one) return;
    recording.current = null;
    const made = await one.stop(t("audioClipName"));
    letGo();
    onDone(made.file, { kind: "audio", duration: made.duration, samples: made.samples });
  };
  useEffect(() => {
    if (!on) return;
    const timer = window.setInterval(() => {
      const one = recording.current;
      if (!one) return;
      setTime(one.time);
      setLevels(one.latest(BARS));
      if (one.time >= CLIP_MOST) void finish();
    }, 100);
    return () => window.clearInterval(timer);
  }, [on]);

  if (!on) {
    return <button type="button" className="m-icon-button" aria-label={t("audioClip")} title={t("audioClip")} onClick={() => void begin()}><I.Mic size={18} /></button>;
  }
  const most = Math.max(...levels, 0.05);
  return (
    <span className="m-menu-holder m-sound-recorder" role="dialog" aria-label={t("soundRecorder")}>
      <span className="m-sound-card">
        <span className="m-wave" aria-hidden="true">
          {Array.from({ length: BARS }, (_, i) => (
            <span key={i} className="m-played" style={{ height: `${Math.max(14, ((levels[levels.length - BARS + i] ?? 0) / most) * 100)}%` }} />
          ))}
        </span>
        <span role="timer">{clockOf(time)}</span>
        <button type="button" className="m-sound-cancel" aria-label={t("cancelRecording")} title={t("cancelRecording")} onClick={letGo}><I.Close size={12} /></button>
      </span>
      <button type="button" className="m-sound-stop" autoFocus aria-label={t("stopRecording")} title={t("stopRecording")} onClick={() => void finish()}><I.Check size={18} /></button>
    </span>
  );
}
