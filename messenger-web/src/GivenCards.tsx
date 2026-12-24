// The canvases and lists a message links to, a card under it: what it is above,
// which folds it away, then its mark, its name and how it begins — a canvas's
// first words, a list's first items. Pressed, it opens here. A workflow's link
// has its card to start it by, a shared section's the one that adds it. One the reader may not open has no card.
import { useContext, useState } from "react";

import { useGivenCard, type GivenCard, type GivenLink } from "./givenLinks";
import { GivenFace } from "./GivenFace";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { fromMarkdown } from "./kit/Words";
import { dayWords } from "./list/days";
import { columnsOf, HOLDS, textOf, worded } from "./list/model";
import { broadcast } from "./liveBus";
import { MrkdwnText } from "./MessageText";
import { ScreenBoundary } from "./ScreenBoundary";
import { SharedSectionCard } from "./SharedSectionCard";
import type { Words } from "./words";
import { StartsOn, startsItself } from "./workflow/StartsOn";
import { WorkflowMark } from "./workflow/WorkflowMark";

type Shown = { t: Words; language: string; names: Record<string, string>; me: string };

/** A canvas's Markdown as a message's words: people, channels and days in
 * it by name, a to-do by its box. */
export function canvasWords(markdown: string, channelName: (id: string) => string | undefined): string {
  return fromMarkdown(markdown.replace(/^(\s*)[-*] \[( |x)\] /gim, (_, space: string, done: string) => `${space}${done === " " ? "☐" : "☑"} `))
    .replace(/!\[\]\((@[UW][A-Z0-9]+|#C[A-Z0-9]+)\)|&lt;(@[UW][A-Z0-9]+|#C[A-Z0-9]+)&gt;/g, (_, one?: string, other?: string) => {
      const named = (one ?? other)!;
      const channel = named.startsWith("#") ? channelName(named.slice(1)) : undefined;
      return `<${named}${channel ? `|${channel}` : ""}>`;
    })
    .replace(/!\[\]\(slack_date:([0-9-]+)\)/g, "$1")
    .replace(/!\[([^\]\n]*)\]\([^)\s]*\)/g, "$1");
}

function ListBegins({ t, language, card, names }: Shown & { card: Extract<GivenCard, { items: unknown }> }) {
  const columns = columnsOf(card.views[0] ?? ({} as never), card.columns, card.tasks).slice(0, 3).map((column) => worded(t, column));
  return (
    <table className="m-given-list">
      <thead>
        <tr>{columns.map((column) => <th key={column.id}>{column.name}</th>)}</tr>
      </thead>
      <tbody>
        {card.items.map((item) => (
          <tr key={item.id}>
            {columns.map((column, at) => {
              const said = textOf(column, item, { users: names, channels: () => undefined });
              // A day, or the first and last of several, as the list itself shows it.
              const words = HOLDS[column.type] === "date" ? dayWords(language, said, column.options?.date_format) : said;
              return <td key={column.id} className={at === 0 && !words ? "m-dim" : undefined}>{words || (at === 0 ? t("untitledItem") : "")}</td>;
            })}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** How a canvas or a list begins, null for one with nothing in it yet. */
export function GivenBegins({ card, channelName, ...shown }: Shown & { card: GivenCard; channelName: (id: string) => string | undefined }) {
  if ("items" in card) return card.items.length > 0 ? <ListBegins {...shown} card={card} /> : null;
  if ("words" in card) return card.words.trim() ? <MrkdwnText text={canvasWords(card.words, channelName)} names={shown.names} me={shown.me} /> : null;
  return null;
}

// One read as it is now: what can't be drawn of it is, once it has changed.
function Card(props: Shown & { one: GivenLink }) {
  const card = useGivenCard(props.one);
  return card ? <ScreenBoundary t={props.t} card of={card}><CardOf {...props} card={card} /></ScreenBoundary> : null;
}

function CardOf(props: Shown & { one: GivenLink; card: GivenCard }) {
  const { t, one, card } = props;
  const channels = useContext(KitPlaceContext)?.channels;
  const [open, setOpen] = useState(true);
  if ("workflow" in card) {
    return (
      <div className="m-given-card m-wf-shown m-wf-given">
        <WorkflowMark workflow={card} size={36} />
        <span><strong>{card.title}</strong><small><StartsOn t={t} trigger={card.trigger} then={card.description} /></small></span>
        {!startsItself(card.trigger) && (
          <button type="button" className="m-green m-small" onClick={() => broadcast({ type: "start_workflow", title: card.title, ...(card.origin ? { link: card.link, origin: card.origin } : { workflow: card.workflow }) })}>
            <I.Play size={12} /> {t("wfStart")}
          </button>
        )}
      </div>
    );
  }
  const word = t(one.kind === "list" ? "listWord" : "canvas");
  const go = () => broadcast(one.kind === "list" ? { type: "open_list", file: one.id, item: one.part } : { type: "open_canvas", file: one.id });
  const filled = "items" in card ? card.items.length > 0 : card.words.trim() !== "";
  return (
    <div className="m-given-card">
      <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>{word} <I.Caret size={10} /></button>
      {open && (
        <div className="m-given-box">
          <button type="button" className="m-given-head" onClick={go}>
            <GivenFace kind={one.kind === "list" ? "list" : "canvas"} />
            <span><strong>{card.title || t("untitled")}</strong><small>{word}</small></span>
          </button>
          {filled && (
            <div className="m-given-begins" onClick={(event) => !(event.target as HTMLElement).closest("a, button") && go()}>
              <GivenBegins {...props} channelName={(id) => channels?.find((channel) => channel.id === id)?.name} />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export function GivenCards({ given, ...shown }: Shown & { given: GivenLink[] }) {
  return <>{given.map((one) => one.kind === "section" ? <SharedSectionCard key={one.id} t={shown.t} id={one.id} /> : <Card key={one.id} {...shown} one={one} />)}</>;
}
