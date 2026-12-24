// What is copied in an engine's document put on the computer's clipboard, one copy at a time and by the page alone. The
// engine's web build puts its plain words there by itself as well, at each copy and cut, and a browser takes two at once
// for one: whichever ends last leaves the words without their formatting, or the formatting alone, which pastes as
// nothing where only words go in — and what was copied before is gone.
import { aloneOnClipboard, copyParts } from "@leafen/shared-web/copyParts";
import { frame } from "../editorTakes";
import type { CopiedCells } from "./carriedCells";
import { tableOf, wordless } from "./clipboardKeys";

/** The copy being put there, or the last one. */
let last: Promise<unknown> = Promise.resolve();

/**
 * Puts `copying` there, every app's one way, begun with the press before the engine has answered, as a browser asks —:
 * "put", "refused" by the browser, or "nothing" to copy, which leaves the clipboard as it is. An `object` without words
 * is put as the mark its engine's own copy is known by. `cut` takes it out of the file, once it is there and only then.
 */
export async function ontoClipboard(copying: Promise<CopiedCells>, object: Promise<boolean>, cut?: () => Promise<unknown>): Promise<"put" | "refused" | "nothing"> {
  const before = last;
  const words = copying.then(async ({ text }) => text || ((await object) ? wordless : Promise.reject(new Error("nothing"))));
  const rich = copying.then(({ text, html }) => html || (text ? tableOf(text) : ""));
  const after = <T>(made: Promise<T>) => before.then(() => made);
  const putting = copyParts({ "text/plain": after(words), "text/html": after(rich) });
  const work = async () => {
    const put = await putting;
    if (put && cut) await cut();
    // The engine puts its own there as it draws, after it has answered.
    await frame();
    return put;
  };
  // The engine puts there what it answered the copy with, and none for an object without words, which would leave the
  // clipboard empty. Another's words, a link copied beside the document meanwhile, go on it after this one.
  const goes = async (text: string) => {
    const [there, made] = await Promise.all([putting, copying.catch(() => null)]);
    return Boolean(text) && !(there && text === made?.text);
  };
  const done = before.then(() => aloneOnClipboard(work, goes));
  last = done.catch(() => undefined);
  if (await done) return "put";
  return (await words.catch(() => "")) ? "refused" : "nothing";
}
