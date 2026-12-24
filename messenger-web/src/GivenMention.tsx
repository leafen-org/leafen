// A canvas or a list linked to in a message, by its name and its sign as a
// person or a channel is named; one the reader can't open stays the address
// that was written, its name not said.
import { useGivenCard, type GivenLink } from "./givenLinks";
import * as I from "./icons";
import { words } from "./words";

export function GivenMention({ one, href, said }: { one: GivenLink; href: string; said: string }) {
  const card = useGivenCard(one);
  if (!card || "workflow" in card) return <a href={href} dir="ltr" target="_blank" rel="noreferrer noopener">{said}</a>;
  const list = "items" in card;
  return <a dir="auto" className="m-mention m-given-mention" href={href}>{list ? <I.ListTable size={14} /> : <I.Canvas size={14} />}{card.title || words()(list ? "untitledList" : "untitled")}</a>;
}
