import i18next from "i18next";
import type { NoticeSaid, SaidWords } from "@/commentWire.generated";
import { activeDateLocale } from "@/lib/i18n";
import { moveSourceName } from "@/lib/moveSourceName";
import { moveSourceSentence } from "@/lib/moveSourceWords";

/**
 * What one of Leafen's own notices says — an import's end, a login an agent
 * approved, a move's stages — in the screen's language. The server keeps which
 * line of the catalog it is (updatesPanel.json, said) and what stands in it,
 * not its words alone, which stay in the language the notice came in. "" where
 * the catalog has no such line, a newer server's: its words then say it.
 */
export function noticeSaidTitle(said: NoticeSaid | undefined) {
  return said?.title ? moveSourceSentence(saidWords(said.title), moveSourceName(said)) : "";
}

export function noticeSaidLine(said: NoticeSaid | undefined) {
  return said?.line ? moveSourceSentence(saidWords(said.line), moveSourceName(said)) : "";
}

function saidWords(words: SaidWords): string {
  if (words.key) {
    const key = `updatesPanel:said.${words.key}`, count = words.of?.count?.count;
    if (!i18next.exists(key, { count })) return "";
    const places = Object.entries(words.of ?? {}).map(([place, value]) => [place, place === "count" ? count : saidWords(value)] as const);
    if (places.some(([, value]) => value === "")) return "";
    return i18next.t(key, Object.fromEntries(places));
  }
  if (words.count !== undefined) return String(words.count);
  return words.day ? saidDay(words.day, words.zone, words.timed) : words.text ?? "";
}

/** A day by the calendar of the zone it was reckoned in, or of this device where it names none a browser knows. */
function saidDay(day: number, zone: string | undefined, timed: boolean | undefined) {
  const at = new Date(day), locale = activeDateLocale();
  const said = (timeZone?: string) => [
    at.toLocaleDateString(locale, { dateStyle: "long", timeZone }), ...(timed ? [at.toLocaleTimeString(locale, { timeStyle: "short", timeZone })] : []),
  ].join(" ");
  try {
    return said(zone);
  } catch {
    return said();
  }
}
