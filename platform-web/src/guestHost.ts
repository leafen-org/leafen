// Whose an app is, said beside its screen to someone with no account who may
// write something in it: the server that has it, and whom its administrator
// says to ask (internal/platform/guest_visits.go guestHost). Anyone can be sent
// a link, and an app draws what it likes in its own frame — another's sign, or
// Leafen's —, so this stands outside the frame, always, where the app can
// neither cover it nor write in it.
import { element, ownWords } from "./parts";
import { wordsIn, withNames } from "./words";

export type GuestHost = { server: string; contactName?: string; contact?: string };

/** An address mail goes to, as it stands: anything else a contact says is read, not pressed. */
const mailAddress = /^[^\s@<>"',;:]+@[^\s@<>"',;:]+\.[^\s@<>"',;:]+$/u;

/** The line that says whose the app is, for under its screen. */
export function hostLine(app: string, host: GuestHost, language: string): HTMLElement {
  const text = wordsIn(language, "guest");
  const line = element("footer", undefined, "guest-host");
  const whose = host.server ? withNames(text.host, { app, server: host.server }) : withNames(text.hostUnnamed, { app });
  line.append(ownWords(element("p", whose)));
  const name = host.contactName?.trim() ?? "", contact = host.contact?.trim() ?? "";
  if (name || contact) {
    const asks = element("p", `${text.contact} `);
    if (name) asks.append(ownWords(element("bdi", name)), contact ? " · " : "");
    if (contact) {
      const reached = ownWords(element(mailAddress.test(contact) ? "a" : "bdi", contact));
      if (reached instanceof HTMLAnchorElement) reached.href = `mailto:${contact}`;
      asks.append(reached);
    }
    line.append(asks);
  }
  // Longer than its place in a low window, it is scrolled by the keys too.
  new ResizeObserver(() => {
    if (line.scrollHeight > line.clientHeight) line.tabIndex = 0;
    else line.removeAttribute("tabindex");
  }).observe(line);
  return line;
}
