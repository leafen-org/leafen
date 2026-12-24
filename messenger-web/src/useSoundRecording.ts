// A sound recorded from the microphone, begun as asked and ended or let go
// of: its clock and its latest loudness while it goes on, and the clip it
// makes — what the message box's recorder and a canvas's show each their way.
import { useEffect, useRef, useState } from "react";

import { devicesClosed } from "./devicesHere";
import { CLIP_MOST, Recording } from "./recorder";
import type { ClipFacts } from "./useAttachments";
import type { Words } from "./words";

/** The bars a recorder shows of the sound as it is made. */
export const BARS = 24;

export function useSoundRecording({ t, onDone, onFailed }: { t: Words; onDone: (file: File, facts: ClipFacts) => void; onFailed: (why: string) => void }) {
  const [on, setOn] = useState(false);
  const [time, setTime] = useState(0);
  const [levels, setLevels] = useState<number[]>([]);
  const recording = useRef<Recording | null>(null);
  const stream = useRef<MediaStream | null>(null);
  // Gone before the browser gave the microphone: what comes is let go at once.
  const gone = useRef(false);

  const letGo = () => {
    recording.current?.drop();
    recording.current = null;
    stream.current?.getTracks().forEach((track) => track.stop());
    stream.current = null;
    setOn(false);
    setTime(0);
    setLevels([]);
  };
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
      letGo();
    };
  }, []);
  const begin = async () => {
    if (devicesClosed()) return onFailed(t("huddleNeedsHttps"));
    try {
      const given = await navigator.mediaDevices.getUserMedia({ audio: true });
      if (gone.current) return given.getTracks().forEach((track) => track.stop());
      stream.current = given;
    } catch {
      if (!gone.current) onFailed(t("noMicrophone"));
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
  return { on, time, levels, begin, finish, letGo };
}

/** The sound's last moments as moving bars. */
export function barHeights(levels: number[]): string[] {
  const most = Math.max(...levels, 0.05);
  return Array.from({ length: BARS }, (_, i) => `${Math.max(14, ((levels[levels.length - BARS + i] ?? 0) / most) * 100)}%`);
}
