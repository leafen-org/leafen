// What a modifier being typed may name, as Slack offers it under the search
// box: people after from:, to: and with:, channels and people after in:, what a
// message holds after has:, how it is kept after is:, kinds of files after
// type:, the reader's own reactions after hasmy: — those whose names hold
// what is typed after the colon. The days (before: …) are picked on a month
// (Offers.tsx).
import type { ReactNode } from "react";

import { findEmoji, frequentlyUsed } from "../emoji";
import { EmojiFace } from "../EmojiFace";
import type { Channel, Person } from "../Frame";
import * as I from "../icons";
import { Avatar } from "../ui";
import type { Word, Words } from "../words";
import type { Modifier } from "./query";
import { calledBy } from "../peopleNames";

export type Offer = { value: string; label: string; mark: ReactNode; me?: boolean };
export type Known = { t: Words; people: Person[]; channels: Channel[] };

/** The kinds of files, as a search names them, and their words. */
export const FILE_KINDS: readonly [value: string, word: Word][] = [
  ["lists", "searchKindLists"], ["canvases", "searchKindCanvases"], ["documents", "searchKindDocuments"], ["emails", "searchKindEmails"],
  ["images", "searchKindImages"], ["pdfs", "searchKindPdfs"], ["presentations", "searchKindPresentations"], ["snippets", "searchKindSnippets"],
  ["spreadsheets", "searchKindSpreadsheets"], ["audio", "searchKindAudio"], ["videos", "searchKindVideos"],
];
const HAS: readonly [string, Word, ReactNode][] = [
  ["link", "searchHasLink", <I.LinkIcon size={16} />], ["pin", "searchHasPin", <I.Pin size={16} />],
  ["reaction", "searchHasReaction", <I.Smile size={16} />], ["file", "searchHasFile", <I.Files size={16} />],
];
const IS: readonly [string, Word, ReactNode][] = [
  ["saved", "searchIsSaved", <I.Bookmark size={16} />], ["todo", "todos", <I.CheckCircle size={16} />],
  ["thread", "thread", <I.Thread size={16} />], ["dm", "dms", <I.Bubbles size={16} />],
];

const person = (one: Person): Offer => ({ value: one.me ? "me" : `<@${one.id}>`, label: one.name, me: one.me, mark: <Avatar name={one.name} size={20} id={one.id} /> });
const channel = (one: Channel): Offer => ({ value: `<#${one.id}>`, label: one.name, mark: one.isPrivate ? <I.Lock size={16} /> : <I.Hash size={16} /> });
const emojis = (typed: string): Offer[] =>
  (typed ? findEmoji(typed, 40) : frequentlyUsed()).map((one) => ({ value: `:${one.name}:`, label: `:${one.name}:`, mark: <EmojiFace name={one.name} /> }));

/** What a modifier may name, undefined for one that names a day. */
export function offersOf(known: Known, modifier: Modifier, typed: string): Offer[] | undefined {
  const { t } = known;
  const part = typed.replace(/^[@#:<]+/, "").toLowerCase();
  const holds = (offer: Offer) => offer.label.toLowerCase().includes(part) || offer.value.includes(part);
  const called = (one: Person) => calledBy(one, part);
  const listed = (all: readonly [string, Word, ReactNode][]) => all.map(([value, word, mark]) => ({ value, label: t(word), mark })).filter(holds);
  if (modifier === "from" || modifier === "to" || modifier === "with") return known.people.filter(called).map(person).slice(0, 50);
  if (modifier === "in") {
    return [{ value: "activity", label: t("searchInActivity"), mark: <I.Bell size={16} /> }, ...known.channels.map(channel)].filter(holds).concat(known.people.filter(called).map(person)).slice(0, 50);
  }
  if (modifier === "has") return [...listed(HAS), ...emojis(part)];
  if (modifier === "hasmy") return emojis(part);
  if (modifier === "is") return listed(IS);
  if (modifier === "type") return FILE_KINDS.map(([value, word]) => ({ value, label: t(word), mark: <I.Files size={16} /> })).filter(holds);
  return undefined;
}
