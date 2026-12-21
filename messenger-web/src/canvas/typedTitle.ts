// A canvas's title as it is being typed, for what names the canvas beside it
// — its tab at a conversation's top, its head — to follow each letter as
// Slack's do, before the server keeps it (a second after the last).
import { useState } from "react";

import { broadcast, useLive } from "../liveBus";

const typed = new Map<string, string>();
const forgetting = new Map<string, number>();

/** The title its editor has now, local edits and others' alike. */
export function typeTitle(file: string, title: string) {
  window.clearTimeout(forgetting.get(file));
  forgetting.delete(file);
  if (typed.get(file) === title) return;
  typed.set(file, title);
  broadcast({ type: "canvas_title_typed", file });
}

/** Its editor closed: what the server keeps names it again, once kept. */
export function forgetTitle(file: string) {
  window.clearTimeout(forgetting.get(file));
  forgetting.set(
    file,
    window.setTimeout(() => {
      forgetting.delete(file);
      if (typed.delete(file)) broadcast({ type: "canvas_title_typed", file });
    }, 3000),
  );
}

/** A canvas's name as typed on this screen, or as kept when it isn't open. */
export function useTypedTitle(): (file: string, kept: string) => string {
  const [, setTurn] = useState(0);
  useLive((event) => {
    if (event.type === "canvas_title_typed") setTurn((turn) => turn + 1);
  });
  return (file, kept) => typed.get(file) ?? kept;
}
