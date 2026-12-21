// A conversation's "파일 및 링크" tab, as Slack's: a search field, pills
// (전체 · 파일 · 미디어 · 링크) and the order (최신 항목 순), then
// "사진 및 비디오" as a grid, and the other files and the links together in one
// list in that order: a file's line ("name / ○○님이 공유함 날짜: …", opened as
// its kind opens when pressed — fileOpening.ts —, its tools on hover —
// FileTools.tsx), a link's. None found says so.
import { useState } from "react";

import { callMethod } from "./api";
import { EmojiWords } from "./EmojiFace";
import { isVideo, openFile } from "./fileOpening";
import { useFileTools } from "./FileTools";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { ReadEnd } from "./ReadEnd";
import { readFiles, useSoon, type Filed } from "./readFiles";
import { GIVEN_KINDS } from "./fileKinds";
import { FolderFileMark } from "./FolderFileLine";
import { pressWords } from "./MessageFiles";
import { Under } from "./Under";
import { useFresh } from "./useFresh";
import { useRead } from "./useRead";
import type { Words } from "./words";
import { linkTarget } from "./mrkdwn";

type RawLink = { url: string; title?: string; ts: string; user?: string };
const MEDIA = /^(image|video)\//;

const done = (read: { known: boolean; left: boolean; why: string }, asked: boolean) => !asked || (read.known && !read.left && !read.why);

function day(t: Words, language: string, at: Date): string {
  const today = new Date();
  if (at.toDateString() === today.toDateString()) return t("today");
  return new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
}

