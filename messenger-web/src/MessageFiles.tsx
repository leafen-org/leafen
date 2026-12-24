// A message's files: "N개의 첨부 파일 ▾ · 모두 다운로드" above several; the
// pictures and videos in rows, then the rest as cards two abreast — its mark,
// name and kind, a sound's round play button — that open as their kind does
// when pressed (fileOpening.ts) and say so under the pointer, with their tools
// (FileTools.tsx) and the uploader's ✕. One alone shows more of itself: a
// picture its name, folding it, over it, a PDF its first page under its card, a
// file of words its first lines (WordsPreview.tsx). In a window about its
// message they only stand there (still).
import { useContext, useState, type ReactNode } from "react";

import { AltWords } from "./AltWords";
import { callMethod } from "./api";
import { AudioClip, SoundFile, VideoClip } from "./ClipPlayer";
import { EmojiWords } from "./EmojiFace";
import { publicLinkOf } from "./ExternalLink";
import { kindOf, kindWords, markOf } from "./fileKinds";
import { isPdf, isSound, isVideo, isWords, openFile, openFileDetails, openingOf, PICTURES } from "./fileOpening";
import type { FileInfoAnswer } from "./filesWire.generated";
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
  // When it was made (seconds).
  created?: number;
  // A clip's own: its kind, how long it lasts, the shape of its sound, its still.
  clip?: { kind: "audio" | "video"; duration: number; samples: number[]; still?: string };
  // A video's that is no clip: the picture chosen for it.
  still?: string;
  // Kept elsewhere by an app: opened there, with the picture it sent.
  away?: { picture?: string };
  // Its link for anyone, "" for none.
  link: string;
  // What a picture shows, in words (alt_txt), "" for none.
  alt: string;
  // A rule of the administrators' hid it: it says so in its place.
  hidden?: boolean;
  // The kind its words are read as, a file of words' (the Web API's filetype).
  filetype?: string;
  // Its words may be edited where it stands, as the server says (the Web API's
  // editable).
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

