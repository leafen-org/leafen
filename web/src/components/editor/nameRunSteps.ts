import { mergeTitleValues, sameTitle, type TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import { notePageHistoryStep, withinAnotherStep, type NotedStep } from "./pageUndo";

/** A name with its formatting, none as no spans. */
export type TypedName = { title: string; spans: readonly TextSpan[] };

const typedName = ({ title, spans }: TitleValue): TypedName => ({ title, spans: spans ?? [] });
const steppedEvent = "leafen:name-stepped";
type Run = { target: string; since: number; from: TypedName; to: TypedName; noted: NotedStep | null };
let run: Run | null = null, runs = 0;

/** How long after the first key of a run the next still goes into its step, as the lines quick keys make do (keyLineSteps). */
const RUN_JOINS_MS = 700;

/**
 * A name typed at each key — a database's, in its head or a rename box — is one step of ⌘Z for a run of typing: from
 * the name before it to the last typed under RUN_JOINS_MS after its first key, so words typed after a pause, or on and
 * on, come off a few letters at a time; its field left, or something else done, ends it too. `target` names whose name
 * it is, `write` writes one; a name typed back as it was leaves no step. Taken, it shows in the field typed in, which
 * keeps its caret (listenForSteppedName). `now` gives the name as it is held then: a step takes back or puts again what
 * was typed alone, what another wrote in it since staying, and is given the held one to be written on. `said`: the field
 * said `from` is what this key was typed on; words that came between two keys are no part of the first's step.
 */
export function noteNameTyped(pageId: string, target: string, from: TypedName, to: TypedName, write: (name: TypedName, on: TypedName | undefined) => unknown,
  { said = false, now: held }: { said?: boolean; now?: () => TypedName } = {}) {
  if (withinAnotherStep()) return;
  const now = performance.now(), going = run?.target === target && run.noted?.latest() ? run : null;
  const typing = going && !(said && !sameTitle(going.to, from)) ? going : null;
  if (typing && now - typing.since < RUN_JOINS_MS) {
    typing.to = to;
    if (!sameTitle(typing.from, to)) return;
    typing.noted?.drop();
    run = null;
    return;
  }
  // Typed on, it goes on from what was typed, the name saved maybe not there yet.
  const before = typing?.to ?? from;
  if (sameTitle(before, to)) return;
  const own: Run = { target, since: now, from: before, to, noted: null };
  own.noted = notePageHistoryStep(pageId, `name:${target}:${++runs}`, async (forward) => {
    run = null;
    const left = forward ? own.to : own.from, on = held?.();
    const name = on ? typedName(mergeTitleValues(forward ? own.from : own.to, left, on, true)) : left;
    document.dispatchEvent(new CustomEvent(steppedEvent, { detail: { target, name } }));
    return await write(name, on) !== false;
  });
  run = own;
  document.activeElement?.addEventListener("blur", () => { if (run === own) run = null; }, { once: true });
}

/** Hears the names a step writes, for a field to show what its own typing would hold off. */
export function listenForSteppedName(target: string, show: (name: TypedName) => void) {
  const heard = (event: Event) => {
    const detail = (event as CustomEvent<{ target: string; name: TypedName }>).detail;
    if (detail.target === target) show(detail.name);
  };
  document.addEventListener(steppedEvent, heard);
  return () => document.removeEventListener(steppedEvent, heard);
}
