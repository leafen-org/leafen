// The sounds a call rings with: each the messenger's own few notes, played by
// the browser (no sound file of anyone's), "" as one comes. What is kept is a
// sound's value, so a choice rings the same whatever its name.
import type { Word } from "./words";

/** The sounds, by their preference's value and their name's word: named by how they sound. */
const SOUNDS: [string, Word][] = [
  ["", "ringTwoNotes"], ["boop", "ringSoftNote"], ["ding", "ringBell"], ["hold", "ringDoorbell"], ["wow", "ringRising"],
  ["hi", "ringFalling"], ["here", "ringThreeSteps"], ["hummus", "ringShortTune"], ["haha", "ringFlutter"], ["knock", "ringTwoTaps"],
];

/** The names a workspace made before those goes on with. */
const EARLIER: [string, Word][] = [
  ["ding", "soundDing"], ["wow", "soundWow"], ["here", "soundHere"], ["hi", "soundHi"], ["knock", "soundKnock"],
  ["hold", "soundHold"], ["haha", "soundHaha"], ["hummus", "soundHummus"], ["boop", "soundBoop"], ["", "soundBoopPlus"],
];

/** The sounds as a workspace names them, by the lists it began with (NameRules.firstLists). */
export const callSounds = (firstLists: string) => (firstLists ? SOUNDS : EARLIER);

// Each sound's notes: when (seconds after it starts), how high (Hz), how
// long, and the wave's shape.
type Note = [number, number, number, OscillatorType];
const NOTES: Record<string, Note[]> = {
  ding: [[0, 1046, 0.9, "triangle"]],
  wow: [[0, 440, 0.25, "sine"], [0.12, 660, 0.45, "sine"]],
  here: [[0, 523, 0.2, "sine"], [0.1, 659, 0.2, "sine"], [0.2, 784, 0.4, "sine"]],
  hi: [[0, 784, 0.25, "sine"], [0.16, 659, 0.4, "sine"]],
  knock: [[0, 190, 0.08, "square"], [0.16, 190, 0.08, "square"]],
  hold: [[0, 587, 0.15, "triangle"], [0.14, 587, 0.15, "triangle"], [0.3, 784, 0.4, "triangle"]],
  haha: [[0, 880, 0.12, "sine"], [0.13, 740, 0.12, "sine"], [0.26, 880, 0.12, "sine"], [0.39, 740, 0.2, "sine"]],
  hummus: [[0, 330, 0.2, "sine"], [0.12, 392, 0.2, "sine"], [0.24, 494, 0.2, "sine"], [0.36, 392, 0.35, "sine"]],
  boop: [[0, 660, 0.5, "sine"]],
  "": [[0, 660, 0.5, "sine"], [0.18, 880, 0.5, "sine"]],
  // An emoji sent or come in a huddle.
  pop: [[0, 990, 0.12, "sine"]],
};

/** Plays a sound in a context of the caller's; a page nobody pressed yet
 * may make none. */
export function ringIn(context: AudioContext, name: string) {
  if (context.state !== "running") return;
  for (const [after, pitch, long, shape] of NOTES[name] ?? NOTES[""]!) {
    const at = context.currentTime + after;
    const tone = context.createOscillator();
    const loud = context.createGain();
    tone.type = shape;
    tone.frequency.value = pitch;
    loud.gain.setValueAtTime(0, at);
    loud.gain.linearRampToValueAtTime(0.06, at + 0.03);
    loud.gain.exponentialRampToValueAtTime(0.0001, at + long);
    tone.connect(loud).connect(context.destination);
    tone.start(at);
    tone.stop(at + long);
  }
}

/** Plays a sound once, as one is picked. */
export function playHuddleSound(name: string) {
  const context = new AudioContext();
  void context.resume().then(() => {
    ringIn(context, name);
    setTimeout(() => void context.close(), 1500);
  });
}
