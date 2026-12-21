// Words written for a comment and not sent yet: closing the page would lose them, so the browser asks
// first, as the original's page does and as over changes the drive hasn't (saves.ts).
import { useEffect, useRef } from "react";
import { losesTab } from "@leafen/shared-web/tabRest";
import { onMac } from "./menus/keys";

const held = new Set<object>();
const leaving = (event: BeforeUnloadEvent) => event.preventDefault();

losesTab(() => held.size > 0);

/** Whether `who` holds words not sent. */
export function holdDraft(who: object, holds: boolean) {
  if (holds) held.add(who);
  else held.delete(who);
  if (held.size) window.addEventListener("beforeunload", leaving);
  else window.removeEventListener("beforeunload", leaving);
}

/** Holds the page while a box of a screen has words not sent. */
export function useDraft(holds: boolean) {
  const who = useRef({});
  useEffect(() => {
    const one = who.current;
    holdDraft(one, holds);
    return () => holdDraft(one, false);
  }, [holds]);
}

/**
 * The same for a comment's card in the word processor, which the engine draws and tells nothing of: what is typed
 * while a card is chosen and the page hasn't the keys is the card's, until its Save, its Cancel or the page is
 * pressed, or a key that does as much. Answers how to stop.
 */
export function watchCardDraft(control: { uiInspect: () => Promise<unknown> }): () => void {
  const who = {};
  let turn = 0;
  const typed = async () => {
    const mine = ++turn;
    const seen = (await control.uiInspect().catch(() => null)) as { balloon?: unknown; focused?: boolean } | null;
    if (mine === turn) holdDraft(who, (seen?.balloon ?? null) !== null && seen?.focused === false);
  };
  const done = () => (turn++, holdDraft(who, false));
  const key = (event: KeyboardEvent) => {
    if (event.key === "Escape" || (event.key === "Enter" && (onMac ? event.metaKey : event.ctrlKey))) done();
    else if (event.key.length === 1 || event.key === "Process") void typed();
  };
  window.addEventListener("keydown", key, true);
  window.addEventListener("compositionend", typed, true);
  window.addEventListener("pointerdown", done, true);
  return () => {
    done();
    window.removeEventListener("keydown", key, true);
    window.removeEventListener("compositionend", typed, true);
    window.removeEventListener("pointerdown", done, true);
  };
}
