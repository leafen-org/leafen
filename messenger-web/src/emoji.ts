// The messenger's emoji, by Slack's short names (emoji.generated.json, made
// by scripts/generate-emoji.mjs from iamcal's emoji-datasource): each name's
// character, the picker's categories, finding by name, the ones the reader
// uses most, and skin tones (the reader's, and an emoji's character and name
// in one).
import { useSyncExternalStore } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import catalog from "./emoji.generated.json";
import { keep, kept, keptJSON } from "./kept";

// An emoji of the workspace's own has a picture in place of a character.
export type Emoji = { char: string; name: string; names: string[]; picture?: string };
export type Category = { id: string; emojis: Emoji[] };

export const CATEGORIES: Category[] = (catalog.categories as { id: string; emojis: string[][] }[]).map((category) => ({
  id: category.id,
  emojis: category.emojis.map(([char, ...names]) => ({ char, name: names[0], names })),
}));

const BY_NAME = new Map<string, Emoji>();
for (const category of CATEGORIES) for (const emoji of category.emojis) for (const name of emoji.names) BY_NAME.set(name, emoji);

// The emoji the workspace's people added (emoji.list): each name's picture,
// or the emoji it is another name of.
let own = new Map<string, string>();
let ownVersion = 0;
const ownHeard = new Set<() => void>();

/** Hears as the workspace's own emoji change. */
export function onOwnEmoji(listener: () => void): () => void {
  ownHeard.add(listener);
  return () => void ownHeard.delete(listener);
}
export const ownEmojiCount = () => ownVersion;

/** Reads the workspace's own emoji: what couldn't be read leaves those
 * there were. */
export async function loadOwnEmoji() {
  const answer = await callMethod("emoji.list");
  if (!answer.ok) return;
  own = new Map(Object.entries((answer.emoji as Record<string, string> | undefined) ?? {}));
  ownVersion += 1;
  for (const listener of ownHeard) listener();
}

const standsFor = (name: string) => {
  const value = own.get(name);
  return value?.startsWith("alias:") ? value.slice("alias:".length) : undefined;
};

/** The picture of an emoji of the workspace's own. */
export function ownEmojiPicture(name: string): string | undefined {
  const value = own.get(standsFor(name) ?? name);
  return value && !value.startsWith("alias:") ? value : undefined;
}

/** The workspace's own emoji, by name. */
export function ownEmojis(): Emoji[] {
  return [...own.keys()].map((name) => ({ char: emojiChar(name) ?? "", name, names: [name], picture: ownEmojiPicture(name) })).filter((one) => one.char || one.picture);
}

// The emoji's names on a Korean screen and the words they are found by
// (emoji.ko.generated.json, Unicode's CLDR), read for one only.
type LocalNames = { names: Record<string, string>; words: Record<string, string[]> };
let local: LocalNames | null = null;
let localVersion = 0;
const localHeard = new Set<() => void>();

// The screen's language the names were last asked in.
let asked = "";
const named = (names: LocalNames | null) => {
  local = names;
  localVersion += 1;
  localHeard.forEach((heard) => heard());
};

/** Reads the emoji's names in the screen's language, where it has them;
 * a screen turned to a language without them reads their own names again. */
export async function loadEmojiNames(language: string) {
  asked = language;
  if (!language.startsWith("ko")) return void (local && named(null));
  if (local) return;
  const read = (await import("./emoji.ko.generated.json")).default as unknown as LocalNames;
  // Turned to another language while they came.
  if (asked === language && !local) named(read);
}

/** The emoji's names read in the screen's language, to draw again with. */
export const useEmojiNames = () =>
  useSyncExternalStore((heard: () => void) => (localHeard.add(heard), () => void localHeard.delete(heard)), () => localVersion);

/** An emoji's name as the screen says it: in its language where it has one
 * ("_" between words, as Slack's; spaced, for a sentence). */
export function emojiTitle(name: string, spaced = false): string {
  const bare = name.split("::")[0]!;
  const named = local?.names[emojiNamed(bare)?.name ?? bare] ?? bare;
  return spaced ? named.replace(/_/g, " ") : named;
}

/** An emoji by any of its names (a skin tone after "::" is let go). */
export function emojiNamed(name: string): Emoji | undefined {
  const bare = name.split("::")[0]!;
  return BY_NAME.get(standsFor(bare) ?? bare) ?? ownEmojis().find((one) => one.name === bare);
}

/** The words an emoji is found by: its names, and in the screen's language
 * its name there and the words for it. */
const foundBy = (emoji: Emoji): string[] =>
  local?.names[emoji.name] ? [...emoji.names, local.names[emoji.name]!, ...(local.words[emoji.name] ?? [])] : emoji.names;

