// A way a huddle's sound and pictures go: LiveKit's (relayed.ts), or the
// huddle's own lines where LiveKit doesn't reach someone in it (ownLines.ts).
// The call takes the microphone, the camera and the screen, and neither the
// call nor the screens know which way they go by.
import type { HuddlePerson } from "./lines";

export interface Way {
  /** Sends a track as a kind (VOICE, CAMERA, SCREEN, SCREEN_SOUND), in place
   * of the one before; null ends it. */
  send: (kind: number, track: MediaStreamTrack | null) => Promise<void>;
  /** Whether what the microphone takes goes out. */
  mute: (muted: boolean) => void;
  /** Puts someone's picture in a place, as large as it is there; answers how
   * to take it out. */
  show: (who: HuddlePerson, kind: number, place: HTMLElement) => () => void;
  /** Who is in the huddle now. */
  keep: (people: HuddlePerson[]) => void;
  /** Plays through another speaker, where the browser can. */
  through: (speaker: string) => Promise<void>;
  /** Starts the sound: a browser lets it only after a press. */
  wake: () => Promise<void>;
  close: () => void;
}

/** Someone's loudness now, by their number; 0 is this person. */
export type Loud = (from: number, level: number) => void;
