// A conversation's "파일 및 링크" tab, as Slack's: a search field, pills
// (전체 · 파일 · 미디어 · 링크) and the order (최신 항목 순), then
// "사진 및 비디오" as a grid, the other files as lines ("name / ○○님이 공유함
// 날짜: …", opened as their kind opens when pressed — fileOpening.ts —, their
// tools on hover — FileTools.tsx) and the links; none found says so.
import { useState } from "react";

import { callMethod } from "./api";
import { EmojiWords } from "./EmojiFace";
import { openFile } from "./fileOpening";
import { useFileTools } from "./FileTools";
import { FileViewer } from "./FileViewer";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { ReadEnd } from "./ReadEnd";
import { readFiles, useSoon, type Filed } from "./readFiles";
import { kindWords, markOf } from "./useAttachments";
import { useFresh } from "./useFresh";
import { useRead } from "./useRead";
import type { Words } from "./words";

type RawLink = { url: string; title?: string; ts: string; user?: string };
const MEDIA = /^(image|video)\//;

const done = (read: { known: boolean; left: boolean; why: string }, asked: boolean) => !asked || (read.known && !read.left && !read.why);

function day(t: Words, language: string, at: Date): string {
  const today = new Date();
  if (at.toDateString() === today.toDateString()) return t("today");
  return new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
}

export function FilesPane(props: { t: Words; language: string; channel: string; names: Record<string, string>; me: string }) {
  const { t, names } = props;
  const { tools, windows } = useFileTools(t, props.me);
  const [pill, setPill] = useState<"all" | "files" | "media" | "links">("all");
  const [newest, setNewest] = useState(true);
  const [find, setFind] = useState("");
  const [viewing, setViewing] = useState(-1);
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
  const shownLinks = [...links.items]
    .filter((link) => !wanted || `${link.url} ${link.title ?? ""}`.toLowerCase().includes(wanted))
    .sort((a, b) => (newest ? Number(b.ts) - Number(a.ts) : Number(a.ts) - Number(b.ts)));
  const showMedia = (pill === "all" || pill === "media") && media.length > 0;
  const showFiles = (pill === "all" || pill === "files") && others.length > 0;
  const showLinks = (pill === "all" || pill === "links") && shownLinks.length > 0;
  return (
    <div className="m-files-pane">
      <label className="m-dms-find m-files-find">
        <I.Search size={14} />
        <input value={find} placeholder={t("searchFiles")} onChange={(event) => setFind(event.target.value)} />
      </label>
      <div className="m-files-bar">
        {(["all", "files", "media", "links"] as const).map((one) => (
          <button key={one} type="button" className="m-activity-chip" aria-pressed={pill === one} onClick={() => setPill(one)}>
            {t(one === "all" ? "all" : one === "files" ? "filesPill" : one === "media" ? "media" : "links")}
          </button>
        ))}
        <span className="m-viewer-gap" />
        <select className="m-files-order" value={newest ? "newest" : "oldest"} onChange={(event) => setNewest(event.target.value === "newest")}>
          <option value="newest">{t("newestFirst")}</option>
          <option value="oldest">{t("oldestFirst")}</option>
        </select>
      </div>
      {showMedia && (
        <section>
          <h3>{t("photosAndVideos")}</h3>
          <div className="m-files-grid">
            {media.map((file, i) => (
              <button key={file.id} type="button" className="m-files-tile" aria-label={file.name} onClick={() => setViewing(i)}>
                <img src={file.url} alt={file.title} loading="lazy" />
              </button>
            ))}
          </div>
        </section>
      )}
      {showFiles && (
        <section>
          {pill === "all" && <h3>{t("filesPill")}</h3>}
          {others.map((file) => (
            <div key={file.id} className="m-files-line m-files-row">
              <button type="button" className="m-files-open" onClick={() => openFile(file, names[file.user] ?? file.user, new Date(file.created * 1000))}>
                <span className="m-file-mark">{markOf(file.name)}</span>
                <span className="m-attached-words">
                  <strong><EmojiWords text={file.title} /></strong>
                  <small>{t("sharedBy", { name: names[file.user] ?? file.user, day: day(t, props.language, new Date(file.created * 1000)) })} · {kindWords(t, file.name, file.mimetype)}</small>
                </span>
              </button>
              {tools(file)}
            </div>
          ))}
        </section>
      )}
      {showLinks && (
        <section>
          {pill === "all" && <h3>{t("links")}</h3>}
          {shownLinks.map((link) => (
            <a key={`${link.ts}-${link.url}`} className="m-files-line" href={link.url} target="_blank" rel="noreferrer">
              <span className="m-file-mark m-link-mark"><I.LinkIcon size={18} /></span>
              <span className="m-attached-words">
                <strong>{link.title || link.url}</strong>
                <small>{t("sharedBy", { name: names[link.user ?? ""] ?? link.user ?? "", day: day(t, props.language, new Date(Number(link.ts) * 1000)) })}</small>
              </span>
            </a>
          ))}
        </section>
      )}
      {/* The files to their end first, then the links. */}
      {pill !== "links" && <ReadEnd t={t} read={files} />}
      {(pill === "links" || (pill === "all" && files.known && !files.left)) && <ReadEnd t={t} read={links} />}
      {!showMedia && !showFiles && !showLinks && done(files, pill !== "links") && done(links, pill === "all" || pill === "links") && <p className="m-empty">{t("noFilesOrLinks")}</p>}
      {viewing >= 0 && media[viewing] && (
        <FileViewer t={t} language={props.language} files={media} start={viewing} sender={names[media[viewing]!.user] ?? ""} at={new Date(media[viewing]!.created * 1000)} onClose={() => setViewing(-1)} />
      )}
      {windows}
    </div>
  );
}