/** A message's files as its raw message carries them (the Web API's file objects). */
export function filesOf(raw: unknown): ShownFile[] | undefined {
  if (!Array.isArray(raw)) return undefined;
  const files = (raw as Record<string, unknown>[])
    // A canvas or a list has no address to fetch: it opens by its ID; a file
    // whose bytes are still to come shows by its name until they do.
    .filter((one) => one && (one.hidden_by || one.mode !== "tombstone") && (one.hidden_by || typeof one.url_private === "string" || one.filetype === "quip" || one.filetype === "list" || one.mode === "hosted"))
    .map((one) => ({
      id: String(one.id), name: String(one.name ?? ""), title: String(one.title ?? one.name ?? ""), mimetype: String(one.mimetype ?? ""),
      size: Number(one.size) || 0, url: String(one.url_private ?? ""), download: String(one.url_private_download ?? one.url_private ?? ""), user: String(one.user ?? ""), clip: clipOf(one),
      ...(typeof one.thumb_video === "string" && !one.media_display_type ? { still: one.thumb_video } : {}),
      away: one.mode === "external" ? { picture: typeof one.thumb_360 === "string" ? one.thumb_360 : undefined } : undefined,
      link: publicLinkOf(one),
      alt: String(one.alt_txt ?? ""),
      ...(typeof one.filetype === "string" ? { filetype: one.filetype } : {}),
      ...(Number(one.created) ? { created: Number(one.created) } : {}),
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

// The files folded away by the reader, by the first of each message's: as they left them until the page closes.
const folded = new Set<string>();

export function MessageFiles(props: {
  t: Words; language: string; files: ShownFile[]; me: string; sender: string; at: Date;
  // Shown and no more, in a window about their message: no tools, nothing folded or opened.
  still?: boolean;
  // The conversation it is in, and what opens its thread: none where it stands elsewhere, as on a forwarded card.
  channel?: string; onThread?: () => void;
  // Its message and the thread that is in, while it stands in a conversation: what plays may be held at the corner from there.
  ts?: string; thread?: string;
}) {
  const { t, me, sender, at, still } = props;
  const fresh = useFresh(props.files);
  const first = props.files[0]?.id ?? "";
  const [open, setShown] = useState(() => still || !folded.has(first));
  const setOpen = (shows: boolean) => (shows ? folded.delete(first) : folded.add(first), setShown(shows));
  // 환경설정 › 메시지 및 미디어 "Slack에 업로드된 이미지와 파일 표시" (on as it comes).
  const inline = useMyPref("inline_uploads") !== "false";
  const { tools: allTools, media: mediaMenu, over, describe, remove, asked, windows } = useFileTools(t, me);
  const tools: typeof allTools = (file, by) => (still ? null : allTools(file, by));
  // Names and words changed since the message was read, as each file says them now.
  const [edits, setEdits] = useState<Record<string, { title: string; alt: string; still?: string }>>({});
  useLive((event) => {
    if (event.type === "fold_files" && event.channel === props.channel) return setOpen(event.open === true);
    const id = String(event.file_id ?? "");
    if (event.type !== "file_change" || !fresh.some((file) => file.id === id)) return;
    void callMethod("files.info", { file: id }).then((answer) => {
      const now = (answer as Partial<FileInfoAnswer>).file;
      const picture = now?.thumb_video ? { still: String(now.thumb_video) } : {};
      if (answer.ok && now) setEdits((all) => ({ ...all, [id]: { ...picture, title: String(now.title || now.name || ""), alt: String(now.alt_txt ?? "") } }));
    });
  });
  const files = fresh.map((file) => {
    const edit = edits[file.id];
    return edit ? { ...file, ...edit, clip: file.clip && edit.still ? { ...file.clip, still: edit.still } : file.clip } : file;
  });
  const channels = useContext(KitPlaceContext)?.channels;
  const where = channels?.find((one) => one.id === props.channel)?.name;
  // Pressed in a thread, what it opens in the thread's place goes back to it.
  const back = useContext(ThreadBack);
  const by = { sender, at, channel: props.channel, onThread: props.onThread, back };
  const press = (file: ShownFile) => !still && openFile(file, sender, at, { files, where, channel: props.channel, onThread: props.onThread, back });
  const alone = files.length === 1;
  const from = !still && me && props.channel && props.ts ? { channel: props.channel, ts: props.ts, thread: props.thread } : undefined;
  const shown = (file: ShownFile) => inline && Boolean(file.url) && !file.hidden && !file.away && (PICTURES.has(file.mimetype) || isVideo(file));
  const media = files.filter(shown);
  const others = files.filter((file) => !shown(file));
  // Three pictures or more stand in one row of frames, the fourth saying how many more there are
  // (all of them, two abreast, where there is less room); two in a row, taller when one is upright.
  const pictures = media.every((file) => !isVideo(file)) ? media.length : 0;
  const [upright, setUpright] = useState(false);
  const cross = (file: ShownFile) => !still && file.user === me && Boolean(me) && file.url && (
    <button type="button" className="m-file-remove" aria-label={t("deleteFileNamed", { name: file.title || file.name })} title={t("deleteFile")} onClick={() => remove(file)}><I.Close size={12} /></button>
  );
  const picture = (file: ShownFile, place: number): ReactNode => isVideo(file) ? (
    <VideoClip key={file.id} t={t} file={file} from={from} tools={file.clip ? tools(file, by) : (corner) => mediaMenu(file, by, corner)} onOpen={() => press(file)} />
  ) : (
    <div key={file.id} className="m-file-picture">
      <span className="m-picture-in"><img src={picturesHere.get(file.id) ?? file.url} alt={file.alt || file.title} loading="lazy" onClick={() => press(file)}
        onLoad={(event) => pictures === 2 && event.currentTarget.naturalHeight > event.currentTarget.naturalWidth && setUpright(true)} /></span>
      {!still && <AltWords t={t} file={file} mine={file.user === me && Boolean(me)} onEdit={() => describe(file)} />}
      {!still && over(file, by)}
      {cross(file)}
      {pictures > 4 && place === 3 && <span className="m-pictures-more" aria-hidden="true">+ {pictures - 3}</span>}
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
    if (file.clip?.kind === "audio") return <AudioClip key={file.id} t={t} file={file} from={from} tools={(corner) => (still ? null : allTools(file, by, corner))} />;
    if (isSound(file) && file.url) {
      const more = alone ? (corner?: () => void) => !still && mediaMenu(file, by, corner) : undefined;
      return <SoundFile key={file.id} t={t} file={file} from={from} tools={tools(file, by)} more={more}>{cross(file)}</SoundFile>;
    }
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
  // What one alone is called over it: a clip or a document by its kind, a picture or a video by its name.
  const headed = (file: ShownFile): string => {
    if (file.clip) return t(file.clip.kind === "audio" ? "audioWord" : "videoWord");
    if (file.url && !file.away && !file.hidden && isSound(file)) return kindWords(t, file.name, file.mimetype);
    if (file.url && openingOf(file) === "document") return isPdf(file) ? "PDF" : kindWords(t, file.name, file.mimetype);
    return shown(file) ? file.title || file.name : "";
  };
  return (
    <div className={still ? "m-files m-files-still" : "m-files"} onContextMenu={(event) => !still && asked(event, files, by)}>
      {alone && headed(files[0]!) && (
        <div className="m-files-head">
          <button type="button" className="m-files-fold" disabled={still} aria-expanded={open} onClick={() => setOpen(!open)}>
            <span><EmojiWords text={headed(files[0]!)} /></span> <I.Caret size={10} />
          </button>
        </div>
      )}
      {files.length > 1 && !files.some((file) => file.away) && (
        <div className="m-files-head">
          <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>
            {t("attachmentsCount", { count: files.length })} <I.Caret size={10} />
          </button>
          <span className="m-files-between" aria-hidden="true" />
          <button
            type="button"
            className="m-files-all"
            disabled={still}
            onClick={() => files.forEach((file) => file.download && Object.assign(document.createElement("a"), { href: file.download, download: file.name }).click())}
          >
            <I.Download size={12} /> {t("downloadAll")}
          </button>
        </div>
      )}
      {open && media.length > 0 && (
        <div className={["m-files-media", media.length === 1 && "m-files-alone", pictures > 2 && "m-files-frames", pictures === 2 && upright && "m-files-upright"].filter(Boolean).join(" ")}
          style={pictures > 2 ? { ["--frames" as string]: Math.min(pictures, 4) } : undefined}>{media.map(picture)}</div>
      )}
      {others.length > 0 && (open || (alone && isWords(files[0]))) && <div className="m-files-cards">{others.map(card)}</div>}
      {windows}
    </div>
  );
}
