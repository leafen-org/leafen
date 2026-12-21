// 환경설정 › 오디오 및 비디오, as Slack's: the camera, microphone and speaker
// a huddle takes on this computer, how loud the microphone hears now, its
// gain and noise, the speaker tried; a playing video pinned to a corner;
// joining a huddle muted, warned before a large one, blurred, previewed;
// huddles' motion; music while alone in one and how soon, and being asked
// after 20 minutes. Slack's captions are left out: Leafen keeps no speech
// model of its own.
import { useEffect, useState } from "react";

import { Devices } from "./huddle/Devices";
import { picks } from "./huddle/call";
import { setMyPref, useMyPref } from "./myPrefs";
import { PrefTick } from "./prefParts";
import { ringIn } from "./ringSounds";
import { SelectField } from "./SelectField";
import type { Words } from "./words";

function Tick(o: { name: string; byDefault: boolean; words: string }) {
  const value = useMyPref(o.name);
  const on = value === "" ? o.byDefault : value === "true";
  return (
    <label className="m-preferences-choice">
      <input type="checkbox" checked={on} onChange={() => void setMyPref(o.name, !on === o.byDefault ? "" : String(!on))} />
      <span>{o.words}</span>
    </label>
  );
}

/** The microphone asked for once and let go: a browser names its devices after. */
const ask = () =>
  navigator.mediaDevices?.getUserMedia({ audio: true }).then(
    (stream) => stream.getTracks().forEach((one) => one.stop()),
    () => undefined,
  ) ?? Promise.resolve();

/** "음악 재생 [1분 후 ▾]": music while alone in a huddle, and how soon. */
function MusicAfter({ t }: { t: Words }) {
  const after = useMyPref("huddle_music_after");
  return (
    <>
      <Tick name="huddle_music" byDefault words={t("prefHuddleMusic")} />
      <div className="m-pref-music">
        <SelectField label={t("prefHuddleMusic")} value={after} onChange={(value) => void setMyPref("huddle_music_after", value)}
          options={[{ value: "now", label: t("prefMusicNow") }, { value: "30s", label: t("prefMusic30s") }, { value: "", label: t("prefMusic1m") }]} />
      </div>
    </>
  );
}

export function AudioPreferences({ t }: { t: Words }) {
  // Asked for the devices' names (a browser names them once one is allowed).
  const [known, setKnown] = useState(false);
  return (
    <section>
      <h3>{t("prefDevices")}</h3>
      <Devices t={t} known={known} onPick={() => undefined} />
      {!known && (
        <button type="button" className="m-plain m-small" onClick={() => void ask().then(() => setKnown(true))}>
          {t("prefDevicesName")}
        </button>
      )}
      {known && <MicLevel t={t} />}
      <Tick name="huddle_auto_gain" byDefault words={t("prefAutoGain")} />
      <Tick name="huddle_noise" byDefault words={t("prefNoise")} />
      <button type="button" className="m-outline m-small m-pref-gap" onClick={() => void trySpeaker()}>{t("prefTestSpeaker")}</button>
      <hr className="m-preferences-line" />
      <h3>{t("prefMediaPlaying")}</h3>
      <Tick name="media_corner" byDefault words={t("prefMediaCorner")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefJoiningHuddle")}</h3>
      <Tick name="huddle_join_muted" byDefault={false} words={t("prefJoinMuted")} />
      <Tick name="huddle_large_warn" byDefault words={t("prefHuddleLarge")} />
      <PrefTick name="huddle_blur" byDefault={false} words={t("prefHuddleBlur")} />
      <Tick name="huddle_preview" byDefault words={t("prefHuddlePreview")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefHuddleMotion")}</h3>
      <Tick name="huddle_motion" byDefault words={t("prefHuddleMotionTick")} />
      <hr className="m-preferences-line" />
      <h3>{t("prefHuddleAlone")}</h3>
      <MusicAfter t={t} />
      <Tick name="huddle_leave_ask" byDefault words={t("prefHuddleLeaveAsk")} />
    </section>
  );
}

/** 테스트 스피커: a few notes through the speaker picked for huddles. */
async function trySpeaker() {
  const context = new AudioContext();
  const speaker = picks().speaker;
  if (speaker) await (context as AudioContext & { setSinkId?: (id: string) => Promise<void> }).setSinkId?.(speaker).catch(() => undefined);
  await context.resume();
  ringIn(context, "here");
  setTimeout(() => void context.close(), 1500);
}

/** 입력 수준: how loud the microphone picked hears now, as a bar, while the
 * part is open. */
function MicLevel({ t }: { t: Words }) {
  const [level, setLevel] = useState(0);
  useEffect(() => {
    let stream: MediaStream | null = null;
    let context: AudioContext | null = null;
    let frame = 0;
    let gone = false;
    const mic = picks().mic;
    void navigator.mediaDevices?.getUserMedia({ audio: mic ? { deviceId: { ideal: mic } } : true }).then((taken) => {
      if (gone) return taken.getTracks().forEach((one) => one.stop());
      stream = taken;
      context = new AudioContext();
      const listen = context.createAnalyser();
      listen.fftSize = 512;
      context.createMediaStreamSource(taken).connect(listen);
      const samples = new Float32Array(listen.fftSize);
      const read = () => {
        listen.getFloatTimeDomainData(samples);
        let sum = 0;
        for (const one of samples) sum += one * one;
        setLevel(Math.min(1, Math.sqrt(sum / samples.length) * 4));
        frame = requestAnimationFrame(read);
      };
      read();
    }, () => undefined);
    return () => {
      gone = true;
      cancelAnimationFrame(frame);
      stream?.getTracks().forEach((one) => one.stop());
      void context?.close();
    };
  }, []);
  return (
    <div className="m-mic-level">
      <span>{t("prefInputLevel")}</span>
      <span className="m-mic-bar" role="meter" aria-label={t("prefInputLevel")} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(level * 100)}>
        <span style={{ inlineSize: `${Math.round(level * 100)}%` }} />
      </span>
    </div>
  );
}
