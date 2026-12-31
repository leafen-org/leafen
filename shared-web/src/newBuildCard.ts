// A service's screens say that the server went to a new build while they
// stay open (newVersion.ts followNewBuild): a small card in the window's
// corner, over the one saying whose sign-in it is where both show, in the documents'
// words — "A new version of the app is available", Refresh, and the press
// that puts it away — until the person takes it, as the documents' own notice
// stays. The card stops nothing: no cover, no focus taken. Refresh loads the
// page again, at the place its address names; the page is never loaded again
// by itself, as the person may be writing in it.
//
// It takes the corner's look and place as each service gives them
// (newBuildCard.css: its surface, ink, line, layer and offset), so a service has it as it starts, with one line: sayNewBuild. An
// installed app's page says a new version of the app the same way, in the
// same corner (showNewVersionCard).
import { makeRoomOver } from "./cardRoom";
import { closeMark } from "./closeMark";
import { standCard } from "./languageKnown";
import { followNewBuild } from "./newVersion";
import { newVersionWords } from "./newVersionWords";
import "./newBuildCard.css";

/**
 * Follows the build of a service's screens served under `base` (their
 * import.meta.env.BASE_URL), showing the card once the server serves another.
 */
export function sayNewBuild(base: string): void {
  if (typeof window === "undefined") return;
  followNewBuild(base, () => void standCard(drawCard, makeRoomOver));
}

/**
 * Shows the card in `language` for a screen that learns of a new version its
 * own way too: an installed app's page, whose app may be installed anew while
 * it is open (platform-web newVersion.ts).
 */
export function showNewVersionCard(language: string): void {
  const card = drawCard(language);
  document.body.append(card);
  makeRoomOver(card);
}

function drawCard(language: string): HTMLElement {
  const words = newVersionWords(language);
  const card = document.createElement("section");
  card.className = "leafen-new-version-card";
  card.lang = language;
  card.dataset.newVersionCard = "";
  card.setAttribute("role", "status");
  const line = document.createElement("p");
  line.className = "leafen-new-version-line";
  line.textContent = words.ready;
  const reload = document.createElement("button");
  reload.type = "button";
  reload.className = "leafen-new-version-reload";
  reload.textContent = words.reload;
  reload.addEventListener("click", () => {
    reload.disabled = true;
    window.location.reload();
  });
  const close = document.createElement("button");
  close.type = "button";
  close.className = "leafen-new-version-close";
  close.setAttribute("aria-label", words.dismiss);
  close.title = words.dismiss;
  close.append(closeMark());
  close.addEventListener("click", () => card.remove());
  card.append(line, reload, close);
  // Its keys are its own: Escape puts it away, and none reaches the screen under it.
  card.addEventListener("keydown", (event) => {
    event.stopPropagation();
    if (event.key === "Escape") card.remove();
  });
  return card;
}
