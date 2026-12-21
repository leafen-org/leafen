// How the page's commands wait their turn at an engine. An engine has no more than 64 calls waiting for an answer at
// once and turns away one made past them ("… is busy: 64 calls are already waiting for an answer"), which whoever reads
// a refusal as nothing there — a quiet catch, a group of commands sent together (engineCalls.ts) while another group
// waits — took for an empty answer: a chip, a mark or a cell left out with nothing said. The page's calls wait here
// instead: no more than `room` of them at once, sent in the order they were made, each as one before it answers; and
// one the engine still turns away, its other callers having filled it meanwhile, is sent again after a frame, before
// any made after it.
import { drawn, type Control } from "./engineCalls";

/** Of the 64 an engine takes, the page's: the rest is for what the editor's package asks of it itself. */
export const room = 56;
/** How long a call is sent again while the engine is busy: as long as the engine waits for an answer to one of its own. */
const busyFor = 30_000;

const busy = (error: unknown) => error instanceof Error && error.message.includes("calls are already waiting for an answer");

type Waiting = { order: number; since: number; send: () => void };

/** An engine's `execute` whose calls wait their turn, as above. */
export function waitingRoom(execute: Control["execute"]): Control["execute"] {
  // Sent and not answered yet; how many were made; and whether the engine turned one away this frame.
  let out = 0;
  let made = 0;
  let held = false;
  const line: Waiting[] = [];
  const next = () => {
    while (!held && out < room && line.length) line.shift()!.send();
  };
  const again = (one: Waiting) => {
    const at = line.findIndex(({ order }) => order > one.order);
    line.splice(at < 0 ? line.length : at, 0, one);
    if (held) return;
    held = true;
    void drawn().then(() => ((held = false), next()));
  };
  return (command, parameters) => new Promise((resolve, reject) => {
    const one: Waiting = { order: made++, since: 0, send: () => {
      out++;
      one.since ||= Date.now();
      const answered = (error: unknown, answer?: unknown) => {
        out--;
        if (error === undefined) resolve(answer);
        else if (busy(error) && Date.now() - one.since < busyFor) again(one);
        else reject(error);
        next();
      };
      try {
        execute(command, parameters).then((answer) => answered(undefined, answer), (error: unknown) => answered(error ?? new Error(String(error))));
      } catch (error) {
        answered(error ?? new Error(String(error)));
      }
    } };
    line.push(one);
    next();
  });
}