/** The name of an emoji the words found it by. */
export function matchedName(emoji: Emoji, words: string): string {
  const wanted = words.trim().toLowerCase().replace(/^:|:$/g, "");
  return emoji.names.find((name) => name.startsWith(wanted)) ?? emoji.names.find((name) => name.includes(wanted)) ?? emoji.name;
}

/** Emoji whose names hold the words: those a name starts with them first,
 * then those a word for them in the screen's language starts with, then the
 * rest holding them. */
export function findEmoji(words: string, limit = 120): Emoji[] {
  const wanted = words.trim().toLowerCase().replace(/^:|:$/g, "");
  if (!wanted) return [];
  const tiers: Emoji[][] = [[], [], []];
  for (const emojis of [ownEmojis(), ...CATEGORIES.map((category) => category.emojis)]) {
    for (const emoji of emojis) {
      const named = local?.names[emoji.name] ? [...emoji.names, local.names[emoji.name]!] : emoji.names;
      const found = foundBy(emoji);
      if (named.some((name) => name.startsWith(wanted))) tiers[0]!.push(emoji);
      else if (found.some((name) => name.startsWith(wanted))) tiers[1]!.push(emoji);
      else if (found.some((name) => name.includes(wanted))) tiers[2]!.push(emoji);
    }
  }
  return tiers.flat().slice(0, limit);
}

const USED = "emoji-used";
// What Slack's picker shows as frequently used before one has used any.
const FIRST_USED = ["white_check_mark", "slightly_smiling_face", "heart", "+1", "100"];

/** The reader's most used emoji, Slack's five until they use some. */
export function frequentlyUsed(): Emoji[] {
  const used = Object.entries(keptJSON<Record<string, number>>(USED, {}))
    .sort((a, b) => b[1] - a[1])
    .map(([name]) => name);
  const names = [...used, ...FIRST_USED.filter((name) => !used.includes(name))].slice(0, Math.max(5, Math.min(used.length, 18)));
  return names.map((name) => emojiNamed(name)).filter((emoji): emoji is Emoji => Boolean(emoji));
}

/** Counts an emoji the reader used, for the frequently used row. */
export function noteUsed(name: string) {
  const counts = keptJSON<Record<string, number>>(USED, {});
  counts[name] = (counts[name] ?? 0) + 1;
  keep(USED, JSON.stringify(counts));
}

// The emoji that take one skin tone (all but those of two people), from the
// data; Slack's tones are skin-tone-2 … skin-tone-6, 1 none.
const SKIN = new Set<string>(catalog.skin as string[]);
export const TONES = [1, 2, 3, 4, 5, 6];

/** An emoji's character in a skin tone: the tone's modifier after its first
 * character (in place of a following variation selector), as the data has it. */
export function tonedChar(emoji: Emoji, tone: number): string {
  if (tone < 2 || !SKIN.has(emoji.char)) return emoji.char;
  const [first, ...rest] = [...emoji.char];
  if (rest[0] === "️") rest.shift();
  return first + String.fromCodePoint(0x1f3fb + tone - 2) + rest.join("");
}

/** An emoji's Slack name in a skin tone ("wave::skin-tone-3"), or its own. */
export function tonedName(emoji: Emoji, tone: number): string {
  return tone >= 2 && SKIN.has(emoji.char) ? `${emoji.name}::skin-tone-${tone}` : emoji.name;
}

/** The character a Slack emoji name stands for, its skin tone worn. */
export function emojiChar(name: string): string | undefined {
  const [base, skin] = name.split("::");
  const emoji = BY_NAME.get(standsFor(base!) ?? base!);
  const tone = /^skin-tone-([2-6])$/.exec(skin ?? "");
  return emoji && tonedChar(emoji, tone ? Number(tone[1]) : 1);
}

const TONE = "skin-tone";

/** The reader's skin tone, and whether they chose one. */
export function skinTone(): { tone: number; chosen: boolean } {
  const tone = Number(kept(TONE));
  return tone >= 1 && tone <= 6 ? { tone, chosen: true } : { tone: 1, chosen: false };
}

/** Keeps the reader's skin tone here and on the server (Slack's
 * preferred_skin_tone), for their other devices. */
export function setSkinTone(tone: number) {
  keep(TONE, String(tone));
  void act("users.prefs.set", { name: "preferred_skin_tone", value: String(tone) });
}

/** The skin tone the server keeps, as another window of the reader set it. */
export function skinToneFrom(value: unknown) {
  keep(TONE, typeof value === "string" ? value : "");
}

/** Reads the skin tone the server keeps as the messenger opens; one chosen
 * here before the server kept any goes to the server. */
export async function loadSkinTone() {
  const answer = await callMethod("users.prefs.get", {});
  if (!answer.ok) return;
  const kept = (answer.prefs as Record<string, string> | undefined)?.preferred_skin_tone;
  const here = skinTone();
  if (kept === undefined && here.chosen) setSkinTone(here.tone);
  else skinToneFrom(kept);
}
