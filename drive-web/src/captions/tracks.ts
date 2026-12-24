// What a film says in time: its caption tracks as its player reads them, each
// one's file as WebVTT at an address of this page with the name it shows by,
// and the chapters it was saved with. The player, the transcript beside it and
// the preview's tools read them once between them.
import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { api, type CaptionTrack } from "../api";
import { language } from "../i18n";

export type PlayedTrack = { id: string; language: string; label: string; address: string; text: string };
/** A part of the film, from its time in seconds to the next one's. */
export type Chapter = { at: number; title: string };
/** Its tracks, those in the reader's language first, and its chapters. */
export type FilmRead = { tracks: PlayedTrack[]; chapters: Chapter[] };

/** A language's name in the screens' language, as the lists and tracks say it. */
export function languageName(tag: string): string {
  try {
    return new Intl.DisplayNames([language()], { type: "language" }).of(tag) ?? tag;
  } catch {
    return tag;
  }
}

/** The name a track shows by: its title, else its language's name; a film's own is numbered, and says its language too. */
export const trackLabel = (track: CaptionTrack): string =>
  !track.name ? languageName(track.language) : /^\d+$/.test(track.name) ? `${languageName(track.language)} - ${track.name}` : track.name;

const NOTHING: FilmRead = { tracks: [], chapters: [] };
/** How often a film whose own captions are still being read is asked for again. */
const ASKS = 6;

type Kept = { users: number; read: FilmRead; tell: Set<() => void>; stop: () => void };
const kept = new Map<string, Kept>();

function reading(fileId: string): Kept {
  const one: Kept = { users: 0, read: NOTHING, tell: new Set(), stop: () => undefined };
  let live = true;
  let timer = 0;
  const letGo = (read: FilmRead) => read.tracks.forEach((track) => URL.revokeObjectURL(track.address));
  const ask = async (turn: number) => {
    const answer = await api.captions(fileId);
    // Those in the reader's own language come first: the captions button and the transcript take the first.
    const own = (track: CaptionTrack) => track.language.split("-")[0] === language().split("-")[0];
    const texts = await Promise.all(answer.captions.filter((track) => track.enabled).sort((a, b) => Number(own(b)) - Number(own(a)))
      .map((track) => api.captionFile(fileId, track.id, true).then((file) => file.text()).then((text) => ({ track, text }))));
    if (!live) return;
    const before = one.read;
    one.read = {
      tracks: texts.map(({ track, text }) => ({
        id: track.id, language: track.language, label: trackLabel(track), address: URL.createObjectURL(new Blob([text], { type: "text/vtt" })), text,
      })),
      chapters: answer.chapters.map(({ startMillis, title }) => ({ at: startMillis / 1000, title })),
    };
    one.tell.forEach((tell) => tell());
    letGo(before);
    if (answer.reading && turn < ASKS) timer = window.setTimeout(() => void ask(turn + 1).catch(() => undefined), 400 * 2 ** turn);
  };
  // Where they can't be read the film plays without them.
  void ask(0).catch(() => undefined);
  one.stop = () => ((live = false), window.clearTimeout(timer), letGo(one.read));
  return one;
}

/** What a film says in time, read once it is open and again for another version or once the stamp changes; none while it is read. */
export function useFilmRead(fileId: string | null, version = "", stamp = 0): FilmRead {
  const key = fileId ? `${fileId}\n${version}\n${stamp}` : "";
  const follow = useCallback((tell: () => void) => {
    if (!key) return () => undefined;
    const one = kept.get(key) ?? reading(key.split("\n")[0]);
    kept.set(key, one);
    one.users++;
    one.tell.add(tell);
    return () => {
      one.tell.delete(tell);
      if (--one.users > 0) return;
      one.stop();
      kept.delete(key);
    };
  }, [key]);
  return useSyncExternalStore(follow, () => kept.get(key)?.read ?? NOTHING);
}

/** Which of these times the film shown has come to, the last of them past; -1 before the first. */
export function useFilmAt(times: number[]): number {
  const [at, setAt] = useState(-1);
  useEffect(() => {
    // The film may be read after what stands beside it: its times are heard wherever it is on the page.
    const read = () => {
      const film = document.querySelector<HTMLVideoElement>(".preview video.pv-media");
      if (film) setAt(times.filter((time) => time <= film.currentTime + 0.05).length - 1);
    };
    read();
    for (const name of ["timeupdate", "seeked"]) document.addEventListener(name, read, true);
    return () => {
      for (const name of ["timeupdate", "seeked"]) document.removeEventListener(name, read, true);
    };
  }, [times]);
  return at;
}

/** Shows a film's first track, or none: the captions button's and the View menu's switch. */
export function switchCaptions(film: HTMLVideoElement): void {
  const tracks = [...film.textTracks];
  const shown = tracks.some((track) => track.mode === "showing");
  tracks.forEach((track, index) => (track.mode = !shown && index === 0 ? "showing" : "disabled"));
}
