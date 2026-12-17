// The one host of what pressing a file opens (fileOpening.ts), wherever it
// was pressed: a picture's view or a document's over everything; any other
// file's details in the thread's place, as Slack's "파일" — its name, whose it
// is and when it was made, a text file's words with each line numbered, where
// it was shared, and at its foot its download and ⋮ —, closed by its ✕.
import { useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { DocumentViewer } from "./DocumentViewer";
import { openingOf } from "./fileOpening";
import { useFileTools } from "./FileTools";
import { FileViewer } from "./FileViewer";
import { GivenDetails } from "./GivenDetails";
import { useLive } from "./liveBus";
import type { ShownFile } from "./MessageFiles";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Opened = { file: ShownFile; sender: string; at?: Date };

/** Lines of a text file shown at most, as the start of a long one. */
const LINES_MOST = 200;

/** A text file's words as its details show them, each line numbered; nothing for a file that isn't words. */
function FileWords({ id }: { id: string }) {
  const read = useRead<string>(id, async () => {
    const answer = await callMethod("files.info", { file: id, content: "true" });
    if (!answer.ok) return { why: answer.error };
    const content = (answer.file as { content?: string }).content;
    return { items: content === undefined ? [] : content.replace(/\n$/u, "").split("\n").slice(0, LINES_MOST), next: "" };
  });
  if (read.items.length === 0) return null;
  return (
    <ol className="m-file-words">
      {read.items.map((line, at) => <li key={at}>{line || "\u200b"}</li>)}
    </ol>
  );
}

export function useFileOpening(o: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  channelName: (id: string) => string | undefined;
  openPerson: (id: string) => void;
  openChannel: (id: string) => void;
  // The details opening: the other panes in the thread's place close.
  onOpen: () => void;
}): { pane: ReactNode; layer: ReactNode; close: () => void } {
  const [viewing, setViewing] = useState<Opened | null>(null);
  const [details, setDetails] = useState<Opened | null>(null);
  const { tools, windows } = useFileTools(o.t, o.me);
  useLive((event) => {
    if (event.type !== "open_file" || !event.file) return;
    const opened = { file: event.file as ShownFile, sender: String(event.sender ?? ""), at: typeof event.at === "number" ? new Date(event.at) : undefined };
    if (openingOf(opened.file) === "details") (o.onOpen(), setDetails(opened));
    else setViewing(opened);
  });
  const shown = viewing && { t: o.t, language: o.language, sender: viewing.sender, at: viewing.at, onClose: () => setViewing(null) };
  const layer = (
    <>
      {shown && viewing && (openingOf(viewing.file) === "picture"
        ? <FileViewer {...shown} files={[viewing.file]} start={0} />
        : <DocumentViewer {...shown} file={viewing.file} />)}
      {windows}
    </>
  );
  const file = details?.file;
  const pane = file ? (
    <GivenDetails
      key={file.id}
      t={o.t}
      language={o.language}
      kind="file"
      id={file.id}
      title={file.title || file.name}
      owner={file.user || undefined}
      created={details.at ? Math.floor(details.at.getTime() / 1000) : undefined}
      me={o.me}
      names={o.names}
      channelName={o.channelName}
      openPerson={o.openPerson}
      openChannel={o.openChannel}
      onClose={() => setDetails(null)}
      preview={file.url ? <FileWords id={file.id} /> : undefined}
      menu={file.url ? tools(file) : undefined}
    />
  ) : undefined;
  return { pane, layer, close: () => setDetails(null) };
}
