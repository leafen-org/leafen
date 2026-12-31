// The two cards about a server's earlier address, in the corner and the look
// the new-version card has (newBuildCard.ts), drawn without React, as every
// app's screens show them: at the earlier address, that something this browser
// keeps there hasn't gone, so it stays there (sendsFirst.ts); at the new one,
// that something was left at the earlier one (leftAtEarlier.ts). They ask
// nothing and stop nothing: no cover, no focus taken.
import { makeRoomOver } from "./cardRoom";
import { closeMark } from "./closeMark";
import { standCard } from "./languageKnown";
import { wordsFrom } from "./sharedWords";
import en from "./locales/en/earlierAddress.json";
import "./newBuildCard.css";
import "./earlierAddressCards.css";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/earlierAddress.json", { eager: true }), en);
type Press = { said: string; press: () => void };

function card(language: string, line: string, presses: Press[], close: { said: string; press: () => void }): HTMLElement {
  const box = document.createElement("section");
  box.className = "leafen-new-version-card leafen-earlier-address-card";
  box.lang = language;
  box.dataset.earlierAddress = "";
  box.setAttribute("role", "status");
  const text = document.createElement("p");
  text.className = "leafen-new-version-line";
  text.textContent = line;
  const closer = document.createElement("button");
  closer.type = "button";
  closer.className = "leafen-new-version-close";
  closer.setAttribute("aria-label", close.said);
  closer.title = close.said;
  closer.append(closeMark());
  closer.addEventListener("click", close.press);
  const row = document.createElement("div");
  row.className = "leafen-earlier-address-presses";
  for (const { said, press } of presses) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "leafen-new-version-reload";
    button.textContent = said;
    button.addEventListener("click", press);
    row.append(button);
  }
  box.append(text, closer, ...(presses.length ? [row] : []));
  // Its keys are its own: Escape puts it away, and none reaches the screen under it.
  box.addEventListener("keydown", (event) => {
    event.stopPropagation();
    if (event.key === "Escape") close.press();
  });
  return box;
}

// Put away, the first card stays so on this page: what it says goes on being so.
let putAway = false;

/** Says that some of what this browser keeps here hasn't gone, with the parts of Leafen that keep it to open. Answers how to take it away. */
export function saysWhatStays<Part extends "pages" | "messenger" | "drive" | "office">(parts: Part[], opens: Record<Part, string>, goOn: () => void): () => void {
  if (putAway) return () => undefined;
  const away = standCard((language) => {
    const words = wordsIn(language);
    return card(language, words("stays"), [
      ...parts.map((part) => ({ said: words("opens").replace("{{part}}", words(part)), press: () => window.location.assign(opens[part]) })),
      { said: words("goOn"), press: goOn },
    ], { said: words("dismiss"), press: () => { putAway = true; away(); } });
  }, makeRoomOver);
  return away;
}

/**
 * Says that something of this browser's is still at the earlier address, with the press that opens it; with none, what
 * the Leafen app couldn't bring along yet. Answers how to take it away.
 */
export function saysWhatWasLeftAt(address: string, open: (() => void) | null, forget: () => void): () => void {
  return standCard((language) => {
    const words = wordsIn(language), line = words(open ? "left" : "leftInApp").replace("{{address}}", new URL(address).host);
    return card(language, line, open ? [{ said: words("openEarlier"), press: open }] : [], { said: words("dismiss"), press: forget });
  }, makeRoomOver);
}
