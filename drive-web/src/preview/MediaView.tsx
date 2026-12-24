// A film and a sound — a film in its player of pills, a sound with its play button, how far
// it has come, and how loud it is.
import { useEffect, useRef, useState } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { api } from "../api";
import { switchCaptions, useFilmRead } from "../captions/tracks";
import { pictureOfPreview } from "../files/pictures";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import { onlySeen, seenStream } from "./seen";
import { failureOf, type ViewerProps } from "./viewer";

/** Told by the keys when they change how loud the film or sound is. */
const LOUDNESS = "leafen-loudness";

/**
 * What the preview's keys ask of the film or the sound shown. A film that has been played keeps ← and → to itself, so
 * one being watched isn't left by them; until then, and at a sound, they go on to the items beside it.
 */
export function playKey(event: KeyboardEvent): boolean {
  const media = document.querySelector<HTMLMediaElement>(".preview .pv-media");
  if (!media) return false;
  const seek = (by: number) => (media.currentTime = Math.max(0, Math.min(media.duration || 0, media.currentTime + by)));
  // Five in a hundred a step; the level is said over a film.
  const louder = (by: number) => ((media.volume = Math.max(0, Math.min(1, Math.round((media.volume + by) * 20) / 20))), media.dispatchEvent(new Event(LOUDNESS)));
  // Five seconds a step; with the player itself pressed, the arrows alone step too.
  const inPlayer = event.target instanceof Element && !event.target.matches("input") && !!event.target.closest(".pv-film, .pv-sound");
  if ((event.shiftKey || inPlayer) && event.key === "ArrowLeft") seek(-5);
  else if ((event.shiftKey || inPlayer) && event.key === "ArrowRight") seek(5);
  else if (/^Arrow(Left|Right)$/.test(event.key) && media.matches("video") && media.played.length && !(event.target instanceof Element && event.target.matches("input"))) return true;
  else if (event.key === "ArrowUp") louder(0.05);
  else if (event.key === "ArrowDown") louder(-0.05);
  else if (event.key === " " || event.key === "Enter") {
    // A button the keyboard is on is pressed instead.
    if (event.target instanceof HTMLElement && event.target.closest("button, a, [role=slider], video")) return false;
    if (media.paused) void media.play();
    else media.pause();
  } else return false;
  return true;
}

/** A comment at a moment of the film, marked under its line by its number. */
export type Stamp = { id: string; time: number; n: number; on: boolean };

const filmShown = () => document.querySelector<HTMLVideoElement>(".preview video.pv-media");

/** Stops the film shown where it is and says where: the moment a comment is made at. */
export function stopFilm(): number {
  const film = filmShown();
  film?.pause();
  return film?.currentTime ?? 0;
}

/** Takes the film shown to a comment's moment and holds it there. */
export function filmTo(time: number) {
  const film = filmShown();
  if (!film) return;
  film.pause();
  film.currentTime = Number.isFinite(film.duration) ? Math.min(time, film.duration) : time;
}

/** Takes the film shown to a time, playing from there if it was playing or hadn't begun. */
export function playFrom(time: number) {
  const film = filmShown();
  if (!film) return;
  film.currentTime = Number.isFinite(film.duration) ? Math.min(time, film.duration) : time;
  if (!film.played.length) void film.play().catch(() => undefined);
}

export function MediaView({ file, onDrawn, onFailed, sound, stepped = false, stamp = 0, still = false, stamps = [], onStamp, from = 0, onChapters }: ViewerProps & {
  /** Where it starts, in seconds, as a link to a moment of it says; and what opens its chapters, where it has any. */ from?: number; onChapters?: () => void;
  sound: boolean; /** Gone on to from the item beside it: it waits to be played, a film with a large button for it. */ stepped?: boolean; /** Changed, the film's caption tracks are read again. */ stamp?: number; /** Waits to be played, on the captions page. */ still?: boolean;
  /** The comments at its moments, and what pressing one's mark does. */ stamps?: Stamp[]; onStamp?: (id: string) => void;
}) {
  const [address, setAddress] = useState<string | null>(null);
  const tell = useRef({ onDrawn, onFailed });
  tell.current = { onDrawn, onFailed };
  useEffect(() => {
    let live = true;
    setAddress(null);
    (onlySeen(file) ? seenStream(file) : api.contentLink(file.id)).then(
      (found) => live && (setAddress(found), tell.current.onDrawn()),
      (error: unknown) => live && tell.current.onFailed(failureOf(error)),
    );
    return () => {
      live = false;
    };
  }, [file.id, file.headRevisionId]);
  if (!address) return null;
  const broken = () => tell.current.onFailed();
  if (!sound) {
    return <Film address={address} file={file} stamp={stamp} still={still} stepped={stepped} onBroken={broken} stamps={stamps} onStamp={onStamp} from={from} onChapters={onChapters} />;
  }
  return <Sound address={address} name={file.name} still={stepped} onBroken={broken} />;
}

