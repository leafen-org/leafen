import { useEffect, useState } from "react";
import { answerWaitMs } from "./serverAnswers";

// A change saved as it should be says nothing. One the server hasn't taken
// for this long, or a few of its round trips where those are longer, is said
// to be saving, and once a minute has gone by with none taken, not saved yet.
const SAVING_AFTER_MS = 8_000;
const LATE_AFTER_MS = 60_000;

/** How far changes kept here for the server are behind: nothing to say, still being saved, or not saved yet though they went time and again. */
export type UnsavedStage = "" | "saving" | "late";

/**
 * What to say of changes that wait here for the server while its other
 * answers come: the connection isn't lost, so nothing else says it, and a
 * network that lets reads through and blocks writes held them unsaid for as
 * long as it lasted, for a person to close the tab or go on at another
 * computer without them (2026-12-16). `taken` goes up as the server takes
 * one: a long line of them going one by one is no change held, and is said
 * only from where the next one stops. Once said, it stays until nothing
 * waits.
 */
export function useUnsavedStage(waiting: boolean, taken: number): UnsavedStage {
  const [stage, setStage] = useState<UnsavedStage>("");
  useEffect(() => {
    if (!waiting) {
      setStage("");
      return undefined;
    }
    setStage((now) => (now === "late" ? "saving" : now));
    const saving = setTimeout(() => setStage("saving"), answerWaitMs(SAVING_AFTER_MS));
    const late = setTimeout(() => setStage("late"), LATE_AFTER_MS);
    return () => {
      clearTimeout(saving);
      clearTimeout(late);
    };
  }, [waiting, taken]);
  return stage;
}

/** Seconds until `dueIn` (ms, null with no next try set) has run down, read each second; 0 as the try goes. */
export function useSecondsLeft(dueIn: () => number | null): number {
  const [left, setLeft] = useState(() => secondsOf(dueIn()));
  useEffect(() => {
    const read = () => setLeft(secondsOf(dueIn()));
    read();
    const timer = setInterval(read, 1_000);
    return () => clearInterval(timer);
  }, [dueIn]);
  return left;
}

const secondsOf = (ms: number | null) => (ms === null ? 0 : Math.ceil(ms / 1_000));
