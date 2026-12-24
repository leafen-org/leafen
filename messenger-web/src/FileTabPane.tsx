// A file at a conversation's top ("탭으로 추가"): its name and its ⋮ above, the
// file itself below — a PDF's or an office file's pages, a picture, a video, a
// file of words' lines, any other's card to download. One deleted goes from the
// top, and the messages show again; the folders' tabs open beside it here
// (FolderPane.tsx).
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { VideoClip } from "./ClipPlayer";
import { OfficeStage, PdfStage } from "./DocumentStage";
import { ReadFailed } from "./FailedLine";
import { kindOf, kindWords, markOf } from "./fileKinds";
import { isPdf, isWords, openingOf } from "./fileOpening";
import { useFileTools } from "./FileTools";
import type { FileObject } from "./filesWire.generated";
import { FolderPane } from "./FolderPane";
import { useLive } from "./liveBus";
import { filesOf, type ShownFile } from "./MessageFiles";
import { FileWords } from "./useFileOpening";
import type { Words } from "./words";

type Top = { t: Words; language: string; me: string; names: Record<string, string>; channel: string; where: string; changes: boolean; onGone: () => void };

/** What a tab of a conversation's own folders or files shows: "folder:F…" or "file:F…". */
export function TopPane(o: Top & { view: string }) {
  const [kind, id] = [o.view.slice(0, o.view.indexOf(":")), o.view.slice(o.view.indexOf(":") + 1)];
  return kind === "file" ? <FileTabPane {...o} file={id} /> : <FolderPane {...o} folder={id} />;
}

function FileTabPane(o: Top & { file: string }) {
  const { t } = o;
  const [file, setFile] = useState<ShownFile | null>(null);
  const [why, setWhy] = useState("");
  const [again, setAgain] = useState(0);
  useEffect(() => {
    let live = true;
    void callMethod("files.info", { file: o.file }).then((answer: { ok: boolean; error?: string; file?: FileObject }) => {
      if (!live) return;
      const shown = answer.ok ? filesOf([answer.file])?.[0] : undefined;
      if (shown) (setFile(shown), setWhy(""));
      else if (answer.error === "file_not_found" || answer.error === "file_deleted") o.onGone();
      else setWhy(answer.ok ? "file_not_found" : answer.error!);
    });
    return () => void (live = false);
  }, [o.file, again]);
  useLive((event) => {
    if (event.file_id !== o.file) return;
    if (event.type === "file_deleted") o.onGone();
    else if (event.type === "file_change") setAgain((now) => now + 1);
  });
  const { menu, windows } = useFileTools(t, o.me);
  if (!file) return <div className="m-files-pane">{why && <ReadFailed t={t} why={why} words={t("fileTabFailed")} onRetry={() => setAgain(again + 1)} />}</div>;
  const opening = openingOf(file);
  const by = { sender: o.names[file.user] ?? file.user, channel: o.channel };
  return (
    <div className="m-files-pane m-file-tab">
      <div className="m-folder-head">
        <h2>{file.title || file.name}</h2>
        {file.url && menu(file, by)}
      </div>
      <div className="m-file-tab-stage">
        {opening === "picture" ? (
          <img className="m-file-tab-picture" src={file.url} alt={file.alt || file.title} />
        ) : opening === "video" ? (
          <VideoClip t={t} file={file} />
        ) : opening === "document" && isPdf(file) ? (
          <PdfStage t={t} file={file} />
        ) : opening === "document" ? (
          <OfficeStage t={t} language={o.language} file={file} />
        ) : isWords(file) && file.url ? (
          <FileWords id={file.id} />
        ) : (
          <a className="m-file-card" href={file.download} download={file.name}>
            <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name)}</span>
            <span className="m-attached-words">
              <strong>{file.title || file.name}</strong>
              <small>{kindWords(t, file.name, file.mimetype)}</small>
            </span>
          </a>
        )}
      </div>
      {windows}
    </div>
  );
}
