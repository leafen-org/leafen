// An invite link just made, shown over the app's screen: its address to
// read, a button that copies it, how long it lets people in, and that the
// app's own address lets in no one without an account, which is what people
// send who copy it from the address bar. The app draws the link where it
// asked for it as well; this window is for where that comes to nothing. The
// person's press was made here, in Leafen's window, so the app's screen may
// put nothing on the clipboard any more; and over plain http, on a network
// at home, a browser gives an app's screen no clipboard at all.
import { copyText, copyTextWith } from "@leafen/shared-web/copyText";
import { openWindow, type AppWindow } from "./appWindow";
import { element } from "./parts";
import { wordsIn } from "./words";

/** `open` says the app's own address lets anyone in too (internal/platform/guest_visits.go). */
export type GuestLink = { url: string; expires: string; open?: boolean };

/** Draws the link in a window, in place of what stood there; answers what has the focus: the address, chosen whole. */
export function drawLink(over: AppWindow, link: GuestLink, language: string): HTMLElement {
  const text = wordsIn(language, "guests");
  const address = element("input", undefined, "link");
  address.readOnly = true;
  address.value = link.url;
  address.dir = "ltr";
  address.setAttribute("aria-label", text.madeTitle);
  // Chosen whole, a long one shown from where it begins.
  address.addEventListener("focus", () => {
    address.select();
    requestAnimationFrame(() => { address.scrollLeft = 0; });
  });
  const copy = element("button", text.copy, "first");
  copy.type = "button";
  copy.dataset.guestLinkCopy = "";
  copy.setAttribute("aria-live", "polite");
  copy.addEventListener("click", async () => {
    // A browser that copies nothing leaves the address chosen, to copy by hand.
    let copied = true;
    copyTextWith({ byHand: () => {
      copied = false;
      address.focus();
    } });
    await copyText(link.url);
    copy.textContent = copied ? text.copied : text.copy;
  });
  const leave = element("button", text.close);
  leave.type = "button";
  leave.addEventListener("click", () => over.close(true));
  const acts = element("div", undefined, "acts");
  acts.append(copy, leave);
  over.card.setAttribute("aria-label", text.madeTitle);
  over.card.dataset.guestLink = "";
  over.card.replaceChildren(element("h2", text.madeTitle), element("p", text.made.replaceAll("{time}", until(link.expires, language))), address,
    ...(link.open ? [] : [element("p", text.madeAlone, "muted")]), acts);
  return address;
}

/** Shows a link in a window of its own; done as it closes. */
export async function showLink(link: GuestLink, language: string): Promise<void> {
  let address: HTMLElement | undefined;
  await openWindow({ asked: true, language, label: wordsIn(language, "guests").madeTitle, first: () => address, draw: (over) => {
    address = drawLink(over, link, language);
  } });
}

/** When a link ends, as its person reads a time: the day too, where that is another. */
function until(expires: string, language: string): string {
  const at = new Date(expires), today = at.toDateString() === new Date().toDateString();
  return new Intl.DateTimeFormat(language, { ...(today ? {} : { month: "long", day: "numeric" }), hour: "numeric", minute: "2-digit" }).format(at);
}
