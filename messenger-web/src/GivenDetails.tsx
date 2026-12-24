// A canvas's, a list's or a file's details beside it ("파일 세부정보 보기"):
// what kind it is, its name, whose it is and when it was made; a file's
// preview; where it shows — the channels and conversations it was put in, of
// those the reader may read (files.info's shares), a file's each message as a
// card —; and at its foot sharing it, its star and its ⋮. A canvas's and a
// list's are opened and closed by the ⓘ of their head, a file's stands in the
// thread's place with its ✕ (useFileOpening.tsx).
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import type { ReactNode } from "react";

import { callMethod } from "./api";
import { MarkOf } from "./channelMark";
import { ReadFailed } from "./FailedLine";
import { FileStar } from "./FileSections";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { SharedCount, SharedOn, type OpenShared, type SharedPlace } from "./SharedOn";
import { usePaneHead } from "./sidePane";
import { longDay } from "./threadTime";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Place = { channel: string; name: string; ts?: string };

/** When it was made, as the details say it: today, else its day. */
const madeWords = (t: Words, language: string, at: Date) =>
  at.toDateString() === new Date().toDateString() ? t("createdToday") : t("createdOn", { date: longDay(language, at) });

/** Where a file shows, by files.info's shares: public, then private. */
async function readPlaces(id: string) {
  const answer = await callMethod("files.info", { file: id });
  if (!answer.ok) return { why: answer.error };
  const shares = answer.file.shares ?? {};
  const items: Place[] = [];
  for (const kind of ["public", "private"] as const)
    for (const [channel, said] of Object.entries(shares[kind] ?? {})) for (const one of said) items.push({ channel, name: one.channel_name ?? "", ts: one.ts });
  return { items, next: "" };
}

export function GivenDetails(props: {
  t: Words;
  language: string;
  kind: "canvas" | "list" | "file";
  // A canvas's or a list's template is called one.
  template?: boolean;
  id: string;
  title: string;
  owner?: string;
  created?: number;
  me: string;
  names: Record<string, string>;
  channelName: (id: string) => string | undefined;
  onShare?: () => void;
  onClose?: () => void;
  // One of the messenger's panes, over what a canvas or a list has open.
  pane?: boolean;
  // Opened from a thread, what goes back to it (←).
  onBack?: () => void;
  // How many people opened a canvas or a list.
  viewers?: number;
  preview?: ReactNode;
  openPerson: (id: string) => void;
  openChannel: (id: string) => void;
  // The message of a card pressed: its thread, in these details' place.
  openShared?: OpenShared;
  menu: ReactNode;
}) {
  const { t } = props;
  const head = usePaneHead(() => props.onClose?.(), Boolean(props.pane));
  const back = props.onBack ?? head.back, close = props.onClose && (head.close ?? (props.onBack && props.onClose));
  const read = useRead<Place>(props.id, () => readPlaces(props.id));
  useLive((event) => {
    if ((event.type === "file_shared" || event.type === "file_change") && event.file_id === props.id) read.reload();
  });
  // A file's messages each, the newest first; a canvas's or a list's conversations once.
  const on = props.kind === "file" ? read.items.filter((place): place is SharedPlace => Boolean(place.ts)).sort((a, c) => Number(c.ts) - Number(a.ts)) : [];
  const places = on.length > 0 ? [] : read.items.filter((place, at, all) => all.findIndex((one) => one.channel === place.channel) === at);
  const name = props.owner ? (props.names[props.owner] ?? props.owner) : "";
  const owner = props.owner === props.me ? t("meMark", { name }) : name;
  return (
    <aside className={props.onClose ? "m-given-details m-thread" : "m-given-details"} aria-label={t("fileDetailsView")}>
      <div className="m-given-details-kind">
        {back && <button type="button" className="m-icon-button m-given-details-back" aria-label={t("back")} title={t("back")} onClick={back}><I.ArrowLeft size={18} /></button>}
        {t(props.template ? "templateBadge" : props.kind === "list" ? "listWord" : props.kind === "file" ? "fileWord" : "canvas")}
        {close && <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={close}><I.Close size={18} /></button>}
      </div>
      <div className="m-given-details-about">
        <h2>{props.title || t(props.kind === "list" ? "untitledList" : "untitled")}</h2>
        {owner && (
          <p>
            {sentencePlaces({ owner: <button type="button" className="m-link-button" onClick={() => props.openPerson(props.owner!)}>{owner}</button> }, (at) => t("ownedBy", at))}
          </p>
        )}
        {props.created !== undefined && <p>{madeWords(t, props.language, new Date(props.created * 1000))}</p>}
        {Boolean(props.viewers) && <p className="m-given-details-seen">{t("viewedBy", { count: props.viewers! })}</p>}
        {props.preview}
      </div>
      <div className="m-given-details-places">
        {read.why && <ReadFailed t={t} why={read.why} words={t("referencesFailed")} onRetry={read.again} />}
        {on.length > 0 && <SharedCount t={t} count={on.length} />}
        {on.map((place) => (
          <SharedOn key={`${place.channel}-${place.ts}`} t={t} language={props.language} place={place} names={props.names} me={props.me} title={props.channelName(place.channel) ?? place.name}
            onOpen={props.openShared ?? (() => props.openChannel(place.channel))} />
        ))}
        {places.map((place) => (
          <button key={place.channel} type="button" className="m-given-details-place" onClick={() => props.openChannel(place.channel)}>
            {place.channel.startsWith("D") ? <I.Person size={14} /> : <MarkOf id={place.channel} size={14} />}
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
        {props.kind !== "file" && <FileStar t={t} file={props.id} name={props.title || t(props.kind === "list" ? "untitledList" : "untitled")} />}
        {props.menu}
      </div>
    </aside>
  );
}
