// "비디오 클립 기록", as Slack's: the camera's picture (mirrored, as one
// sees oneself) with its camera, microphone and device buttons; a video to
// upload instead, a screen to share, and recording — three seconds' notice,
// then up to five minutes, paused and gone on with — and what was recorded
// to look at again, start over, pick a still of, download or put in the box.
import { useCallback, useEffect, useRef, useState } from "react";

import { ClipBackdrop } from "./ClipBackdrop";
import { Over } from "./Confirm";
import { cameraWith, huddleBackdrop, type Backdrop } from "./huddle/background";
import * as I from "./icons";
import { CLIP_MOST, clockOf, Recording, Stage, stillOf, type Recorded } from "./recorder";
import { initials } from "./ui";
import type { ClipFacts } from "./useAttachments";
import type { Words } from "./words";

type Step = "ready" | "counting" | "recording" | "review";
const CAMERA_KEY = "leafen-messenger-camera";
const MICROPHONE_KEY = "leafen-messenger-microphone";

function kept(name: string): string {
  try {
    return localStorage.getItem(name) ?? "";
  } catch {
    return "";
  }
}
const stopAll = (stream: MediaStream | null) => stream?.getTracks().forEach((track) => track.stop());

export function ClipRecorder(props: { t: Words; me: { name: string; photo?: string }; onClose: () => void; onDone: (file: File, facts: ClipFacts) => void }) {
  const { t } = props;
  const [step, setStep] = useState<Step>("ready");
  const [camera, setCamera] = useState<MediaStream | null>(null);
  const [sound, setSound] = useState<MediaStream | null>(null);
  const [screen, setScreen] = useState<MediaStream | null>(null);
  const [devices, setDevices] = useState<MediaDeviceInfo[]>([]);
  const [choosing, setChoosing] = useState(false);
  const [noAccess, setNoAccess] = useState(false);
  const [count, setCount] = useState(3);
  const [time, setTime] = useState(0);
  const [paused, setPaused] = useState(false);
  const [made, setMade] = useState<(Recorded & { url: string }) | null>(null);
  const stage = useRef<Stage | null>(null);
  const recording = useRef<Recording | null>(null);
  // One sound track for the whole recording: the microphone and the shared
  // screen's sound are mixed into it as they come and go.
  const mixer = useRef<{ context: AudioContext; out: MediaStreamAudioDestinationNode } | null>(null);
  const held = useRef<(MediaStream | null)[]>([]);
  held.current = [camera, sound, screen];
  const preview = useRef<HTMLCanvasElement>(null);
  // What stands behind the person: at first as in a huddle (환경설정 › 오디오 및 비디오), then as the ✧ says.
  const [backdrop, setBackdrop] = useState<Backdrop>(huddleBackdrop);
  const behind = useRef(backdrop);

  const listDevices = useCallback(() => void navigator.mediaDevices?.enumerateDevices().then(setDevices, () => undefined), []);
  const open = useCallback(
    async (what: "camera" | "microphone", device = kept(what === "camera" ? CAMERA_KEY : MICROPHONE_KEY)) => {
      const wanted = device ? { deviceId: { ideal: device } } : true;
      try {
        const stream = what === "camera" ? await cameraWith(wanted === true ? {} : wanted, behind.current) : await navigator.mediaDevices.getUserMedia({ audio: wanted });
        (what === "camera" ? setCamera : setSound)((before) => (stopAll(before), stream));
        listDevices();
        return true;
      } catch {
        return false;
      }
    },
    [listDevices],
  );
  useEffect(() => {
    const colors = getComputedStyle(document.documentElement);
    stage.current = new Stage({ ground: colors.getPropertyValue("--m-raised").trim(), text: colors.getPropertyValue("--m-text").trim() }, initials(props.me.name));
    stage.current.setPhoto(props.me.photo);
    void Promise.all([open("camera"), open("microphone")]).then(([seen, heard]) => setNoAccess(!seen && !heard));
    return () => {
      for (const stream of held.current) stopAll(stream);
      recording.current?.drop();
      stage.current?.drop();
      void mixer.current?.context.close();
      if (typeof behind.current === "object") URL.revokeObjectURL(behind.current.image);
    };
  }, [open]);
  useEffect(() => stage.current?.setCamera(camera), [camera]);
  useEffect(() => stage.current?.setScreen(screen), [screen]);
  // What is being recorded, drawn on the window too.
  useEffect(() => {
    if (step === "review") return;
    let frame = 0;
    const draw = () => {
      const canvas = preview.current;
      if (canvas && stage.current) canvas.getContext("2d")?.drawImage(stage.current.canvas, 0, 0, canvas.width, canvas.height);
      frame = requestAnimationFrame(draw);
    };
    draw();
    return () => cancelAnimationFrame(frame);
  }, [step]);
  useEffect(() => {
    if (!mixer.current) return;
    const { context, out } = mixer.current;
    const sources = [sound, screen].flatMap((stream) => (stream && stream.getAudioTracks().length > 0 ? [context.createMediaStreamSource(stream)] : []));
    for (const source of sources) source.connect(out);
    return () => sources.forEach((source) => source.disconnect());
  }, [sound, screen, step]);

  const changeBehind = (next: Backdrop) => {
    behind.current = next;
    setBackdrop(next);
    if (camera) void open("camera");
  };
  const toggle = (what: "camera" | "microphone") => {
    const [stream, set] = what === "camera" ? ([camera, setCamera] as const) : ([sound, setSound] as const);
    if (stream) {
      stopAll(stream);
      set(null);
    } else void open(what).then((got) => got || setNoAccess(true));
  };
  const share = async () => {
    if (screen) {
      stopAll(screen);
      setScreen(null);
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: true });
      stream.getVideoTracks()[0]?.addEventListener("ended", () => setScreen(null));
      setScreen(stream);
    } catch {
      // Not shared after all.
    }
  };

  const begin = () => {
    if (!stage.current) return;
    const context = new AudioContext();
    mixer.current = { context, out: context.createMediaStreamDestination() };
    const stream = new MediaStream([...stage.current.stream().getVideoTracks(), ...mixer.current.out.stream.getAudioTracks()]);
    recording.current = new Recording(stream, true);
    recording.current.start();
    setStep("recording");
  };
  useEffect(() => {
    if (step !== "counting") return;
    if (count === 0) {
      begin();
      return;
    }
    const timer = window.setTimeout(() => setCount(count - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [step, count]);
  const finish = async () => {
    const one = recording.current;
    if (!one) return;
    recording.current = null;
    const recorded = await one.stop(t("videoClipName"));
    for (const stream of held.current) stopAll(stream);
    setCamera(null);
    setSound(null);
    setScreen(null);
    setMade({ ...recorded, url: URL.createObjectURL(recorded.file) });
    setStep("review");
  };
  useEffect(() => {
    if (step !== "recording") return;
    const timer = window.setInterval(() => {
      const now = recording.current?.time ?? 0;
      setTime(now);
      if (now >= CLIP_MOST) void finish();
    }, 200);
    return () => window.clearInterval(timer);
  }, [step]);
  const again = () => {
    if (made) URL.revokeObjectURL(made.url);
    setMade(null);
    setTime(0);
    setPaused(false);
    setStep("ready");
    void open("camera");
    void open("microphone");
  };
  const uploaded = async (file: File) => {
    const url = URL.createObjectURL(file);
    const video = document.createElement("video");
    video.src = url;
    const duration = await new Promise<number>((resolve) => {
      video.onloadedmetadata = () => resolve(video.duration * 1000);
      video.onerror = () => resolve(0);
    });
    for (const stream of held.current) stopAll(stream);
    setMade({ file, url, samples: [], duration: Number.isFinite(duration) ? Math.min(duration, CLIP_MOST) : 0 });
    setStep("review");
  };

  const picks = (kind: MediaDeviceKind, name: string, current: MediaStream | null) => (
    <label className="m-clip-device">
      <span>{t(kind === "videoinput" ? "cameraWord" : "microphoneWord")}</span>
      <select
        value={current?.getTracks()[0]?.getSettings().deviceId ?? kept(name)}
        onChange={(event) => {
          try {
            localStorage.setItem(name, event.target.value);
          } catch {
            // Used now, and the first one next time.
          }
          void open(kind === "videoinput" ? "camera" : "microphone", event.target.value);
        }}
      >
        {devices.filter((one) => one.kind === kind).map((one) => <option key={one.deviceId} value={one.deviceId}>{one.label || t("deviceWord")}</option>)}
      </select>
    </label>
  );
  const ready = step === "ready";
  return (
    <Over onClose={() => undefined}>
      <div className={`m-modal m-clip-dialog m-clip-${step}`} role="dialog" aria-label={t("clip")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{ready ? t("clip") : ""}</h2>
          <span className="m-clip-head-end">
            {step === "review" && <button type="button" className="m-clip-quiet" onClick={again}><I.History size={18} /> {t("startOver")}</button>}
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={20} /></button>
          </span>
        </div>
        {step === "review" && made ? (
          <Review
            t={t}
            made={made}
            onDone={(still) => {
              props.onDone(made.file, { kind: "video", duration: made.duration, samples: made.samples, still });
              props.onClose();
            }}
          />
        ) : (
          <>
            <div className="m-clip-view">
              {ready && noAccess && (
                <div className="m-clip-warning" role="alert">
                  <strong>{t("noDevices")}</strong>
                  <span>{t("noDevicesHelp")}</span>
                  <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setNoAccess(false)}><I.Close size={14} /></button>
                </div>
              )}
              <div className={`m-clip-picture${camera && !screen ? " m-mirrored" : ""}`}>
                <canvas ref={preview} width={960} height={540} />
                {step === "counting" && <strong className="m-clip-count" role="status">{t("recordingIn", { seconds: count })}</strong>}
                {step !== "counting" && (
                  <div className="m-clip-buttons">
                    <button type="button" className={camera ? "" : "m-off"} aria-pressed={Boolean(camera)} aria-label={t(camera ? "cameraOff" : "cameraOn")} title={t(camera ? "cameraOff" : "cameraOn")} onClick={() => toggle("camera")}>
                      <I.Video size={18} />
                    </button>
                    <button type="button" className={sound ? "" : "m-off"} aria-pressed={Boolean(sound)} aria-label={t(sound ? "microphoneOff" : "microphoneOn")} title={t(sound ? "microphoneOff" : "microphoneOn")} onClick={() => toggle("microphone")}>
                      <I.Mic size={18} />
                    </button>
                    <ClipBackdrop t={t} backdrop={backdrop} onBackdrop={changeBehind} />
                    <span className="m-menu-holder">
                      <button type="button" aria-label={t("settingsTab")} title={t("settingsTab")} aria-expanded={choosing} onClick={() => setChoosing(!choosing)}><I.Gear size={18} /></button>
                      {choosing && (
                        <>
                          <div className="m-menu-catch" role="presentation" onClick={() => setChoosing(false)} />
                          <div className="m-menu m-clip-devices">
                            {picks("videoinput", CAMERA_KEY, camera)}
                            {picks("audioinput", MICROPHONE_KEY, sound)}
                          </div>
                        </>
                      )}
                    </span>
                  </div>
                )}
              </div>
            </div>
            {step === "recording" && <div className="m-clip-bar" aria-hidden="true"><span style={{ width: `${(time / CLIP_MOST) * 100}%` }} /></div>}
            <div className="m-clip-foot">
              {ready && (
                <label className="m-clip-quiet">
                  <I.Files size={18} /> {t("uploadVideo")}
                  <input type="file" accept="video/*" hidden onChange={(event) => event.target.files?.[0] && void uploaded(event.target.files[0])} />
                </label>
              )}
              {step === "recording" && <span role="timer">{clockOf(time)} / {clockOf(CLIP_MOST)}</span>}
              <span className="m-clip-foot-end">
                {step !== "counting" && (
                  <button type="button" className="m-clip-quiet" aria-pressed={Boolean(screen)} onClick={() => void share()}><I.Video size={18} /> {t(screen ? "stopSharing" : "shareScreen")}</button>
                )}
                {step === "recording" && (
                  <button
                    type="button"
                    className="m-clip-quiet"
                    onClick={() => {
                      if (paused) recording.current?.resume();
                      else recording.current?.pause();
                      setPaused(!paused);
                    }}
                  >
                    {paused ? <I.Play size={16} /> : <span className="m-pause-mark" />} {t(paused ? "goOn" : "pauseRecording")}
                  </button>
                )}
                {ready ? (
                  <button type="button" className="m-red" disabled={!camera && !sound && !screen} onClick={() => (setCount(3), setStep("counting"))}>{t("recordWord")}</button>
                ) : (
                  <button type="button" className="m-red" onClick={() => (step === "counting" ? setStep("ready") : void finish())}>{t("stopWord")}</button>
                )}
              </span>
            </div>
          </>
        )}
      </div>
    </Over>
  );
}

// What was recorded, played at once; its still picked from along it.
function Review({ t, made, onDone }: { t: Words; made: Recorded & { url: string }; onDone: (still: Blob | null) => void }) {
  const video = useRef<HTMLVideoElement>(null);
  const [on, setOn] = useState(false);
  const [at, setAt] = useState(0);
  const [picking, setPicking] = useState(false);
  const [still, setStill] = useState<Blob | null>(null);
  const duration = made.duration;
  useEffect(() => {
    void video.current?.play().catch(() => undefined);
    const timer = window.setInterval(() => video.current && setAt(video.current.currentTime * 1000), 100);
    return () => window.clearInterval(timer);
  }, []);
  const done = async () => {
    video.current?.pause();
    onDone(still ?? (video.current ? await stillOf(video.current, 0.1) : null));
  };
  return (
    <>
      <div className="m-clip-view">
        <div className="m-clip-picture">
          <video ref={video} src={made.url} playsInline onPlay={() => setOn(true)} onPause={() => setOn(false)} onClick={() => (on ? video.current?.pause() : void video.current?.play())} />
        </div>
      </div>
      <input
        className="m-clip-bar m-clip-scrub"
        type="range"
        min={0}
        max={duration}
        step={50}
        value={Math.min(at, duration)}
        aria-label={t("timeScrubber")}
        style={{ ["--part" as string]: `${duration ? (Math.min(at, duration) / duration) * 100 : 0}%` }}
        onChange={(event) => {
          if (video.current) video.current.currentTime = Number(event.target.value) / 1000;
          setAt(Number(event.target.value));
        }}
      />
      <div className="m-clip-foot">
        <button type="button" className="m-clip-quiet" aria-label={t(on ? "pauseWord" : "playWord")} onClick={() => (on ? video.current?.pause() : void video.current?.play())}>
          {on ? <span className="m-pause-mark" /> : <I.Play size={16} filled />}
        </button>
        <span>{clockOf(Math.min(at, duration))} / {clockOf(duration)}</span>
        <span className="m-clip-foot-end">
          <button type="button" className="m-clip-quiet" onClick={() => (video.current?.pause(), setPicking(true))}><I.Files size={18} /> {t("pickStill")}</button>
          <a className="m-clip-quiet" href={made.url} download={made.file.name}><I.Download size={18} /> {t("download")}</a>
          <button type="button" className="m-green" onClick={() => void done()}>{t("doneClip")}</button>
        </span>
      </div>
      {picking && (
        <StillPicker
          t={t}
          url={made.url}
          duration={duration}
          onClose={() => setPicking(false)}
          onPick={(picked) => {
            setStill(picked);
            setPicking(false);
          }}
        />
      )}
    </>
  );
}

function StillPicker(props: { t: Words; url: string; duration: number; onClose: () => void; onPick: (still: Blob | null) => void }) {
  const { t, duration } = props;
  const video = useRef<HTMLVideoElement>(null);
  const [at, setAt] = useState(100);
  const [film, setFilm] = useState<string[]>([]);
  useEffect(() => {
    let alive = true;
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
        <video ref={video} src={props.url} muted playsInline preload="auto" />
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
