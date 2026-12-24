// The messages linked to in what is being written: a pasted link's chip is named
// by whose message it is and where, and each has a small card under the words,
// which the writer may take away — the link then goes without one.
import { useEffect, useState, type RefObject } from "react";

import { addressesIn } from "./boxAddresses";
import { ForwardsInBox } from "./ForwardsInBox";
import { useCovered } from "./hidePeople";
import { linkedWords } from "./MessageMention";
import { messageAt, useLinkedMessages, type MessageAt } from "./messageLinks";
import { cardlessIn, setCardless } from "./simpleLink";
import type { Words } from "./words";

const chipsIn = (box: HTMLElement) => [...box.querySelectorAll<HTMLAnchorElement>("a[data-simple]")];

/** The messages a box links to, each once: its chips' and its addresses'. */
function messagesOf(box: HTMLElement): MessageAt[] {
  const found: MessageAt[] = [];
  for (const url of [...[...box.querySelectorAll("a[href]")].map((link) => link.getAttribute("href")!), ...addressesIn(box).map(String)]) {
    const at = messageAt(url);
    if (at && !found.some((one) => one.key === at.key)) found.push(at);
  }
  return found;
}

export function MessageLinksInBox(props: { t: Words; box: RefObject<HTMLDivElement | null>; names: Record<string, string>; me: string; cards: boolean; onChanged: () => void }) {
  const { t, box } = props;
  const [links, setLinks] = useState<MessageAt[]>([]);
  const [away, setAway] = useState<string[]>([]);
  useEffect(() => {
    const editor = box.current;
    if (!editor) return;
    let timer = 0;
    const look = () => {
      const now = messagesOf(editor), without = cardlessIn(editor).filter((url) => now.some((one) => one.url === url));
      setCardless(editor, without);
      setLinks((had) => (had.map((one) => one.url).join(" ") === now.map((one) => one.url).join(" ") ? had : now));
      setAway((had) => (had.join(" ") === without.join(" ") ? had : without));
    };
    const soon = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(look, 40);
    };
    soon();
    const seen = new MutationObserver(soon);
    seen.observe(editor, { childList: true, characterData: true, subtree: true });
    return () => {
      window.clearTimeout(timer);
      seen.disconnect();
    };
  }, [box]);
  const read = useLinkedMessages(links, props.names);
  const covered = useCovered(props.me);
  useEffect(() => {
    for (const chip of box.current ? chipsIn(box.current) : []) {
      const at = messageAt(chip.getAttribute("href") ?? "");
      const one = at ? read[at.key] : undefined;
      if (one === undefined) continue;
      const said = linkedWords(t, one, Boolean(one && covered(one.author)));
      chip.classList.add("m-message-link", one ? "m-mention" : "m-message-gone");
      if (chip.textContent !== said) chip.textContent = said;
    }
  });
  if (!props.cards) return null;
  const shown = links.flatMap((at) => (read[at.key] && !away.includes(at.url) ? [{ key: at.url, card: read[at.key]! }] : []));
  if (shown.length === 0) return null;
  return (
    <ForwardsInBox t={t} forwards={shown} names={props.names} removes={t("removePreview")} onRemove={(url) => {
      if (!box.current) return;
      const without = [...away, url];
      setCardless(box.current, without);
      setAway(without);
      props.onChanged();
    }} />
  );
}
