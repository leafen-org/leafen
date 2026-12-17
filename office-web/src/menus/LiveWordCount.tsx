// Tools › Word count's 'Display word count while typing', as the original's:
// the document's words counted in a box at the foot of the page as it is
// written — counted again a moment after each key or press, not as each is
// drawn —, kept on or off for the person in this browser.
import { useEffect, useState, useSyncExternalStore } from "react";
import type { Control } from "../engineCalls";
import { t } from "../i18n";
import "./live-count.css";

const keptAt = "leafen:office:word-count-live";
const watching = new Set<() => void>();

export function liveCountOn(): boolean {
  try {
    return window.localStorage.getItem(keptAt) === "1";
  } catch {
    return false;
  }
}

export function setLiveCount(on: boolean): void {
  try {
    window.localStorage.setItem(keptAt, on ? "1" : "0");
  } catch {
    // A browser that keeps nothing has it for this page only.
  }
  watching.forEach((told) => told());
}

/** How long after a key or a press the words are counted again. */
const settles = 400;

export function LiveWordCount({ control }: { control: Control }) {
  const on = useSyncExternalStore((told) => (watching.add(told), () => watching.delete(told)), liveCountOn);
  const [words, setWords] = useState<number | null>(null);
  useEffect(() => {
    if (!on) return setWords(null);
    let live = true;
    let timer = 0;
    const count = () => void control.execute("review.wordCount", {}).then((counted) => live && setWords((counted as { words?: number } | undefined)?.words ?? null), () => undefined);
    const soon = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(count, settles);
    };
    count();
    window.addEventListener("keyup", soon, true);
    window.addEventListener("pointerup", soon, true);
    return () => {
      live = false;
      window.clearTimeout(timer);
      window.removeEventListener("keyup", soon, true);
      window.removeEventListener("pointerup", soon, true);
    };
  }, [on, control]);
  if (!on || words === null) return null;
  return <div className="live-count" role="status">{t("count.wordsLive", { count: words.toLocaleString() })}</div>;
}
