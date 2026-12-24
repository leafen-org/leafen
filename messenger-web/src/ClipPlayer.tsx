// A clip in a message: a video's still with "▶ 0:11", playing in place with its
// line of controls (a bar to move along, play, the clock, the sound, the speed)
// and full screen on hover; a sound's round play button, its shape to press
// along, the clock and the speed.
import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { backFromCorner, holdAtCorner, playAs, playingOf, useCorner, type HeldFrom, type Playing } from "./corner";
import * as I from "./icons";
import { mediaKey, SPEEDS } from "./mediaKeys";
import type { ShownFile } from "./MessageFiles";
import { useMyPref } from "./myPrefs";
import { clockOf } from "./recorder";
import { sizeWords } from "./sizeWords";
import type { Words } from "./words";



// One clip sounds at a time: the one starting stops the one before.
let sounding: HTMLMediaElement | null = null;

export function useMedia(given: number, begin?: Playing) {
  // A file that didn't say how long it lasts, as a clip does, says it once the browser read it.
  const [read, setRead] = useState(0);
  const duration = given || read;
  const media = useRef<HTMLVideoElement & HTMLAudioElement>(null);
  const [on, setOn] = useState(false);
  const [at, setAt] = useState(0);
  const [speed, setSpeed] = useState(begin?.speed ?? 1);
  const [quiet, setQuiet] = useState(begin?.quiet ?? false);
  // Held at the corner, it goes on as its message had it.
  useEffect(() => {
    if (!begin || !media.current) return;
    playAs(media.current, begin);
    setAt(begin.at * 1000);
  }, []);
  const toggle = () => {
    const one = media.current;
    if (!one) return;
    if (one.paused) void one.play().catch(() => undefined);
    else one.pause();
  };
  const seek = (milliseconds: number) => {
    const one = media.current;
    if (!one) return;
    // One not read yet doesn't say how long it lasts, and keeps where it is to begin.
    const to = Math.min(Math.max(milliseconds, 0), duration || Infinity);
    one.currentTime = to / 1000;
    setAt(to);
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
    // Its keys (mediaKeys.ts) change it where it plays: what it shows follows.
    onRateChange: () => media.current && setSpeed(media.current.playbackRate),
    onVolumeChange: () => media.current && setQuiet(media.current.muted),
    onEnded: () => {
      setOn(false);
      setAt(0);
      if (media.current) media.current.currentTime = 0;
    },
  };
  return {
    media,
    // Its keys, heard where it plays.
    keys: (event: KeyboardEvent<HTMLElement>) => mediaKey(event.nativeEvent, media.current) && event.preventDefault(),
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

/** What plays in a message, from which it may be held at the corner: hold does, away says it is there now.
 * Playing as its message goes from the screen, it goes on at the corner where the reader lets it. */
function useHolding(player: ReturnType<typeof useMedia>, file: ShownFile, place?: HeldFrom, onOpen?: () => void) {
  // The conversation its message came in: as another opens, the list is drawn for that one before this message goes.
  const kept = useRef(place);
  if (kept.current?.ts !== place?.ts) kept.current = place;
  const from = kept.current;
  const away = useCorner()?.file.id === file.id;
  const goesOn = useMyPref("media_corner") !== "false";
  const { media, seek } = player;
  const hold = () => {
    const one = media.current;
    if (!one || !from) return;
    holdAtCorner({ file, from, onOpen, ...playingOf(one) });
    one.pause();
  };
  const left = useRef(() => {});
  left.current = () => goesOn && media.current && !media.current.paused && hold();
  useLayoutEffect(() => () => left.current(), []);
  useEffect(() => {
    const how = away || !from ? undefined : backFromCorner(file.id);
    if (!how || !media.current) return;
    playAs(media.current, how);
    seek(how.at * 1000);
  }, [away]);
  return { away: Boolean(from) && away, hold: from && hold };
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

/** What a sound or a video is given beside its file: the message it may be held at the corner from (from),
 * or, at the corner, how it goes on there (begin). */
type Placed = { from?: HeldFrom; begin?: Playing };
/** Its tools, or what makes them from what holds it at the corner. */
type Tools = ReactNode | ((corner?: () => void) => ReactNode);
const toolsOf = (tools: Tools, hold?: () => void) => (typeof tools === "function" ? tools(hold) : tools);

export function AudioClip({ t, file, tools, from, begin }: { t: Words; file: ShownFile; tools?: Tools } & Placed) {
  const player = useMedia(file.clip?.duration ?? 0, begin);
  const { duration } = player;
  const held = useHolding(player, file, from);
  return (
    <div className={held.away ? "m-audio-clip m-held-away" : "m-audio-clip"} inert={held.away} onKeyDown={player.keys}>
      <audio ref={player.media} src={file.url} preload="metadata" {...player.events} />
      <button type="button" className="m-clip-play" aria-label={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
        {player.on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
      </button>
      <Wave t={t} samples={file.clip?.samples ?? []} at={player.at} duration={duration} bars={40} onSeek={player.seek} />
      <span className="m-clip-clock">{clockOf(player.at || (player.on ? 0 : duration))}</span>
      <SpeedMenu t={t} speed={player.speed} onSpeed={player.setSpeed} />
      {toolsOf(tools, held.hold)}
    </div>
  );
}

/** A sound on a page of its own words (a canvas's), in a card: its round play button beside its
 * name, how long it lasts and how large it is, its tools at the end; under them its shape to press
 * along, the clock and the speed. */
export function SoundControls({ t, file, name, children }: { t: Words; file: ShownFile; name: string; children?: ReactNode }) {
  const player = useMedia(file.clip?.duration ?? 0);
  const { duration } = player;
  // As many bars as its line has room for, 3 wide and 3 apart.
  const line = useRef<HTMLDivElement>(null);
  const [bars, setBars] = useState(100);
  useEffect(() => {
    const sized = new ResizeObserver(([entry]) => entry && setBars(Math.max(8, Math.floor((entry.contentRect.width - 110) / 6))));
    if (line.current) sized.observe(line.current);
    return () => sized.disconnect();
  }, []);
  return (
    <div className="m-sound-wide" onKeyDown={player.keys}>
      <audio ref={player.media} src={file.url} preload="metadata" {...player.events} />
      <div>
        <button type="button" className="m-clip-play" aria-label={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
          {player.on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
        </button>
        <span className="m-attached-words"><strong>{name}</strong><small>{clockOf(duration)} ({sizeWords(file.size)})</small></span>
        {children}
      </div>
      <div ref={line}>
        <Wave t={t} samples={file.clip?.samples ?? []} at={player.at} duration={duration} bars={bars} onSeek={player.seek} />
        <span className="m-clip-clock">{clockOf(player.at)}</span>
        <SpeedMenu t={t} speed={player.speed} onSpeed={player.setSpeed} />
      </div>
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

/** A sound file that is no clip, in a card: its round play button, its name, how long it lasts and
 * how large it is. One alone in its message (more, its ⋮) has a line of controls under them: a bar
 * to move along, the clock and the speed. */
export function SoundFile({ t, file, tools, more, children, from, begin }: { t: Words; file: ShownFile; tools?: ReactNode; more?: Tools; children?: ReactNode } & Placed) {
  const player = useMedia(0, begin);
  const { at, duration } = player;
  const lined = more !== undefined;
  const held = useHolding(player, file, from);
  return (
    <div className={`m-file-card m-sound-file${lined ? " m-sound-lined" : ""}${held.away ? " m-held-away" : ""}`} inert={held.away} onKeyDown={player.keys}>
      <audio ref={player.media} src={file.url} preload="metadata" {...player.events} />
      <button type="button" className="m-clip-play" aria-label={t(player.on ? "pauseWord" : "playWord")} onClick={player.toggle}>
        {player.on ? <span className="m-pause-mark" /> : <I.Play size={18} filled />}
      </button>
      <span className="m-attached-words">
        <strong>{file.title || file.name}</strong>
        <small>{clockOf(!lined && (player.on || at) ? at : duration)} ({sizeWords(file.size)})</small>
      </span>
      {tools}
      {children}
      {lined && (
        <div className="m-sound-line">
          <input type="range" className="m-clip-scrub" min={0} max={duration} step={100} value={at} aria-label={t("timeScrubber")} aria-valuetext={clockOf(at)}
            data-begun={player.on || at > 0} style={{ ["--part" as string]: `${duration ? (at / duration) * 100 : 0}%` }} onChange={(event) => player.seek(Number(event.target.value))} />
          <span className="m-clip-clock">{clockOf(player.on || at ? at : duration)}</span>
          <SpeedMenu t={t} speed={player.speed} onSpeed={player.setSpeed} />
          {toolsOf(more, held.hold)}
        </div>
      )}
    </div>
  );
}

/** A video playing in place, its tools at its corner. A video file's ▶ and length stay until it plays. */
export function VideoClip({ t, file, tools, onOpen, from, begin }: { t: Words; file: ShownFile; tools?: Tools; onOpen?: () => void } & Placed) {
  const player = useMedia(file.clip?.duration ?? 0, begin);
  const { duration } = player;
  const [begun, setBegun] = useState(Boolean(begin && (begin.on || begin.at)));
  const still = file.clip?.still ?? file.still;
  const part = duration ? (player.at / duration) * 100 : 0;
  const pin = usePinned(player.on);
  const held = useHolding(player, file, from, onOpen);
  return (
    <div ref={pin.spot} className={held.away ? "m-video-spot m-held-away" : "m-video-spot"} inert={held.away} style={pin.pinned ? { height: pin.height } : undefined}>
    <div className={`m-video-clip${file.clip ? "" : " m-video-file"}${begun ? " m-begun" : ""}${player.on ? " m-on" : ""}${pin.pinned ? " m-media-pinned" : ""}`} onKeyDown={player.keys}>
      <video
        ref={player.media}
        src={file.url}
        poster={still}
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
        {held.hold && (
          <button type="button" className="m-icon-button" aria-label={t("pinToCorner")} title={t("pinToCorner")} onClick={held.hold}>
            <I.Copy size={16} />
          </button>
        )}
        {toolsOf(tools, held.hold)}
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
            {player.quiet ? <I.SpeakerOff size={16} /> : <I.Speaker size={16} />}
          </button>
          <SpeedMenu t={t} speed={player.speed} onSpeed={player.setSpeed} />
          {/* A video has no captions here: the button stands dim and says so. */}
          <button type="button" className="m-clip-captions" disabled aria-label={t("noCaptions")} title={t("noCaptions")}><span aria-hidden="true">CC</span></button>
        </div>
      </div>
    </div>
    </div>
  );
}
