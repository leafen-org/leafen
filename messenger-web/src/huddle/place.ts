// Where a huddle goes on, as its words name it — "Huddle in
// #plans" for a channel, "Huddle with Ada" for a direct message — and the
// keys that begin, leave and mute one from anywhere.
import type { Words } from "../words";

/** A huddle's conversation: a channel by its name, a direct message by its
 * people's names; whether a huddle may be begun there (not with oneself or
 * an app). */
export type HuddlePlace = { id: string; name: string; channel: boolean; able: boolean };

const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

/** ⌘⌥⇧H (Ctrl+Alt+Shift+H elsewhere): a huddle begun, joined or left. */
export const isHuddleKey = (event: KeyboardEvent) =>
  (MAC ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey) && event.altKey && event.shiftKey && event.code === "KeyH";
/** ⇧⌘Space (Ctrl+Shift+Space elsewhere): the microphone muted or not. */
export const isMuteKey = (event: KeyboardEvent) =>
  (MAC ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey) && !event.altKey && event.shiftKey && event.code === "Space";
/** The huddle key as a tooltip writes it. */
export const huddleKeyWords = MAC ? "⌘ Option Shift H" : "Ctrl Alt Shift H";

/** The huddle's name: "Huddle in #plans", "Huddle with Ada". */
export const huddleTitle = (t: Words, place: HuddlePlace | null) =>
  !place ? t("huddle") : place.channel ? t("huddleIn", { channel: place.name }) : t("huddleWith", { names: place.name });

/** Beginning or joining one there: "Start huddle in #plans", "Start huddle with Ada". */
export const huddleStartWords = (t: Words, place: HuddlePlace | null, going: boolean) =>
  place && !place.channel
    ? t(going ? "huddleJoinWith" : "huddleStartWith", { names: place.name })
    : t(going ? "huddleJoinIn" : "huddleStartIn", { channel: place?.name ?? "" });
