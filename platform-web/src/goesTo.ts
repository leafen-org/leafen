// Where an address goes, under the field it stands in: its host, large, whole
// and as the server looks it up. An address that only looks like the one meant
// is seen there for what it is, a letter of another script in its name or a
// host longer than the field shows, whether a person pasted it (hooks.ts) or
// an app filled it in (addresses.ts).
import { element } from "./parts";

/** The host an address goes to, "" while it is none; with `port`, of a host and a port alone too. */
export function hostOf(typed: string, { port = false } = {}): string {
  const said = typed.trim();
  const address = port && /^[^/\s]+:\d+$/u.test(said) ? `http://${said}` : said;
  return /^https?:\/\/[^/]/iu.test(address) && URL.canParse(address) ? new URL(address).hostname : "";
}

/** The line that says it after `label`, and what draws a host in it: none while there is none. */
export function goesTo(label: string): { line: HTMLElement; to(host: string): void } {
  const line = element("p", undefined, "goes"), at = element("bdi");
  line.setAttribute("role", "status");
  line.append(element("span", label, "muted"), at);
  line.hidden = true;
  return { line, to(host) {
    at.textContent = host;
    line.hidden = !host;
  } };
}
