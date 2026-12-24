// A link an app's screen asks for to hand on — a place in the app, an invite
// link — where the server opens on its own computer alone: whoever it was sent
// to would open nothing by it, so there is none (internal/platform/app_link.go
// refuseHandOn). The app hears not_set with the sentence to show; and its
// person, who pressed for the link, is shown it in a window over the app's
// screen as well, with the way to outside access for the server's
// administrator, who alone turns it on.
import { openWindow, windowBusy } from "./appWindow";
import { element } from "./parts";
import { refusal } from "./refusals";
import { wordsIn } from "./words";

/** The server's no: `at` is where an administrator turns outside access on, left out for anyone else. */
export type SaidOnlyHere = { onlyHere?: unknown; at?: unknown };

/** What stands where the window is drawn: how a page is opened, and room for a window in a page's place. */
export type Shows = { open: (path: string) => void; roomFor?: () => () => void };

/** What the app's screen is told: not_set, in words for whoever is there. */
export function onlyHere(language: string, said: SaidOnlyHere, account: boolean): { ok: false; error: string; message: string } {
  const { message } = refusal(language, account && typeof said.at !== "string" ? "only_here_ask" : "only_here");
  return { ok: false, error: "not_set", message };
}

/** Tells the person too, where they pressed for the link and no other window stands; done as it closes. */
export async function showOnlyHere(language: string, said: SaidOnlyHere, { open, roomFor }: Shows, pressed: boolean): Promise<void> {
  if (!pressed || await windowBusy()) return;
  const text = wordsIn(language, "onlyHere"), leave = element("button", text.close), at = said.at;
  leave.type = "button";
  const back = roomFor?.();
  await openWindow({ asked: true, language, label: text.title, name: { onlyHere: "" }, first: () => leave, draw: (over) => {
    leave.addEventListener("click", () => over.close(true));
    const acts = element("div", undefined, "acts");
    if (typeof at === "string") {
      const turnOn = element("button", text.turnOn, "first");
      turnOn.type = "button";
      turnOn.addEventListener("click", () => {
        over.close(true);
        open(at);
      });
      acts.append(turnOn);
    }
    acts.append(leave);
    over.card.replaceChildren(element("h2", text.title), element("p", onlyHere(language, said, true).message), acts);
  } });
  back?.();
}
