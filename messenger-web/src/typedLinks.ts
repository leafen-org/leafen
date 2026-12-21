// An address written as words in a message's text is a link, as Slack's: in
// the composer as it is typed (richtext.ts), and in an app's words as they are
// drawn. The server makes a message's own text so as it is sent, by the same
// rule (internal/messenger/typed_links.go).

/** An address typed or pasted as words: http(s)://…, or www.… (which opens
 * over http, as Slack's), up to a space, a < or > or a quote — its end's
 * stops and an unopened closing bracket left as words (trimmedLink). */
export const TYPED_LINK = /\b(?:https?:\/\/|www\.)[^\s<>"]+/gi;

// The stops an address's end leaves as words.
const STOPS = ".,;:!?'\"";

/** An address found as words without the stops at its end and the closing
 * brackets it didn't open. Read from its end a character at a time, its
 * brackets counted once and each one left off taken off the count, so the
 * work goes with its length whatever runs of stops or brackets it holds. */
export function trimmedLink(found: string): string {
  let end = found.length;
  while (end > 0 && STOPS.includes(found[end - 1]!)) end--;
  for (const [open, close] of [["(", ")"], ["[", "]"]] as const) {
    let opened = 0;
    let closed = 0;
    for (let at = 0; at < end; at++) {
      if (found[at] === open) opened++;
      else if (found[at] === close) closed++;
    }
    while (opened < closed && found[end - 1] === close) {
      end--;
      closed--;
    }
  }
  return found.slice(0, end);
}

// What Slack's text keeps as written: a code block (to the end where it
// isn't closed, as it is drawn), code in a line, what is between < and >.
const KEPT_AS_WRITTEN = /```[\s\S]*?(?:```|$)|`[^`\n]+`|<[^<>\n]*>/g;

function typedLinkOf(found: string): string {
  for (const sign of ["&lt;", "&gt;"]) {
    const at = found.indexOf(sign);
    if (at >= 0) return typedLinkOf(found.slice(0, at)) + found.slice(at);
  }
  const url = trimmedLink(found);
  if (url.length < 8) return found;
  const rest = found.slice(url.length);
  return /^www\./i.test(url) ? `<http://${url}|${url}>${rest}` : `<${url}>${rest}`;
}

/** Slack's text with the addresses written in it as words made links, as
 * Slack draws an app's words that aren't asked to be kept verbatim — the
 * server makes a message's own text so as it is sent (typed_links.go). */
export function linkTyped(text: string): string {
  let out = "";
  let from = 0;
  for (const kept of [...text.matchAll(KEPT_AS_WRITTEN), null]) {
    const at = kept ? kept.index : text.length;
    out += text.slice(from, at).replace(TYPED_LINK, typedLinkOf);
    if (!kept) break;
    out += kept[0];
    from = at + kept[0].length;
  }
  return out;
}
