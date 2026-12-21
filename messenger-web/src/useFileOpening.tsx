// The one host of what pressing a file opens (fileOpening.ts), wherever it
// was pressed: a picture, a video or a document large over everything, going
// on to the files beside it; any other file's details in the thread's place,
// as Slack's "파일" — its name, whose it is and when it was made, a text
// file's words with each line numbered, the messages it was shared in, and at
// its foot sharing it, its download and ⋮ —, closed by its ✕. A new section
// of files is named here too (FileSections.tsx).
import { useState, type ReactNode } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { sayDone } from "./act";
import { callMethod } from "./api";
import { DropBand } from "./DropBand";
import { openingOf } from "./fileOpening";
import { useFileSectionWindow } from "./FileSections";
import { useFileTools } from "./FileTools";
import { FileViewer } from "./FileViewer";
import { GivenDetails } from "./GivenDetails";
import { broadcast, useLive } from "./liveBus";
import type { ShownFile } from "./MessageFiles";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Opened = { file: ShownFile; files: ShownFile[]; sender: string; at?: Date; where?: string; channel?: string; onThread?: () => void; back?: () => void };

/** Lines of a text file shown at most, as the start of a long one. */
const LINES_MOST = 200;

/** A text file's words as its details show them, each line numbered; nothing for a file that isn't words. */
export function FileWords({ id }: { id: string }) {
  const read = useRead<string>(id, async () => {
    const answer = await callMethod("files.info", { file: id, content: "true" });
    if (!answer.ok) return { why: answer.error };
    const content = (answer.file as { content?: string }).content;
    return { items: content === undefined ? [] : content.replace(/\n$/u, "").split("\n").slice(0, LINES_MOST), next: "" };
  });
  useLive((event) => {
    if (event.type === "file_change" && event.file_id === id) read.reload();
  });
  if (read.items.length === 0) return null;
  return (
    <ol className="m-file-words">
      {read.items.map((line, at) => <li key={at}>{line || "\u200b"}</li>)}
    </ol>
  );
}

/** Copies a file's link: the message it was shared in, or its own address. */
async function copyLink(t: Words, file: string) {
  const answer = await callMethod("files.info", { file });
  const link = answer.ok ? String((answer.file as { permalink?: string }).permalink ?? "") : "";
  if (link && (await copyText(new URL(link, linkOrigin()).href))) sayDone(t("linkCopied"));
}

export function useFileOpening(o: {
  t: Words;
  language: string;
  workspace: string;
  me: string;
  names: Record<string, string>;
  channelName: (id: string) => string | undefined;
  openPerson: (id: string) => void;
  openChannel: (id: string, ts?: string) => void;
  // The details opening: the other panes in the thread's place close.
  onOpen: () => void;
}): { pane: ReactNode; layer: ReactNode; close: () => void } {
  const { t } = o;
  const [viewing, setViewing] = useState<Opened | null>(null);
  const [details, setDetails] = useState<Opened | null>(null);
  const { foot, menu, describe, windows } = useFileTools(t, o.me);
  const naming = useFileSectionWindow(t);
  useLive((event) => {
    if (event.type === "copy_file_link") void copyLink(t, String(event.file));
    if (event.type !== "open_file" || !event.file) return;
    const file = event.file as ShownFile;
    // It is among those the reader opened last (the Files tab's "최근에 확인함"); nothing shows of it.
    void callMethod("files.info", { file: file.id, opened: "true" }).then((answer) => answer.ok);
    const beside = ((event.files as ShownFile[] | undefined) ?? [file]).filter((one) => openingOf(one) !== "details");
    const opened: Opened = {
      file, files: beside, sender: String(event.sender ?? ""), at: typeof event.at === "number" ? new Date(event.at) : undefined,
      where: typeof event.where === "string" ? event.where : undefined, channel: typeof event.channel === "string" ? event.channel : undefined,
      onThread: event.onThread as Opened["onThread"], back: event.back as Opened["back"],
    };
    if (event.details === true || openingOf(file) === "details") (setViewing(null), o.onOpen(), setDetails(opened));
    else setViewing(opened);
  });
  const about = (opened: Opened, file: ShownFile, onClose?: () => void, onBack?: () => void) => (
    <GivenDetails
      key={file.id}
      t={t}
      language={o.language}
      kind="file"
      id={file.id}
      title={file.title || file.name}
      owner={file.user || undefined}
      created={opened.at ? Math.floor(opened.at.getTime() / 1000) : undefined}
      me={o.me}
      names={o.names}
      channelName={o.channelName}
      openPerson={(id) => (setViewing(null), o.openPerson(id))}
      openChannel={(id, ts) => (setViewing(null), o.openChannel(id, ts))}
      onClose={onClose}
      onBack={onBack}
      preview={file.url ? <FileWords id={file.id} /> : undefined}
      onShare={file.url ? () => broadcast({ type: "share_file", file, sender: opened.sender, at: opened.at?.getTime() }) : undefined}
      menu={file.url ? foot(file, opened) : undefined}
    />
  );
  const layer = (
    <>
      {viewing && (
        <FileViewer
          key={viewing.file.id}
          t={t}
          language={o.language}
          files={viewing.files}
          start={Math.max(0, viewing.files.findIndex((one) => one.id === viewing.file.id))}
          sender={viewing.sender}
          at={viewing.at}
          where={viewing.where}
          onThread={viewing.onThread}
          onClose={(threaded) => (setViewing(null), threaded && broadcast({ type: "close_thread" }))}
          words={(file) => openingOf(file) === "picture" && file.user === o.me && (
            <button type="button" className="m-viewer-alt" onClick={() => describe(file)}>{t(file.alt ? "altButton" : "altAdd")}</button>
          )}
          menu={(file) => menu(file, viewing)}
          details={(file) => about(viewing, file)}
        />
      )}
      {windows}
      {naming}
      <DropBand t={t} workspace={o.workspace} />
    </>
  );
  const back = details?.back;
  return { pane: details ? about(details, details.file, () => setDetails(null), back && (() => (setDetails(null), back()))) : undefined, layer, close: () => setDetails(null) };
}
