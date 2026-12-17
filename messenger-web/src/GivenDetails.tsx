// A canvas's, a list's or a file's details beside it, as Slack's "파일
// 세부정보 보기": what kind it is, its name, whose it is and when it was made;
// a file's preview; where it shows — the channels and conversations it was
// put in, of those the reader may read (files.info's shares) —; and at its
// foot sharing it, its star and its ⋮. A canvas's and a list's are opened and
// closed by the ⓘ of their head, a file's stands in the thread's place with
// its ✕ (useFileOpening.tsx).
import type { ReactNode } from "react";

import { callMethod } from "./api";
import { ReadFailed } from "./FailedLine";
import { StarButton } from "./HeaderMenus";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Place = { channel: string; name: string };

/** Where a file shows, by files.info's shares: public, then private. */
async function readPlaces(id: string) {
  const answer = await callMethod("files.info", { file: id });
  if (!answer.ok) return { why: answer.error };
  const shares = (answer.file as { shares?: Record<string, Record<string, { channel_name?: string }[]>> }).shares ?? {};
  const items: Place[] = [];
  for (const kind of ["public", "private"])
    for (const [channel, said] of Object.entries(shares[kind] ?? {})) items.push({ channel, name: said[0]?.channel_name ?? "" });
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
  starred?: boolean;
  onStar?: (on: boolean) => void;
  onShare?: () => void;
  onClose?: () => void;
  preview?: ReactNode;
  openPerson: (id: string) => void;
  openChannel: (id: string) => void;
  menu: ReactNode;
}) {
  const { t } = props;
  const read = useRead<Place>(props.id, () => readPlaces(props.id));
  useLive((event) => {
    if ((event.type === "file_shared" || event.type === "file_change") && event.file_id === props.id) read.reload();
  });
  const places = read.items;
  const name = props.owner ? (props.names[props.owner] ?? props.owner) : "";
  const owner = props.owner === props.me ? t("meMark", { name }) : name;
  return (
    <aside className={props.onClose ? "m-given-details m-thread" : "m-given-details"} aria-label={t("fileDetailsView")}>
      <div className="m-given-details-kind">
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
        {props.preview}
      </div>
      <div className="m-given-details-places">
        {read.why && <ReadFailed t={t} why={read.why} words={t("referencesFailed")} onRetry={read.again} />}
        {places.map((place) => (
          <button key={place.channel} type="button" className="m-given-details-place" onClick={() => props.openChannel(place.channel)}>
            {place.channel.startsWith("D") ? <I.Person size={14} /> : <I.Hash size={14} />}
            <span>{props.channelName(place.channel) ?? place.name}</span>
          </button>
        ))}
        {read.known && !read.why && places.length === 0 && (
          <div className="m-given-details-none">
            <strong>{t("noReferences")}</strong>
            <p>{t("noReferencesHelp")}</p>
          </div>
        )}
      </div>
      <div className="m-given-details-foot">
        {props.onShare && (
          <button type="button" className="m-outline m-given-details-share" onClick={props.onShare}>
            <I.Forward size={16} /> {t(props.kind === "list" ? "shareListButton" : "shareCanvasButton")}
          </button>
        )}
        {props.onStar && <StarButton t={t} starred={Boolean(props.starred)} onStar={props.onStar} named={t("fileMove")} starredWord={t("filesStarred")} />}
        {props.menu}
      </div>
    </aside>
  );
}
