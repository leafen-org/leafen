// A canvas's, a list's or a file's details beside it, as Slack's "파일
// 세부정보 보기": what kind it is, its name, whose it is and when it was made;
// a file's preview; where it shows — the channels and conversations it was
// put in, of those the reader may read (files.info's shares), a file's each
// message as a card —; and at its foot sharing it, its star and its ⋮. A canvas's and a list's are opened and
// closed by the ⓘ of their head, a file's stands in the thread's place with
// its ✕ (useFileOpening.tsx).
import type { ReactNode } from "react";

import { callMethod } from "./api";
import { ReadFailed } from "./FailedLine";
import { FileStar } from "./FileSections";
import * as I from "./icons";
import { useLive } from "./liveBus";
import type { ShownMessage } from "./Message";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { shownOf, type RawMessage } from "./raw";
import { richBlocks } from "./richtext";
import { Avatar } from "./ui";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Place = { channel: string; name: string; ts?: string };

/** A message a file was shared on, as a card: its conversation and day, whose it is and its words; pressed, it opens there. */
function SharedOn(props: { t: Words; language: string; place: Place; names: Record<string, string>; me: string; title: string; onOpen: () => void }) {
  const { t, place, names } = props;
  const read = useRead<ShownMessage>(`${place.channel}|${place.ts}`, async () => {
    const answer = await callMethod("conversations.history", { channel: place.channel, latest: place.ts!, oldest: place.ts!, inclusive: "true", limit: "1" });
    if (!answer.ok) return { why: answer.error };
    const raw = (answer.messages as RawMessage[] | undefined) ?? [];
    return { items: raw.map((one) => shownOf(one, names)), next: "" };
  });
  const message = read.items[0];
  if (read.known && !message) return null;
  const blocks = message ? richBlocks(message.blocks) : [];
  return (
    <button type="button" className="m-shared-on" onClick={props.onOpen}>
      <span className="m-shared-on-where">
        <span>{place.channel.startsWith("D") || place.channel.startsWith("G") ? props.title : `# ${props.title}`}</span>
        <time>{new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric" }).format(new Date(Number(place.ts) * 1000))}</time>
      </span>
      {message && (
        <>
          <span className="m-shared-on-who"><Avatar name={names[message.user] ?? message.name} size={24} id={message.user} /><strong>{names[message.user] ?? message.name}</strong></span>
          {(blocks.length > 0 || message.text.trim()) && (
            <span className="m-text">
              {blocks.length > 0 ? <RichBlocks blocks={blocks} names={names} me={props.me} /> : <MrkdwnText text={message.text} names={names} me={props.me} />}
            </span>
          )}
        </>
      )}
      {!message && <span className="m-dim" aria-busy="true">{t("loadingWord")}</span>}
    </button>
  );
}

/** Where a file shows, by files.info's shares: public, then private. */
async function readPlaces(id: string) {
  const answer = await callMethod("files.info", { file: id });
  if (!answer.ok) return { why: answer.error };
  const shares = (answer.file as { shares?: Record<string, Record<string, { channel_name?: string; ts?: string }[]>> }).shares ?? {};
  const items: Place[] = [];
  for (const kind of ["public", "private"])
    for (const [channel, said] of Object.entries(shares[kind] ?? {})) for (const one of said) items.push({ channel, name: one.channel_name ?? "", ts: one.ts });
  return { items, next: "" };
}

export function GivenDetails(props: {
  t: Words;
  language: string;
  kind: "canvas" | "list" | "file";
  id: string;
  title: string;
  owner?: string;
  created?: number;
  me: string;
  names: Record<string, string>;
  channelName: (id: string) => string | undefined;
  onShare?: () => void;
  onClose?: () => void;
  // Opened from a thread, what goes back to it (←).
  onBack?: () => void;
  // How many people opened a canvas or a list.
  viewers?: number;
  preview?: ReactNode;
  openPerson: (id: string) => void;
  openChannel: (id: string, ts?: string) => void;
  menu: ReactNode;
}) {
  const { t } = props;
  const read = useRead<Place>(props.id, () => readPlaces(props.id));
  useLive((event) => {
    if ((event.type === "file_shared" || event.type === "file_change") && event.file_id === props.id) read.reload();
  });
  // A file's messages each, the newest first; a canvas's or a list's conversations once.
  const on = props.kind === "file" ? read.items.filter((place) => place.ts).sort((a, c) => Number(c.ts) - Number(a.ts)) : [];
  const places = on.length > 0 ? [] : read.items.filter((place, at, all) => all.findIndex((one) => one.channel === place.channel) === at);
  const name = props.owner ? (props.names[props.owner] ?? props.owner) : "";
  const owner = props.owner === props.me ? t("meMark", { name }) : name;
  return (
    <aside className={props.onClose ? "m-given-details m-thread" : "m-given-details"} aria-label={t("fileDetailsView")}>
      <div className="m-given-details-kind">
        {props.onBack && <button type="button" className="m-icon-button m-given-details-back" aria-label={t("back")} title={t("back")} onClick={props.onBack}><I.ArrowLeft size={18} /></button>}
        {t(props.kind === "list" ? "listWord" : props.kind === "file" ? "fileWord" : "canvas")}
        {props.onClose && <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>}
      </div>
      <div className="m-given-details-about">
        <h2>{props.title || t(props.kind === "list" ? "untitledList" : "untitled")}</h2>
        {owner && (
          <p>
            {t("ownedByBefore")}
            <button type="button" className="m-link-button" onClick={() => props.openPerson(props.owner!)}>{owner}</button>
            {t("ownedByAfter")}
          </p>
        )}
        {props.created !== undefined && <p>{t("createdOn", { date: new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric" }).format(new Date(props.created * 1000)) })}</p>}
        {Boolean(props.viewers) && <p className="m-given-details-seen">{t("viewedBy", { count: props.viewers! })}</p>}
        {props.preview}
      </div>
      <div className="m-given-details-places">
        {read.why && <ReadFailed t={t} why={read.why} words={t("referencesFailed")} onRetry={read.again} />}
        {on.length > 0 && <h3 className="m-shared-on-count">{t("conversationsCount", { count: on.length })}</h3>}
        {on.map((place) => (
          <SharedOn key={`${place.channel}-${place.ts}`} t={t} language={props.language} place={place} names={props.names} me={props.me} title={props.channelName(place.channel) ?? place.name}
            onOpen={() => props.openChannel(place.channel, place.ts)} />
        ))}
        {places.map((place) => (
          <button key={place.channel} type="button" className="m-given-details-place" onClick={() => props.openChannel(place.channel)}>
            {place.channel.startsWith("D") ? <I.Person size={14} /> : <I.Hash size={14} />}
            <span>{props.channelName(place.channel) ?? place.name}</span>
          </button>
        ))}
        {read.known && !read.why && places.length + on.length === 0 && (
          <div className="m-given-details-none">
            <strong>{t("noReferences")}</strong>
            <p>{t("noReferencesHelp")}</p>
          </div>
        )}
      </div>
      <div className="m-given-details-foot">
        {props.onShare && (
          <button type="button" className="m-outline m-given-details-share" onClick={props.onShare}>
            <I.Forward size={16} /> {t(props.kind === "file" ? "shareFileButton" : props.kind === "list" ? "shareListButton" : "shareCanvasButton")}
          </button>
        )}
        {props.kind !== "file" && <FileStar t={t} file={props.id} />}
        {props.menu}
      </div>
    </aside>
  );
}
