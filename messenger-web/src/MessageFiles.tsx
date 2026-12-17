// A message's files, as Slack's: "N개의 첨부 파일 ▾ · 모두 다운로드" above
// several, a picture shown large (opened larger still on a press,
// FileViewer), any other file as a card (its mark, name and kind) that opens
// as its kind does when pressed (fileOpening.ts); on hover, its tools
// (FileTools.tsx). Saving and folders come later.
import { useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { AudioClip, VideoClip } from "./ClipPlayer";
import { EmojiWords } from "./EmojiFace";
import { publicLinkOf } from "./ExternalLink";
import { openFile } from "./fileOpening";
import { FileDetails } from "./FileDetails";
import { useFileTools } from "./FileTools";
import { FileViewer } from "./FileViewer";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { kindWords, markOf } from "./useAttachments";
import { useFresh } from "./useFresh";
import type { Words } from "./words";
import { useMyPref } from "./myPrefs";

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
    .filter((one) => one && one.mode !== "tombstone" && (typeof one.url_private === "string" || one.filetype === "quip" || one.filetype === "list" || one.mode === "hosted"))
    .map((one) => ({
      id: String(one.id), name: String(one.name ?? ""), title: String(one.title ?? one.name ?? ""), mimetype: String(one.mimetype ?? ""),
      size: Number(one.size) || 0, url: String(one.url_private ?? ""), download: String(one.url_private_download ?? one.url_private ?? ""), user: String(one.user ?? ""), clip: clipOf(one),
      away: one.mode === "external" ? { picture: typeof one.thumb_360 === "string" ? one.thumb_360 : undefined } : undefined,
      link: publicLinkOf(one),
      alt: String(one.alt_txt ?? ""),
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

const SHOWN = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

export function MessageFiles(props: { t: Words; language: string; files: ShownFile[]; me: string; sender: string; at: Date }) {
  const { t } = props;
  const files = useFresh(props.files);
  const [open, setOpen] = useState(true);
  const [viewing, setViewing] = useState(-1);
  // 환경설정 › 메시지 및 미디어 "Slack에 업로드된 이미지와 파일 표시" (on as it comes).
  const inline = useMyPref("inline_uploads") !== "false";
  const pictures = files.filter((file) => SHOWN.has(file.mimetype) && file.url);
  const { tools, windows } = useFileTools(t, props.me);
  // A picture's words edited by its uploader (Slack's "ALT"), and those
  // changed since the message was read, as each file says them now.
  const [describing, setDescribing] = useState<ShownFile | null>(null);
  const [alts, setAlts] = useState<Record<string, string>>({});
  useLive((event) => {
    const id = String(event.file_id ?? "");
    if (event.type !== "file_change" || !files.some((file) => file.id === id)) return;
    void callMethod("files.info", { file: id }).then((answer) => answer.ok && setAlts((now) => ({ ...now, [id]: String((answer.file as { alt_txt?: string }).alt_txt ?? "") })));
  });
  const altOf = (file: ShownFile) => alts[file.id] ?? file.alt;
  return (
    <div className="m-files">
      {files.length === 1 && files[0].clip && (
        <div className="m-files-head">
          <button type="button" className="m-files-fold" aria-expanded={open} onClick={() => setOpen(!open)}>
            {t(files[0].clip.kind === "audio" ? "audioWord" : "videoWord")} <I.Caret size={10} />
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
      {open &&
        files.map((file) =>
          file.away ? (
            <a key={file.id} className="m-file-card m-file-away" href={file.url} target="_blank" rel="noreferrer">
              <span className="m-file-mark"><I.OpenInNew size={18} /></span>
              <span className="m-attached-words">
                <strong><EmojiWords text={file.title} /></strong>
                <small>{hostOf(file.url)}</small>
              </span>
              {file.away.picture && <img src={file.away.picture} alt="" loading="lazy" />}
            </a>
          ) : file.clip?.kind === "audio" ? (
            <AudioClip key={file.id} t={t} file={file} tools={tools(file)} />
          ) : file.clip?.kind === "video" ? (
            <VideoClip key={file.id} t={t} file={file} tools={tools(file)} />
          ) : SHOWN.has(file.mimetype) && inline && file.url ? (
            <div key={file.id} className="m-file-picture">
              <img src={file.url} alt={altOf(file) || file.title} loading="lazy" onClick={() => setViewing(pictures.indexOf(file))} />
              {file.user === props.me && (
                <button type="button" className="m-file-alt" aria-label={t("altEdit")} title={t("altEdit")} onClick={() => setDescribing(file)}>{t("altButton")}</button>
              )}
              {tools(file)}
            </div>
          ) : (
            <div key={file.id} className="m-file-card m-file-opens"
              onClick={(event) => !(event.target as HTMLElement).closest(".m-file-tools, .m-menu-catch") && openFile(file, props.sender, props.at)}>
              <span className="m-file-mark">{markOf(file.name)}</span>
              <span className="m-attached-words">
                <strong><EmojiWords text={file.title} /></strong>
                <small>{kindWords(t, file.name, file.mimetype)}</small>
              </span>
              {file.url && tools(file)}
            </div>
          ),
        )}
      {viewing >= 0 && (
        <FileViewer t={t} language={props.language} files={pictures} start={viewing} sender={props.sender} at={props.at} onClose={() => setViewing(-1)} />
      )}
      {windows}
      {describing && (
        <FileDetails t={t} picture={describing.url} name={describing.title} alt={altOf(describing)} named={false} onClose={() => setDescribing(null)}
          onDone={(details) => {
            setDescribing(null);
            setAlts((now) => ({ ...now, [describing.id]: details.alt }));
            void act("files.edit", { file: describing.id, alt_txt: details.alt });
          }} />
      )}
    </div>
  );
}
