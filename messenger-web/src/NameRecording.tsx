// "이름 기록": how one says one's own name, in one's own voice. In "내 프로필
// 편집", "오디오 클립 기록" records at once — ⓧ lets it go, the sound's moving
// bars and its clock in a box, a ✓ ends it, and ten seconds end it by
// themselves —; what it made, or the one kept, shows as a player (▶, its shape,
// the clock) with ✕ at its corner on hover to take it off. Nothing is kept
// until the profile is saved (saveNameRecording). On the profile, a speaker
// beside the name plays it ("이름 발음 재생").
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { useMedia, Wave } from "./ClipPlayer";
import { devicesClosed } from "./devicesHere";
import * as I from "./icons";
import { clockOf, Recording } from "./recorder";
import type { NameRecording } from "./usersWire.generated";
import type { Words } from "./words";
import "./nameRecording.css";

/** The longest a name recording lasts. */
const LONGEST = 10_000;
const BARS = 24;

/** A recording as a profile carries it; one with a file is new, not kept yet. */
export type NameSound = NameRecording & { file?: File };

export function NameRecordingField({ t, value, onChange, onFailed }: { t: Words; value: NameSound | null; onChange: (next: NameSound | null) => void; onFailed: (why: string) => void }) {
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
  // A new one's address is this page's own, let go once it is no longer shown.
  useEffect(() => () => void (value?.file && URL.revokeObjectURL(value.url)), [value]);
  const begin = async () => {
    if (devicesClosed()) return onFailed(t("huddleNeedsHttps"));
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
    const made = await one.stop("audio_name_pronunciation");
    letGo();
    onChange({ url: URL.createObjectURL(made.file), duration: Math.min(made.duration, LONGEST), samples: made.samples, file: made.file });
  };
  useEffect(() => {
    if (!on) return;
    const timer = window.setInterval(() => {
      const one = recording.current;
      if (!one) return;
      setTime(one.time);
      setLevels(one.latest(BARS));
      if (one.time >= LONGEST) void finish();
    }, 100);
    return () => window.clearInterval(timer);
  }, [on]);

  const label = <span className="m-field-label">{t("nameRecording")}</span>;
  if (on) {
    const most = Math.max(...levels, 0.05);
    return (
      <div className="m-profile-field">
        {label}
        <div className="m-name-recording" role="group" aria-label={t("soundRecorder")}>
          <button type="button" className="m-name-record-cancel" aria-label={t("cancelRecording")} title={t("cancelRecording")} onClick={letGo}><I.Close size={14} /></button>
          <span className="m-name-record-box">
            <span className="m-name-record-bars" aria-hidden="true">
              {Array.from({ length: BARS }, (_, i) => {
                const level = levels[levels.length - BARS + i];
                return <span key={i} className={level === undefined ? undefined : "m-heard"} style={level === undefined ? undefined : { height: `${Math.max(3, Math.round((level / most) * 19))}px` }} />;
              })}
            </span>
            <span role="timer">{clockOf(time)}</span>
          </span>
          <button type="button" className="m-name-record-stop" autoFocus aria-label={t("attachRecording")} title={t("attachRecording")} onClick={() => void finish()}><I.Check size={20} /></button>
        </div>
      </div>
    );
  }
  return (
    <div className="m-profile-field">
      {label}
      {value ? (
        <NameSoundCard t={t} sound={value} onRemove={() => onChange(null)} />
      ) : (
        <button type="button" className="m-outline m-name-record" onClick={() => void begin()}><I.Mic size={20} />{t("recordAudioClip")}</button>
      )}
    </div>
  );
}

function NameSoundCard({ t, sound, onRemove }: { t: Words; sound: NameSound; onRemove: () => void }) {
  const player = useMedia(sound.duration);
  return (
    <div className="m-name-sound" role="group" aria-label={t("nameRecording")}>
      <audio ref={player.media} src={sound.url} preload="metadata" {...player.events} />
      <button type="button" className="m-clip-play" aria-label={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
        {player.on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
      </button>
      <Wave t={t} samples={sound.samples} at={player.at} duration={sound.duration} bars={16} onSeek={player.seek} />
      <span className="m-name-sound-clock">{clockOf(player.at || (player.on ? 0 : sound.duration))}</span>
      <button type="button" className="m-name-sound-remove" aria-label={t("removeAudioClip")} title={t("removeAudioClip")} onClick={onRemove}><I.Close size={12} /></button>
    </div>
  );
}

/** Keeps what the edit window left of the recording: a new one put on, the kept one taken off. */
export async function saveNameRecording(sound: NameSound | null, kept: boolean): Promise<boolean> {
  if (sound?.file) {
    const form = new FormData();
    form.append("file", sound.file);
    form.append("duration", String(Math.round(sound.duration)));
    form.append("samples", JSON.stringify(sound.samples));
    return (await callMethod("users.setNameRecording", form)).ok;
  }
  if (!sound && kept) return (await callMethod("users.deleteNameRecording")).ok;
  return true;
}

// The sound that plays from a profile, one at a time.
let saying: HTMLAudioElement | null = null;

/** The speaker beside a name on its profile: pressed, the name is said; pressed again, it stops. */
export function NamePlay({ t, url }: { t: Words; url: string }) {
  const [on, setOn] = useState(false);
  const sound = useRef<HTMLAudioElement | null>(null);
  useEffect(() => () => sound.current?.pause(), []);
  const press = () => {
    const one = (sound.current ??= new Audio(url));
    if (one.src !== new URL(url, location.href).href) one.src = url;
    if (!one.paused) return one.pause();
    if (saying && saying !== one) saying.pause();
    saying = one;
    one.onplay = () => setOn(true);
    one.onpause = one.onended = () => setOn(false);
    one.currentTime = 0;
    void one.play().catch(() => setOn(false));
  };
  return (
    <button type="button" className={`m-icon-button m-name-play${on ? " m-on" : ""}`} aria-label={t("playNamePronunciation")} title={t("playNamePronunciation")} onClick={press}>
      <I.Speaker size={16} filled={on} />
    </button>
  );
}
