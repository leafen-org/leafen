// A message's files, as Slack's: "N개의 첨부 파일 ▾ · 모두 다운로드" above
// several; the pictures and videos in rows, then the rest as cards two
// abreast — its mark, name and kind, a sound's round play button — that open
// as their kind does when pressed (fileOpening.ts) and say so under the
// pointer, with their tools (FileTools.tsx) and the uploader's ✕. One alone
// shows more of itself: a picture larger, a PDF its first page under its
// card, a file of words its first lines (WordsPreview.tsx).
import { useContext, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { AudioClip, SoundFile, VideoClip } from "./ClipPlayer";
import { EmojiWords } from "./EmojiFace";
import { publicLinkOf } from "./ExternalLink";
import { kindOf, kindWords, markOf } from "./fileKinds";
import { isPdf, isSound, isVideo, isWords, openFile, openFileDetails, openingOf, PICTURES } from "./fileOpening";
import { useFileTools } from "./FileTools";
import { FirstPage } from "./FirstPage";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { useLive } from "./liveBus";
import { picturesHere } from "./sendFiles";
import { ThreadBack } from "./threadBack";
import { useFresh } from "./useFresh";
import { WordsPreview } from "./WordsPreview";
import type { Words } from "./words";
import { useMyPref } from "./myPrefs";
import { linkTarget } from "./mrkdwn";

export type ShownFile = {
  id: string;
  name: string;
  title: string;
  mimetype: string;
  size: number;
  url: string;
  download: string;
  user: string;
  // A clip's own: its kind, how long it lasts, the shape of its sound, its still.
  clip?: { kind: "audio" | "video"; duration: number; samples: number[]; still?: string };
  // Kept elsewhere by an app: opened there, with the picture it sent.
  away?: { picture?: string };
  // Its link for anyone, "" for none.
  link: string;
  // What a picture shows, in words (alt_txt), "" for none.
  alt: string;
  // A rule of the administrators' hid it: it says so in its place.
  hidden?: boolean;
  // The kind its words are read as, a file of words' (Slack's filetype).
  filetype?: string;
  // Its words may be edited where it stands, as the server says (Slack's editable).
  editable?: boolean;
};

function clipOf(raw: Record<string, unknown>): ShownFile["clip"] {
  const kind = raw.media_display_type;
  if (kind !== "audio" && kind !== "video") return undefined;
  return {
    kind,
    duration: Number(raw.duration_ms) || 0,
    samples: Array.isArray(raw.audio_wave_samples) ? (raw.audio_wave_samples as number[]) : [],
    still: typeof raw.thumb_video === "string" ? raw.thumb_video : undefined,
  };
}

/** A message's files as its raw message carries them (Slack's file objects). */
export function filesOf(raw: unknown): ShownFile[] | undefined {
  if (!Array.isArray(raw)) return undefined;
  const files = (raw as Record<string, unknown>[])
    // A canvas or a list has no address to fetch: it opens by its ID; a file
    // whose bytes are still to come shows by its name until they do.
    .filter((one) => one && (one.hidden_by || one.mode !== "tombstone") && (one.hidden_by || typeof one.url_private === "string" || one.filetype === "quip" || one.filetype === "list" || one.mode === "hosted"))
    .map((one) => ({
      id: String(one.id), name: String(one.name ?? ""), title: String(one.title ?? one.name ?? ""), mimetype: String(one.mimetype ?? ""),
      size: Number(one.size) || 0, url: String(one.url_private ?? ""), download: String(one.url_private_download ?? one.url_private ?? ""), user: String(one.user ?? ""), clip: clipOf(one),
      away: one.mode === "external" ? { picture: typeof one.thumb_360 === "string" ? one.thumb_360 : undefined } : undefined,
      link: publicLinkOf(one),
      alt: String(one.alt_txt ?? ""),
      ...(typeof one.filetype === "string" ? { filetype: one.filetype } : {}),
      ...(one.editable === true ? { editable: true } : {}),
      ...(one.hidden_by ? { hidden: true } : {}),
    }));
  return files.length > 0 ? files : undefined;
}

/** The site a file kept elsewhere is at. */
function hostOf(address: string): string {
  try {
    return new URL(address).host;
  } catch {
    return "";
  }
}

/** What a file says under the pointer: what pressing it does. */
export function pressWords(t: Words, file: ShownFile): string {
  if (openingOf(file) !== "document") return t("fileSeeDetails");
  return t("fileSeeIn", { kind: isPdf(file) ? "PDF" : kindWords(t, file.name, file.mimetype) });
}

export function MessageFiles(props: {
  t: Words; language: string; files: ShownFile[]; me: string; sender: string; at: Date;
  // The conversation it is in, and what opens its thread: none where it stands elsewhere, as on a forwarded card.
  channel?: string; onThread?: () => void;
}) {
  const { t, me, sender, at } = props;
  const fresh = useFresh(props.files);
  const [open, setOpen] = useState(true);
  // 환경설정 › 메시지 및 미디어 "Slack에 업로드된 이미지와 파일 표시" (on as it comes).
  const inline = useMyPref("inline_uploads") !== "false";
  const { tools, media: mediaMenu, describe, remove, asked, windows } = useFileTools(t, me);
  // Names and words changed since the message was read, as each file says them now.
  const [edits, setEdits] = useState<Record<string, { title: string; alt: string }>>({});
  useLive((event) => {
    if (event.type === "fold_files" && event.channel === props.channel) return setOpen(event.open === true);
    const id = String(event.file_id ?? "");
    if (event.type !== "file_change" || !fresh.some((file) => file.id === id)) return;
    void callMethod("files.info", { file: id }).then((answer) => {
      const now = answer.file as { title?: string; name?: string; alt_txt?: string } | undefined;
      if (answer.ok && now) setEdits((all) => ({ ...all, [id]: { title: String(now.title || now.name || ""), alt: String(now.alt_txt ?? "") } }));
    });
  });
  const files = fresh.map((file) => (edits[file.id] ? { ...file, ...edits[file.id] } : file));
  const channels = useContext(KitPlaceContext)?.channels;
  const where = channels?.find((one) => one.id === props.channel)?.name;
  // Pressed in a thread, what it opens in the thread's place goes back to it.
  const back = useContext(ThreadBack);
  const by = { sender, at, channel: props.channel, onThread: props.onThread, back };
  const press = (file: ShownFile) => openFile(file, sender, at, { files, where, channel: props.channel, onThread: props.onThread, back });
  const alone = files.length === 1;
  const shown = (file: ShownFile) => inline && Boolean(file.url) && !file.hidden && !file.away && (PICTURES.has(file.mimetype) || isVideo(file));
  const media = files.filter(shown);
  const others = files.filter((file) => !shown(file));
  const cross = (file: ShownFile) => file.user === me && Boolean(me) && file.url && (
    <button type="button" className="m-file-remove" aria-label={t("deleteFileNamed", { name: file.title || file.name })} title={t("deleteFile")} onClick={() => remove(file)}><I.Close size={12} /></button>
  );
  const picture = (file: ShownFile): ReactNode => isVideo(file) ? (
    <VideoClip key={file.id} t={t} file={file} tools={file.clip ? tools(file, by) : (corner) => mediaMenu(file, by, corner)} onOpen={() => press(file)} />
  ) : (
    <div key={file.id} className="m-file-picture">
      <img src={picturesHere.get(file.id) ?? file.url} alt={file.alt || file.title} loading="lazy" onClick={() => press(file)} />
      {file.user === me && <button type="button" className="m-file-alt" aria-label={t("altEdit")} title={t("altEdit")} onClick={() => describe(file)}>{t("altButton")}</button>}
      {tools(file, by)}
      {cross(file)}
    </div>
  );
  const card = (file: ShownFile): ReactNode => {
    if (file.hidden) return <div key={file.id} className="m-text m-tombstone">{t("hiddenFileByRule")}</div>;
    if (file.away) {
      // Kept elsewhere: it opens only where a message's link would (linkTarget).
      const inside = (
        <>
          <span className="m-file-mark"><I.OpenInNew size={18} /></span>
          <span className="m-attached-words">
            <strong><EmojiWords text={file.title} /></strong>
            <small>{hostOf(file.url)}</small>
          </span>
          {file.away.picture && <img src={file.away.picture} alt="" loading="lazy" />}
        </>
      );
      const target = linkTarget(file.url);
      return target
        ? <a key={file.id} className="m-file-card m-file-away" href={target} target="_blank" rel="noreferrer">{inside}</a>
        : <div key={file.id} className="m-file-card m-file-away">{inside}</div>;
    }
    if (file.clip?.kind === "audio") return <AudioClip key={file.id} t={t} file={file} tools={tools(file, by)} />;
    if (isSound(file) && file.url) return <SoundFile key={file.id} t={t} file={file} tools={tools(file, by)}>{cross(file)}</SoundFile>;
    if (alone && isWords(file) && file.url) {
      return (
        <div key={file.id} className="m-file-words-alone">
          <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>{file.title || file.name} <I.Caret size={10} /></button>
          {open && <div className="m-file-words-box"><WordsPreview t={t} file={file.id} onOpen={() => openFileDetails(file, sender, at, back)} />{tools(file, by)}{cross(file)}</div>}
        </div>
      );
    }
    const paged = alone && inline && file.url && openingOf(file) === "document";
    return (
      <div key={file.id} className={paged ? "m-file-card m-file-opens m-file-paged" : "m-file-card m-file-opens"}
        onClick={(event) => !(event.target as HTMLElement).closest(".m-file-tools, .m-file-remove") && press(file)}>
        <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>
        <span className="m-attached-words">
          <strong><EmojiWords text={file.title} /></strong>
          <small className="m-file-kind">{kindWords(t, file.name, file.mimetype, file.filetype)}</small>
          <small className="m-file-press">{pressWords(t, file)}</small>
        </span>
        {file.url && tools(file, by)}
        {cross(file)}
        {paged && <FirstPage language={props.language} file={file} />}
      </div>
    );
  };
  return (
    <div className="m-files" onContextMenu={(event) => asked(event, files, by)}>
      {alone && (files[0].clip || (files[0].url && openingOf(files[0]) === "document")) && (
        <div className="m-files-head">
          <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>
            {files[0].clip ? t(files[0].clip.kind === "audio" ? "audioWord" : "videoWord") : isPdf(files[0]) ? "PDF" : kindWords(t, files[0].name, files[0].mimetype)} <I.Caret size={10} />
          </button>
        </div>
      )}
      {files.length > 1 && !files.some((file) => file.away) && (
        <div className="m-files-head">
          <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>
            {t("attachmentsCount", { count: files.length })} <I.Caret size={10} />
          </button>
          <span aria-hidden="true">·</span>
          <button
            type="button"
            className="m-files-all"
            onClick={() => files.forEach((file) => file.download && Object.assign(document.createElement("a"), { href: file.download, download: file.name }).click())}
          >
            <I.Download size={12} /> {t("downloadAll")}
          </button>
        </div>
      )}
      {open && media.length > 0 && <div className={alone ? "m-files-media m-files-alone" : "m-files-media"}>{media.map(picture)}</div>}
      {others.length > 0 && (open || (alone && isWords(files[0]))) && <div className="m-files-cards">{others.map(card)}</div>}
      {windows}
    </div>
  );
}
