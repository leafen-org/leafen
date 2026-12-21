// A clip in a message, as Slack's: a video's still with "▶ 0:11", playing in
// place with its line of controls (a bar to move along, play, the clock, the
// sound, the speed) and full screen on hover; a sound's round play button,
// its shape to press along, the clock and the speed.
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { useMyPref } from "./myPrefs";
import { clockOf } from "./recorder";
import type { Words } from "./words";

/** How large a file is, as Slack's cards say it. */
const sizeWords = (bytes: number) => (bytes >= 1e6 ? `${(bytes / 1e6).toFixed(1)}MB` : `${Math.max(1, Math.round(bytes / 1e3))}kB`);

const SPEEDS = [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];

// One clip sounds at a time: the one starting stops the one before.
let sounding: HTMLMediaElement | null = null;

export function useMedia(given: number) {
  // A file that didn't say how long it lasts, as a clip does, says it once the browser read it.
  const [read, setRead] = useState(0);
  const duration = given || read;
  const media = useRef<HTMLVideoElement & HTMLAudioElement>(null);
  const [on, setOn] = useState(false);
  const [at, setAt] = useState(0);
  const [speed, setSpeed] = useState(1);
  const [quiet, setQuiet] = useState(false);
  const toggle = () => {
    const one = media.current;
    if (!one) return;
    if (one.paused) void one.play().catch(() => undefined);
    else one.pause();
  };
  const seek = (milliseconds: number) => {
    const one = media.current;
    if (!one) return;
    one.currentTime = Math.min(Math.max(milliseconds, 0), duration) / 1000;
    setAt(one.currentTime * 1000);
  };
  // The clock moves smoothly while it plays.
  useEffect(() => {
    if (!on) return;
    const timer = window.setInterval(() => media.current && setAt(media.current.currentTime * 1000), 100);
    return () => window.clearInterval(timer);
  }, [on]);
  const events = {
    onLoadedMetadata: () => {
      const seconds = media.current?.duration ?? 0;
      if (Number.isFinite(seconds)) setRead(seconds * 1000);
    },
    onPlay: () => {
      if (sounding && sounding !== media.current) sounding.pause();
      sounding = media.current;
      setOn(true);
    },
    onPause: () => setOn(false),
    onEnded: () => {
      setOn(false);
      setAt(0);
      if (media.current) media.current.currentTime = 0;
    },
  };
  return {
    media,
    duration,
    on,
    at,
    speed,
    quiet,
    toggle,
    seek,
    events,
    setSpeed: (next: number) => {
      if (media.current) media.current.playbackRate = next;
      setSpeed(next);
    },
    setQuiet: (next: boolean) => {
      if (media.current) media.current.muted = next;
      setQuiet(next);
    },
  };
}

function SpeedMenu({ t, speed, onSpeed }: { t: Words; speed: number; onSpeed: (speed: number) => void }) {
  const [open, setOpen] = useState(false);
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-clip-speed" aria-label={t("playbackSpeed")} aria-expanded={open} onClick={() => setOpen(!open)}>{speed}x</button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          <div className="m-menu m-clip-speeds" role="menu">
            <div className="m-menu-group">{t("playbackSpeed")}</div>
            {SPEEDS.map((one) => (
              <button key={one} type="button" role="menuitemradio" aria-checked={one === speed} onClick={() => (setOpen(false), onSpeed(one))}>
                <span className="m-pick-check">{one === speed && <I.Check size={14} />}</span>
                <span>{one}x</span>
              </button>
            ))}
          </div>
        </>
      )}
    </span>
  );
}

// The keys of a bar one moves along: five seconds a press, the ends too.
function alongKeys(at: number, duration: number, seek: (to: number) => void) {
  return (event: KeyboardEvent) => {
    const to = { ArrowLeft: at - 5000, ArrowRight: at + 5000, Home: 0, End: duration }[event.key];
    if (to === undefined) return;
    event.preventDefault();
    event.stopPropagation();
    seek(to);
  };
}

/** A sound's shape, its played part in the link's color; pressed, it plays from there. */
export function Wave(props: { t: Words; samples: number[]; at: number; duration: number; bars: number; onSeek?: (to: number) => void }) {
  const { samples, at, duration, bars } = props;
  const shown = Array.from({ length: bars }, (_, i) => samples[Math.floor((i * samples.length) / bars)] ?? 8);
  const part = duration ? at / duration : 0;
  return (
    <span
      className="m-wave"
      role="slider"
      tabIndex={props.onSeek ? 0 : -1}
      aria-label={props.t("timeScrubber")}
      aria-valuemin={0}
      aria-valuemax={Math.round(duration / 1000)}
      aria-valuenow={Math.round(at / 1000)}
      aria-valuetext={clockOf(at)}
      onKeyDown={props.onSeek && alongKeys(at, duration, props.onSeek)}
      onClick={(event) => {
        const box = event.currentTarget.getBoundingClientRect();
        props.onSeek?.(((event.clientX - box.left) / box.width) * duration);
      }}
    >
      {shown.map((level, i) => (
        <span key={i} className={(i + 0.5) / bars <= part ? "m-played" : undefined} style={{ height: `${Math.max(12, level)}%` }} />
      ))}
    </span>
  );
}