/** The speeds a film plays at. */
const rates = [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];

/**
 * A film in its player: a line of how far it has come over a row of pills — play in white, ten seconds back and
 * on with the time, and the sound, captions, speed, settings and full screen — shown while the pointer moves and
 * while it is stopped; and the level the keys set shown over its middle for a moment.
 */
function Film({ address, file, stamp, still, stepped, onBroken, stamps, onStamp, from, onChapters }: {
  from: number; onChapters?: () => void;
  address: string; file: ViewerProps["file"]; stamp: number; still: boolean; stepped: boolean; onBroken: () => void; stamps: Stamp[]; onStamp?: (id: string) => void;
}) {
  const film = useRef<HTMLVideoElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const [level, setLevel] = useState<number | null>(null);
  const [now, setNow] = useState({ playing: false, at: 0, long: 0, muted: false, rate: 1, captions: false, shown: false });
  const { tracks } = useFilmRead(file.id, file.headRevisionId, stamp);
  const begun = useRef(false);
  const [awake, setAwake] = useState(!stepped);
  // Gone on to, it waits under a large button to play it, its bar there once the pointer is over it.
  const [waiting, setWaiting] = useState(stepped);
  const [speeds, setSpeeds] = useState<{ x: number; y: number } | null>(null);
  const sleep = useRef(0);
  const read = () => {
    const media = film.current;
    if (media) {
      setNow({ playing: !media.paused, at: media.currentTime, long: Number.isFinite(media.duration) ? media.duration : 0,
        muted: media.muted || media.volume === 0, rate: media.playbackRate, captions: media.textTracks.length > 0,
        shown: [...media.textTracks].some((track) => track.mode === "showing") });
    }
  };
  const wake = () => {
    setAwake(true);
    window.clearTimeout(sleep.current);
    sleep.current = window.setTimeout(() => setAwake(false), 3000);
  };
  // The tracks read take the captions button's state; a track shown or hidden from the View menu too.
  useEffect(() => {
    const media = film.current;
    if (!media) return;
    read();
    media.textTracks.addEventListener("change", read);
    // A track's lines are read once it is shown; each time, they are put over the pills.
    const elements = [...media.querySelectorAll("track")];
    const lift = (event: Event) => overBar((event.target as HTMLTrackElement).track);
    elements.forEach((element) => (element.addEventListener("load", lift), element.readyState === 2 && overBar(element.track)));
    return () => {
      media.textTracks.removeEventListener("change", read);
      elements.forEach((element) => element.removeEventListener("load", lift));
    };
  }, [tracks]);
  useEffect(() => {
    const media = film.current;
    if (!media) return;
    let timer = 0;
    const show = () => {
      setLevel(Math.round((media.muted ? 0 : media.volume) * 100));
      window.clearTimeout(timer);
      timer = window.setTimeout(() => setLevel(null), 800);
    };
    media.addEventListener(LOUDNESS, show);
    return () => {
      media.removeEventListener(LOUDNESS, show);
      window.clearTimeout(timer);
      window.clearTimeout(sleep.current);
    };
  }, []);
  const toggle = () => (film.current?.paused ? void film.current.play() : film.current?.pause());
  const skip = (by: number) => {
    const media = film.current;
    if (media) media.currentTime = Math.max(0, Math.min(media.duration || 0, media.currentTime + by));
  };
  // The speeds open over the pill they are asked from, as wide as it and dark as it.
  const openSpeeds = (button: HTMLElement) => {
    const pill = (button.closest(".pv-film-pill") ?? button).getBoundingClientRect();
    setSpeeds({ x: startOf(pill), y: pill.top - 4 });
  };
  return (
    <div className={`pv-film${awake || !(now.playing || waiting) ? "" : " asleep"}`} ref={box} tabIndex={-1} onMouseMove={wake} onMouseLeave={() => setAwake(false)}>
      <video
        ref={film}
        className="pv-media pv-video"
        src={address}
        controlsList={onlySeen(file) ? "nodownload" : undefined}
        autoPlay={!still && !stepped}
        onClick={toggle}
        onPlay={() => (setWaiting(false), read())}
        onPause={read}
        onTimeUpdate={read}
        onLoadedMetadata={(event) => {
          // The player takes the film's own shape.
          const { videoWidth: wide, videoHeight: high } = event.currentTarget;
          if (wide && high) event.currentTarget.style.setProperty("--film-aspect", String(wide / high));
          if (from && !begun.current) event.currentTarget.currentTime = Math.min(from, event.currentTarget.duration || from);
          begun.current = true;
          read();
        }}
        onDurationChange={read}
        onVolumeChange={read}
        onRateChange={read}
        onEnded={read}
        onLoadedData={(event) => pictureOfPreview(file, { film: event.currentTarget })}
        onError={onBroken}
        aria-label={file.name}
      >
        {tracks.map((track) => (
          <track key={track.id} kind="subtitles" srcLang={track.language} label={track.label} src={track.address} />
        ))}
      </video>
      {waiting && !awake && <button className="pv-film-start" aria-label={t("preview.play")} onClick={toggle}><Icon name="play" size={28} filled /></button>}
      <div className="pv-film-bar">
        <div className="pv-film-line">
          <input className="pv-film-seek" type="range" min={0} max={now.long || 1} step="any" value={now.at} aria-label={t("preview.position")}
            style={{ ["--part" as string]: now.long ? now.at / now.long : 0 }}
            onChange={(event) => film.current && (film.current.currentTime = Number(event.target.value))} />
          {/* Each comment at a moment is a numbered mark under the line there. */}
          {now.long > 0 && stamps.length > 0 && (
            <span className="pv-film-stamps">
              {stamps.map((mark) => (
                <button key={mark.id} className={mark.on ? "on" : undefined} style={{ ["--at" as string]: Math.min(1, mark.time / now.long) }}
                  aria-label={t("comment.atMoment", { time: clockOf(mark.time) })} onClick={() => onStamp?.(mark.id)}>{mark.n}</button>
              ))}
            </span>
          )}
        </div>
        <div className="pv-film-row">
          <button className="pv-film-play" aria-label={t(now.playing ? "preview.pause" : "preview.play")} onClick={toggle}>
            <Icon name={now.playing ? "pause" : "play"} size={24} filled />
          </button>
          <div className="pv-film-pill">
            <button className="pv-film-skip" aria-label={t("preview.back10")} onClick={() => skip(-10)}><Icon name="skipBack" size={28} /><span>10</span></button>
            <button className="pv-film-skip" aria-label={t("preview.forward10")} onClick={() => skip(10)}><Icon name="skipForward" size={28} /><span>10</span></button>
            <span className="pv-film-time">{minutes(now.at)} / {minutes(now.long)}</span>
          </div>
          {onChapters && <div className="pv-film-pill"><button className="pv-film-rate" onClick={onChapters}>{t("film.chapters")}</button></div>}
          <span className="grow" />
          <div className="pv-film-pill">
            <button aria-label={t(now.muted ? "preview.unmute" : "preview.mute")} onClick={() => film.current && (film.current.muted = !film.current.muted)}>
              <Icon name={now.muted ? "speakerOff" : "speaker"} size={24} />
            </button>
            {/* A film without captions shows the button off. */}
            <button aria-label={t("preview.captions")} aria-pressed={now.shown} disabled={!now.captions}
              onClick={() => film.current && switchCaptions(film.current)}><Icon name="captions" size={24} filled={now.shown} /></button>
            <button dir="auto" className="pv-film-rate" aria-label={t("preview.speed")} aria-haspopup="menu" onClick={(event) => openSpeeds(event.currentTarget)}>
              {t("preview.rate", { rate: now.rate })}
            </button>
            <button aria-label={t("preview.playerSettings")} aria-haspopup="menu" onClick={(event) => openSpeeds(event.currentTarget)}><Icon name="settings" size={24} /></button>
            <button aria-label={t("preview.fullScreen")} onClick={() => (document.fullscreenElement ? void document.exitFullscreen() : void box.current?.requestFullscreen())}>
              <Icon name="fullScreen" size={24} />
            </button>
          </div>
        </div>
      </div>
      {speeds && (
        <Menu x={speeds.x} y={speeds.y} onClose={() => setSpeeds(null)} label={t("preview.speed")} className="pv-speeds"
          items={rates.map((rate) => ({ label: String(rate), checked: now.rate === rate, onSelect: () => film.current && (film.current.playbackRate = rate) }))} />
      )}
      {level !== null && <span className="pv-loudness" aria-hidden>{level}%</span>}
    </div>
  );
}

