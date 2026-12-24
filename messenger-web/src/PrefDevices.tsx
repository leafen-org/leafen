// 환경설정 › 오디오 및 비디오's devices: the camera, its preview beside the one
// picked; the microphone, how loud it hears now and its gain and noise; the
// speaker, tried with a few notes. Nothing is asked of the browser here: a
// device this browser wasn't allowed yet reads as unknown, the preview stays
// dark and the level still, until a huddle has asked.
import { useEffect, useRef, useState } from "react";

import { within } from "@leafen/shared-web/withinTime";

import { devicesClosed } from "./devicesHere";
import { picks, type Picks } from "./huddle/picks";
import { keep } from "./kept";
import { PrefTick } from "./prefParts";
import { ringIn } from "./ringSounds";
import { SelectField } from "./SelectField";
import type { Words } from "./words";

const UNKNOWN = "unknown:";
// How many steps the level shows.
const STEPS = 15;

/** Whether the browser lets this page use a device without asking. */
async function allowed(name: "camera" | "microphone"): Promise<boolean> {
  try {
    return (await within(navigator.permissions.query({ name: name as PermissionName }), 3_000, "The browser didn't say what is allowed.")).state === "granted";
  } catch {
    return false;
  }
}

function useDevices(): MediaDeviceInfo[] {
  const [devices, setDevices] = useState<MediaDeviceInfo[]>([]);
  useEffect(() => {
    let alive = true;
    const read = () => void navigator.mediaDevices?.enumerateDevices().then((all) => alive && setDevices(all));
    read();
    navigator.mediaDevices?.addEventListener("devicechange", read);
    return () => {
      alive = false;
      navigator.mediaDevices?.removeEventListener("devicechange", read);
    };
  }, []);
  return devices;
}

/** The devices of a kind to pick from, each by its name or as unknown. */
function DevicePick(o: { t: Words; label: string; which: keyof Picks; kind: MediaDeviceKind; devices: MediaDeviceInfo[] }) {
  const [picked, setPicked] = useState(picks);
  const here = o.devices.filter((one) => one.kind === o.kind);
  if (here.length === 0) return null;
  const options = here.map((one, at) => ({ value: one.deviceId || `${UNKNOWN}${at}`, label: one.label || o.t("unknownDevice") }));
  const value = options.some((one) => one.value === picked[o.which]) ? picked[o.which]! : options[0]!.value;
  return (
    <div className="m-preferences-pick m-wide m-pref-device">
      <SelectField label={o.label} value={value} options={options} onChange={(id) => {
        if (id.startsWith(UNKNOWN)) return;
        keep(`huddle_${o.which}`, id);
        setPicked(picks());
      }} />
    </div>
  );
}

/** The camera picked, seen, where the browser already allows it. */
function CameraPreview() {
  const video = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    let stream: MediaStream | null = null;
    let gone = false;
    void allowed("camera").then((yes) => {
      if (!yes || gone) return;
      const camera = picks().camera;
      void navigator.mediaDevices.getUserMedia({ video: camera ? { deviceId: { ideal: camera } } : true }).then((taken) => {
        if (gone) return taken.getTracks().forEach((one) => one.stop());
        stream = taken;
        if (video.current) video.current.srcObject = taken;
      }, () => undefined);
    });
    return () => {
      gone = true;
      stream?.getTracks().forEach((one) => one.stop());
    };
  }, []);
  return <video ref={video} className="m-pref-camera" autoPlay muted playsInline aria-hidden="true" />;
}

/** 입력 수준: how loud the microphone picked hears now, in steps, while the
 * part is open — still where the browser doesn't allow it yet. */
function MicLevel({ t }: { t: Words }) {
  const [level, setLevel] = useState(0);
  useEffect(() => {
    let stream: MediaStream | null = null;
    let context: AudioContext | null = null;
    let frame = 0;
    let gone = false;
    void allowed("microphone").then((yes) => {
      if (!yes || gone) return;
      const mic = picks().mic;
      void navigator.mediaDevices.getUserMedia({ audio: mic ? { deviceId: { ideal: mic } } : true }).then((taken) => {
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
    });
    return () => {
      gone = true;
      cancelAnimationFrame(frame);
      stream?.getTracks().forEach((one) => one.stop());
      void context?.close();
    };
  }, []);
  const lit = Math.round(level * STEPS);
  return (
    <div className="m-mic-level">
      <span>{t("prefInputLevel")}</span>
      <span className="m-mic-steps" role="meter" aria-label={t("prefInputLevel")} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(level * 100)}>
        {Array.from({ length: STEPS }, (_, at) => <span key={at} className={at < lit ? "m-lit" : undefined} />)}
      </span>
    </div>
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

export function PrefDevices({ t }: { t: Words }) {
  const devices = useDevices();
  return (
    <>
      {devicesClosed() && <p className="m-preferences-note">{t("huddleNeedsHttps")}</p>}
      <h3>{t("huddleCameraPick")}</h3>
      <DevicePick t={t} label={t("huddleCameraPick")} which="camera" kind="videoinput" devices={devices} />
      <CameraPreview />
      <hr className="m-preferences-line" />
      <h3>{t("huddleMicPick")}</h3>
      <DevicePick t={t} label={t("huddleMicPick")} which="mic" kind="audioinput" devices={devices} />
      <MicLevel t={t} />
      <div className="m-pref-ticks">
        <PrefTick name="huddle_auto_gain" byDefault words={t("prefAutoGain")} />
        <PrefTick name="huddle_noise" byDefault words={t("prefNoise")} />
      </div>
      <h3>{t("huddleSpeakerPick")}</h3>
      <DevicePick t={t} label={t("huddleSpeakerPick")} which="speaker" kind="audiooutput" devices={devices} />
      <button type="button" className="m-outline m-small m-pref-gap" onClick={() => void trySpeaker()}>{t("prefTestSpeaker")}</button>
    </>
  );
}
