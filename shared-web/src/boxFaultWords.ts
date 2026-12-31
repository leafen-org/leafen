// What is said once a box couldn't be drawn (boxApart.tsx), in every language.
import { languageRead, wordsFrom } from "./sharedWords";
import en from "./locales/en/boxFault.json";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/boxFault.json", { eager: true }), en);

/** That a window or menu closed, or that a part of the screen couldn't be shown; the rest is as it was. */
export const boxFaultWords = (closed: boolean): string => wordsIn(languageRead())(closed ? "closed" : "hidden");