/** A track's lines stand over the player's row of pills, not under it at the film's foot. */
const overBar = (track: TextTrack) => {
  for (const cue of [...(track.cues ?? [])]) {
    if (!(cue instanceof VTTCue)) continue;
    cue.snapToLines = false;
    cue.line = 72;
    cue.lineAlign = "end";
  }
};

/** A moment as a comment at it is headed, to the nearest second. */
export const clockOf = (seconds: number) => minutes(Math.round(seconds));

/** A time in a film as its player writes it: 0:46, 1:02:03. */
export const minutes = (seconds: number) => {
  const whole = Number.isFinite(seconds) ? Math.floor(seconds) : 0;
  const hours = Math.floor(whole / 3600);
  const rest = `${Math.floor((whole % 3600) / 60)}`.padStart(hours ? 2 : 1, "0");
  return `${hours ? `${hours}:` : ""}${rest}:${`${whole % 60}`.padStart(2, "0")}`;
};

function Sound({ address, name, still, onBroken }: { address: string; name: string; still: boolean; onBroken: () => void }) {
  const media = useRef<HTMLAudioElement>(null);
  const [state, setState] = useState({ playing: false, at: 0, long: 0, volume: 1 });
  const read = () => {
    const now = media.current;
    if (now) setState({ playing: !now.paused, at: now.currentTime, long: now.duration || 0, volume: now.muted ? 0 : now.volume });
  };
  return (
    <div className="pv-sound" role="group" aria-label={name}>
      <audio
        ref={media}
        className="pv-media"
        src={address}
        preload="metadata"
        // A sound plays as it opens, as a film does, and waits as one does where it was gone on to.
        autoPlay={!still}
        onLoadedMetadata={read}
        onTimeUpdate={read}
        onPlay={read}
        onPause={read}
        onEnded={read}
        onVolumeChange={read}
        onDurationChange={read}
        onError={onBroken}
      />
      <div className="pv-sound-row">
        <button className="pv-play" aria-label={t(state.playing ? "preview.pause" : "preview.play")} onClick={() => (media.current?.paused ? void media.current.play() : media.current?.pause())}>
          <Icon name={state.playing ? "pause" : "play"} size={22} filled />
        </button>
        <input
          className="pv-wave"
          type="range"
          min={0}
          max={state.long || 1}
          step="any"
          value={state.at}
          style={{ ["--at" as string]: `${state.long ? (state.at / state.long) * 100 : 0}%` }}
          aria-label={t("preview.position")}
          aria-valuetext={minutes(state.at)}
          onChange={(event) => media.current && ((media.current.currentTime = Number(event.target.value)), read())}
        />
        <span className="pv-time">
          {minutes(state.at)} / {minutes(state.long)}
        </span>
      </div>
      <div className="pv-sound-row pv-volume">
        <button className="icon-button small on-dark" aria-label={t(state.volume ? "preview.mute" : "preview.unmute")} onClick={() => media.current && (media.current.muted = !media.current.muted)}>
          <Icon name={state.volume ? "speaker" : "speakerOff"} size={20} />
        </button>
        <input
          type="range"
          min={0}
          max={1}
          step={0.05}
          value={state.volume}
          style={{ ["--at" as string]: `${state.volume * 100}%` }}
          aria-label={t("preview.volume")}
          onChange={(event) => media.current && ((media.current.muted = false), (media.current.volume = Number(event.target.value)))}
        />
      </div>
    </div>
  );
}