export function AudioClip({ t, file, tools }: { t: Words; file: ShownFile; tools?: ReactNode }) {
  const player = useMedia(file.clip?.duration ?? 0);
  const { duration } = player;
  return (
    <div className="m-audio-clip">
      <audio ref={player.media} src={file.url} preload="metadata" {...player.events} />
      <button type="button" className="m-clip-play" aria-label={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
        {player.on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
      </button>
      <Wave t={t} samples={file.clip?.samples ?? []} at={player.at} duration={duration} bars={40} onSeek={player.seek} />
      <span className="m-clip-clock">{clockOf(player.at || (player.on ? 0 : duration))}</span>
      <SpeedMenu t={t} speed={player.speed} onSpeed={player.setSpeed} />
      {tools}
    </div>
  );
}

// 환경설정 › 오디오 및 비디오 "스크롤하거나 다른 곳으로 이동하면 자동으로
// 모서리에 고정": what plays is held at the corner while its place is out of
// sight, its place keeping its height.
function usePinned(playing: boolean) {
  const spot = useRef<HTMLDivElement>(null);
  const [away, setAway] = useState(false);
  const [height, setHeight] = useState(0);
  const allowed = useMyPref("media_corner") !== "false";
  useEffect(() => {
    const node = spot.current;
    if (!node) return;
    const watch = new IntersectionObserver(([entry]) => {
      if (!entry.isIntersecting) setHeight(node.getBoundingClientRect().height);
      setAway(!entry.isIntersecting);
    });
    watch.observe(node);
    return () => watch.disconnect();
  }, []);
  return { spot, pinned: allowed && playing && away, height };
}

/** A sound file that is no clip, as Slack's card: its round play button, its name, how long it lasts and how large it is. */
export function SoundFile({ t, file, tools, children }: { t: Words; file: ShownFile; tools?: ReactNode; children?: ReactNode }) {
  const player = useMedia(0);
  return (
    <div className="m-file-card m-sound-file">
      <audio ref={player.media} src={file.url} preload="metadata" {...player.events} />
      <button type="button" className="m-clip-play" aria-label={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
        {player.on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
      </button>
      <span className="m-attached-words">
        <strong>{file.title || file.name}</strong>
        <small>{clockOf(player.on || player.at ? player.at : player.duration)} ({sizeWords(file.size)})</small>
      </span>
      {tools}
      {children}
    </div>
  );
}

/** A video playing in place. Its tools stand at its corner; given as what
 * makes them from what holds it at the corner, they are a video file's
 * own ⋮, which holds that, and its ▶ and length stay until it plays. */
export function VideoClip({ t, file, tools, onOpen }: { t: Words; file: ShownFile; tools?: ReactNode | ((corner: () => void) => ReactNode); onOpen?: () => void }) {
  const player = useMedia(file.clip?.duration ?? 0);
  const { duration } = player;
  const [begun, setBegun] = useState(false);
  const part = duration ? (player.at / duration) * 100 : 0;
  const pin = usePinned(player.on);
  const corner = () => void player.media.current?.requestPictureInPicture().catch(() => undefined);
  return (
    <div ref={pin.spot} className="m-video-spot" style={pin.pinned ? { height: pin.height } : undefined}>
    <div className={`m-video-clip${typeof tools === "function" ? " m-video-file" : ""}${begun ? " m-begun" : ""}${player.on ? " m-on" : ""}${pin.pinned ? " m-media-pinned" : ""}`}>
      <video
        ref={player.media}
        src={file.url}
        poster={file.clip?.still}
        preload={file.clip?.still ? "none" : "metadata"}
        playsInline
        onClick={player.toggle}
        {...player.events}
        onPlay={() => (setBegun(true), player.events.onPlay())}
      />
      {!player.on && !begun && (
        <button type="button" className="m-clip-start" onClick={player.toggle}>
          <I.Play size={16} filled /> {clockOf(duration)}
        </button>
      )}
      <div className="m-clip-corner">
        <button type="button" className="m-icon-button" aria-label={t("fullScreen")} title={t("fullScreen")} onClick={() => (onOpen ? (player.media.current?.pause(), onOpen()) : void player.media.current?.requestFullscreen())}>
          <I.Expand size={16} />
        </button>
        {typeof tools === "function" ? tools(corner) : (
          <>
            {document.pictureInPictureEnabled && (
              <button type="button" className="m-icon-button" aria-label={t("pinToCorner")} title={t("pinToCorner")} onClick={corner}>
                <I.Copy size={16} />
              </button>
            )}
            {tools}
          </>
        )}
      </div>
      <div className="m-clip-line">
        <input
          type="range"
          min={0}
          max={duration}
          step={100}
          value={player.at}
          aria-label={t("timeScrubber")}
          aria-valuetext={clockOf(player.at)}
          style={{ ["--part" as string]: `${part}%` }}
          onChange={(event) => player.seek(Number(event.target.value))}
        />
        <div>
          <button type="button" aria-label={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
            {player.on ? <span className="m-pause-mark" /> : <I.Play size={16} filled />}
          </button>
          <span className="m-clip-clock">{clockOf(begun ? player.at : duration)}</span>
          <button type="button" aria-pressed={player.quiet} aria-label={t(player.quiet ? "soundOn" : "soundOff")} title={t(player.quiet ? "soundOn" : "soundOff")} onClick={() => player.setQuiet(!player.quiet)}>
            {player.quiet ? <I.BellOff size={16} /> : <I.Headphones size={16} />}
          </button>
          <SpeedMenu t={t} speed={player.speed} onSpeed={player.setSpeed} />
        </div>
      </div>
    </div>
    </div>
  );
}