export function FilesPane(props: { t: Words; language: string; channel: string; where?: string; names: Record<string, string>; me: string }) {
  const { t, names } = props;
  const { tools, windows } = useFileTools(t, props.me);
  const [pill, setPill] = useState<"all" | "files" | "media" | "links">("all");
  const [newest, setNewest] = useState(true);
  const [ordering, setOrdering] = useState(false);
  const [find, setFind] = useState("");
  const asked = useSoon(find.trim());
  const files = useRead<Filed>(pill === "links" ? "" : `${props.channel}|${newest}|${asked}`, (cursor) =>
    readFiles({ channel: props.channel, query: asked, sort_dir: newest ? "" : "asc" }, cursor),
  );
  const links = useRead<RawLink>(pill === "all" || pill === "links" ? props.channel : "", async (cursor) => {
    const answer = await callMethod("conversations.links", { channel: props.channel, cursor });
    if (!answer.ok) return { why: answer.error };
    return { items: (answer.links as RawLink[]) ?? [], next: (answer.response_metadata as { next_cursor?: string })?.next_cursor ?? "" };
  });
  useLive((event) => {
    const here = event.type === "message" && event.channel === props.channel;
    if (event.type === "file_deleted" || (here && event.files)) files.reload();
    if (here && String(event.text ?? "").includes("<http")) links.reload();
  });
  const wanted = find.trim().toLowerCase();
  const fresh = useFresh(files.items) as Filed[];
  const media = fresh.filter((file) => MEDIA.test(file.mimetype));
  const others = fresh.filter((file) => !MEDIA.test(file.mimetype));
  const shownLinks = links.items.filter((link) => !wanted || `${link.url} ${link.title ?? ""}`.toLowerCase().includes(wanted));
  const showMedia = (pill === "all" || pill === "media") && media.length > 0;
  // A canvas or a list opens in its own place, any other file as its kind opens.
  const pressed = (file: Filed) => {
    const given = GIVEN_KINDS[file.mimetype];
    if (given) broadcast({ type: `open_${given}`, file: file.id });
    else openFile(file, names[file.user] ?? file.user, new Date(file.created * 1000));
  };
  const fileLine = (file: Filed) => (
    <div key={file.id} className="m-files-line m-files-row">
      <button type="button" className="m-files-open" onClick={() => pressed(file)}>
        <FolderFileMark file={file} />
        <span className="m-attached-words">
          <strong><EmojiWords text={file.title} /></strong>
          <small className="m-file-kind">{t("sharedBy", { name: names[file.user] ?? file.user, day: day(t, props.language, new Date(file.created * 1000)) })}</small>
          <small className="m-file-press">{pressWords(t, file)}</small>
        </span>
      </button>
      {tools(file, { sender: names[file.user] ?? file.user, at: new Date(file.created * 1000) })}
    </div>
  );
  // A link opens only where a message's would (linkTarget); another stands as its words.
  const linkLine = (link: RawLink) => {
    const inside = (
      <>
        <span className="m-file-mark m-link-mark"><I.LinkIcon size={18} /></span>
        <span className="m-attached-words">
          <strong>{link.title || link.url}</strong>
          <small>{t("sharedBy", { name: names[link.user ?? ""] ?? link.user ?? "", day: day(t, props.language, new Date(Number(link.ts) * 1000)) })}</small>
        </span>
      </>
    );
    const target = linkTarget(link.url);
    return target
      ? <a key={`${link.ts}-${link.url}`} className="m-files-line" href={target} target="_blank" rel="noreferrer">{inside}</a>
      : <div key={`${link.ts}-${link.url}`} className="m-files-line">{inside}</div>;
  };
  // Files and links in one list, by when each was shared.
  const lines = [
    ...(pill === "all" || pill === "files" ? others.map((file) => ({ at: file.created, line: fileLine(file) })) : []),
    ...(pill === "all" || pill === "links" ? shownLinks.map((link) => ({ at: Number(link.ts), line: linkLine(link) })) : []),
  ].sort((a, b) => (newest ? b.at - a.at : a.at - b.at));
  return (
    <div className="m-files-pane">
      <label className="m-dms-find m-files-find">
        <I.Search size={14} />
        <input autoFocus value={find} placeholder={t("search")} onChange={(event) => setFind(event.target.value)} />
      </label>
      <div className="m-files-bar">
        {(["all", "files", "media", "links"] as const).map((one) => (
          <button key={one} type="button" className="m-activity-chip" aria-pressed={pill === one} onClick={() => setPill(one)}>
            {t(one === "all" ? "all" : one === "files" ? "filesPill" : one === "media" ? "media" : "links")}
          </button>
        ))}
        <span className="m-viewer-gap" />
        {/* Its order, as Slack's: a button beside the pills, its two ways a menu. */}
        <span className="m-files-order">
          <button type="button" className="m-activity-chip" aria-haspopup="menu" aria-expanded={ordering} onClick={() => setOrdering(!ordering)}>
            {t(newest ? "newestFirst" : "oldestFirst")}<I.Caret size={12} />
          </button>
          {ordering && (
            <Under label={t("sortBy")} onClose={() => setOrdering(false)}>
              {([true, false] as const).map((way) => (
                <button key={String(way)} type="button" role="menuitemradio" aria-checked={newest === way} onClick={() => (setOrdering(false), setNewest(way))}>
                  <span className="m-menu-check">{newest === way && <I.Check size={14} />}</span>
                  <span className="m-menu-words">{t(way ? "newestFirst" : "oldestFirst")}</span>
                </button>
              ))}
            </Under>
          )}
        </span>
      </div>
      {showMedia && (
        <section>
          {pill === "all" && (
            <div className="m-files-media-head">
              <h3>{t("photosAndVideos")}</h3>
              <button type="button" className="m-link-button" onClick={() => setPill("media")}>{t("seeAllMedia")}</button>
            </div>
          )}
          <div className="m-files-grid">
            {media.map((file) => (
              <button key={file.id} type="button" className="m-files-tile" aria-label={file.name} onClick={() => openFile(file, names[file.user] ?? file.user, new Date(file.created * 1000), { files: media, where: props.where })}>
                {isVideo(file) ? <><video src={file.url} poster={file.clip?.still} preload="metadata" muted playsInline /><I.Play size={20} filled /></> : <img src={file.url} alt={file.title} loading="lazy" />}
              </button>
            ))}
          </div>
        </section>
      )}
      {lines.length > 0 && <div className="m-files-list">{lines.map((one) => one.line)}</div>}
      {/* The files to their end first, then the links. */}
      {pill !== "links" && <ReadEnd t={t} read={files} words={t("filesFailed")} />}
      {(pill === "links" || (pill === "all" && files.known && !files.left)) && <ReadEnd t={t} read={links} words={t("linksFailed")} />}
      {!showMedia && lines.length === 0 && done(files, pill !== "links") && done(links, pill === "all" || pill === "links") && <p className="m-empty">{t("noFilesOrLinks")}</p>}
      {windows}
    </div>
  );
}
