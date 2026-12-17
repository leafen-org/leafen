// A film's caption tracks as its player reads them: each track's file as
// WebVTT, at an address of this page, with the name it shows by.
import { useEffect, useState } from "react";
import { api, type CaptionTrack } from "../api";
import { language } from "../i18n";

export type PlayedTrack = { id: string; language: string; label: string; address: string };

/** A language's name in the screens' language, as the original's lists and tracks say it. */
export function languageName(tag: string): string {
  try {
    return new Intl.DisplayNames([language()], { type: "language" }).of(tag) ?? tag;
  } catch {
    return tag;
  }
}

/** The name a track shows by: its title, else its language's name. */
export const trackLabel = (track: CaptionTrack): string => track.name || languageName(track.language);

/** The tracks of a film that are on, read once it is open and again when the stamp changes; none while they are read, or where they can't be. */
export function usePlayedTracks(fileId: string, stamp = 0): PlayedTrack[] {
  const [tracks, setTracks] = useState<PlayedTrack[]>([]);
  useEffect(() => {
    let live = true;
    const made: string[] = [];
    setTracks([]);
    api.captions(fileId)
      .then((all) =>
        Promise.all(all.filter((track) => track.enabled).map((track) => api.captionFile(fileId, track.id, true).then((file) => {
          const address = URL.createObjectURL(new Blob([file], { type: "text/vtt" }));
          made.push(address);
          return { id: track.id, language: track.language, label: trackLabel(track), address };
        }))),
      )
      .then((read) => live && setTracks(read), () => undefined);
    return () => {
      live = false;
      made.forEach((address) => URL.revokeObjectURL(address));
    };
  }, [fileId, stamp]);
  return tracks;
}

/** Shows a film's first track, or none: the captions button's and the View menu's switch. */
export function switchCaptions(film: HTMLVideoElement): void {
  const tracks = [...film.textTracks];
  const shown = tracks.some((track) => track.mode === "showing");
  tracks.forEach((track, index) => (track.mode = !shown && index === 0 ? "showing" : "disabled"));
}
