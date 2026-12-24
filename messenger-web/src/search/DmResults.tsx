// The direct messages a search finds: not the messages in them but the
// conversations, found by their people's names (the reader's own among them;
// client.dms with query), the newest first — each its people ("Tester B, Tester
// A", one's own "Tester A (나)"), the searched words lit, when its newest
// message came and that message's words; kept to those with someone ("대화
// 상대", with:). Pressed, one opens beside the results.
import "./found.css";
import { callMethod } from "../api";
import { preview, type DmsOf, type Raw } from "../dmRows";
import type { Person } from "../Frame";
import { useCovered } from "../hidePeople";
import * as I from "../icons";
import { clockShape } from "../myPrefs";
import { otherName } from "../peopleNames";
import { ReadEnd } from "../ReadEnd";
import { Avatar } from "../ui";
import { useRead, type Read } from "../useRead";
import { formatNumber, type Words } from "../words";
import { Dropping, Found, type Choice } from "./Filters";
import { valuesOf, without, type Modifier } from "./query";
import { Counted, NoResults } from "./Sorting";
import { listed, noted } from "../namesSaid";

const MODIFIERS: Modifier[] = ["from", "to", "with", "in", "has", "hasmy", "is", "type", "before", "after", "on", "during"];

// Names' words lit where a searched word starts one.
function litNames(text: string, words: string[]) {
  const starts = words.filter(Boolean).map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  if (starts.length === 0) return text;
  return text.split(new RegExp(`((?<![\\p{L}\\p{N}])(?:${starts.join("|")}))`, "giu")).map((part, at) => (at % 2 === 1 ? <mark key={at} className="m-search-lit">{part}</mark> : part));
}

/** When a found direct message's newest message came: its time today, its
 * weekday within the week, else its day. */
function dmWhen(language: string, ts?: string): string {
  if (!ts) return "";
  const at = new Date(Number(ts) * 1000);
  const now = new Date();
  if (at.toDateString() === now.toDateString()) return new Intl.DateTimeFormat(language, clockShape()).format(at);
  const days = (new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime() - new Date(at.getFullYear(), at.getMonth(), at.getDate()).getTime()) / 86_400_000;
  if (days < 7) return new Intl.DateTimeFormat(language, { weekday: "long" }).format(at);
  return new Intl.DateTimeFormat(language, at.getFullYear() === now.getFullYear() ? { month: "long", day: "numeric" } : { year: "numeric", month: "long", day: "numeric" }).format(at);
}

export function useDmResults(o: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  writers: Person[];
  line: string;
  words: string[];
  on: boolean;
  open: string;
  onOpen: (raw: Raw) => void;
  onLine: (line: string) => void;
}) {
  const { t, names, me } = o;
  const covered = useCovered(me);
  const read = useRead<Raw>(o.on ? `dms|${o.line}` : "", async (cursor) => {
    const answer = await callMethod("client.dms", { query: o.line, limit: "100", cursor });
    return answer.ok ? { items: answer.ims, next: answer.response_metadata.next_cursor } : { why: answer.error };
  });
  const of: DmsOf = { t, language: o.language, me: { id: me, name: names[me] ?? "" }, names, groups: [], people: [] };
  // Its people as a result says them: the others, then the reader in a direct
  // message of two; the reader alone in their own.
  const title = (raw: Raw) => {
    const channel = raw.channel;
    if (channel.is_mpim) return channel.name && !channel.name.startsWith("mpdm-") ? channel.name : listed((channel.members ?? []).filter((id) => id !== me).map((id) => names[id] ?? id));
    if (channel.user === me) return noted(names[me] ?? "", t("you"));
    return listed([names[channel.user ?? ""] ?? channel.user ?? "", names[me] ?? ""]);
  };
  const people: Choice[] = o.writers.map((one) => ({
    value: one.me ? "me" : `<@${one.id}>`, label: one.me ? noted(one.name, t("meWord")) : one.name, also: otherName(one), mark: <Avatar name={one.name} size={20} id={one.id} />,
  }));
  const withWho = valuesOf(o.line, "with");
  const chosen = withWho.length === 1 ? people.find((one) => one.value === withWho[0])?.label ?? withWho[0] : undefined;
  const filters = (
    <>
      <Dropping label={chosen ? t("searchWithPerson", { person: chosen }) : withWho.length > 1 ? noted(t("searchWith"), formatNumber(withWho.length)) : t("searchWith")}
        mark={withWho.length > 0 ? <I.Person size={14} /> : null} on={withWho.length > 0} name={t("searchWith")}>
        {() => <Found t={t} title={t("searchSuggested")} hint={t("searchPeople")} choices={people} line={o.line} modifier="with" onLine={o.onLine} />}
      </Dropping>
      {valuesOf(o.line, "with").length + valuesOf(o.line, "is").length > 0 && (
        <button type="button" className="m-link-button" onClick={() => o.onLine(without(o.line, MODIFIERS))}>{t("resetFilters")}</button>
      )}
    </>
  );
  const list = (
    <>
      {read.known && <Counted t={t} total={read.items.length} more={read.left} />}
      <div role="list">
        {read.items.map((raw) => {
          const group = Boolean(raw.channel.is_mpim);
          const other = raw.channel.user ?? "";
          return (
            <div key={raw.channel.id} role="listitem" className="m-search-card m-search-dm" aria-current={o.open === raw.channel.id || undefined} onClick={() => o.onOpen(raw)}>
              {group ? <span className="m-group-avatar m-dms-avatar">{(raw.channel.members ?? []).filter((id) => id !== me).length}</span>
                : <Avatar name={names[other] ?? "?"} size={36} id={covered(other) ? undefined : other} />}
              <span className="m-search-words">
                <span className="m-search-top">
                  <strong>{litNames(title(raw), o.words)}</strong>
                  <span className="m-viewer-gap" />
                  <span className="m-search-when">{dmWhen(o.language, raw.latest?.ts)}</span>
                </span>
                <span className="m-search-text">{preview(of, raw.latest, raw.channel.user === me, covered, raw.held)}</span>
              </span>
            </div>
          );
        })}
      </div>
      <ReadEnd t={t} read={read as Read<unknown>} words={t("searchFailed")} />
      {read.known && read.items.length === 0 && !read.why && <NoResults t={t} />}
    </>
  );
  return { filters, list };
}
