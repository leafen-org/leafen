// A change asked of the server: its answer is always read. One refused — the
// line down, too many asked, a channel left — is put back where it showed
// already and said to the reader; nothing a person did seems done when it
// isn't. (The check scripts/check-answers.mjs keeps callMethod's answers from
// being dropped anywhere else.)
import { callMethod, type Answered, type Contracted, type SlackAnswer } from "./api";
import { broadcast } from "./liveBus";

/** Says at the corner why something couldn't be done — the server's refusal, by
 * its code —, marked as what failed and never as something done (useTold). */
export function sayWhy(why: string, detail = "") {
  broadcast({ type: "refused", why, detail });
}

/** The same, in words of its own; with again, a way to try it once more while it is said. */
export function sayCant(words: string, again?: () => void) {
  broadcast({ type: "refused", words, ...(again ? { again } : {}) });
}

/** Says at the corner that something was done, where nothing else shows it;
 * with undo, a way to take it back while it is said. */
export function sayDone(words: string, undo?: () => void) {
  broadcast({ type: "done", words, ...(undo ? { undo } : {}) });
}

/** Says that something is gone for good — a canvas deleted —, in a notice at the window's top
 * corner with a bin. */
export function sayGone(words: string) {
  broadcast({ type: "done", words, gone: true });
}

/** Says what became of a to-do, with the way to the to-dos: done, or — its
 * reminder taken away — cleared (erased). */
export function sayTodo(words: string, erased = false) {
  broadcast({ type: "done", words, todo: true, erased });
}

/** Says something done to a screen reader alone, where the screen shows it by itself (SaidAloud.tsx). */
export function sayAloud(words: string) {
  broadcast({ type: "aloud", words });
}

/** Asks for a change; whether it went. Refused, it is put back and said. */
export async function act(method: string, args: Record<string, string> | FormData = {}, putBack?: () => void): Promise<boolean> {
  return (await acted(method, args, putBack)).ok;
}

/** The same, answering what the server said. */
export async function acted<Method extends keyof Contracted>(method: Method, args?: Record<string, string> | FormData, putBack?: () => void): Promise<Answered<Contracted[Method]>>;
export async function acted(method: string, args?: Record<string, string> | FormData, putBack?: () => void): Promise<SlackAnswer>;
export async function acted(method: string, args: Record<string, string> | FormData = {}, putBack?: () => void): Promise<SlackAnswer> {
  const answer = await callMethod(method, args);
  if (!answer.ok) {
    putBack?.();
    sayWhy(answer.error, typeof answer.detail === "string" ? answer.detail : "");
  }
  return answer;
}
