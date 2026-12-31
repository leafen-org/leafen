import { forPlayer } from "../../../../shared-web/src/forPlayer";
import { shownFileName } from "../../../../shared-web/src/fileNames";
import { useEffect, useRef, useState } from "react";
import { DocumentPreviewFrame } from "@/components/apps/DocumentPreview";
import { DocumentSheetTabs, useDocumentSheets } from "@/components/apps/DocumentSheetTabs";
import { embedDocumentKind } from "@/lib/documentKinds";
import type { GraphBlock } from "../../contentGraph";
import { readShownText } from "../../../../shared-web/src/readText";
import { fileWaitsForServer, retryWhenServerMayAnswer, triesInRow } from "../../lib/serverReach";
import { readStoredFileAt } from "../../lib/storedFileRead";
import { usePublicFileUrl } from "../../lib/publicFileUrls";
import { blockItemText, blockTypeLabel } from "./blockItemLabels";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";
import { EmbedFrame, useEmbedSize } from "./EmbedFrame";
import { ImageBlockTools } from "./ImageBlockTools";
import { BlockCornerHandles, PictureHandlePlace } from "./BlockCornerHandles";
import { ManagedFileBlock } from "./ManagedFileBlock";
import { useEmbedInteract } from "./EmbedInteractOverlay";
import { useBlockFileActions } from "./useBlockFileActions";
import { PhoneEmbedCard, usePhoneEmbedForm } from "./PhoneEmbedCard";
import { openUploadedEmbedPreview } from "./uploadedEmbedPreview";
import { openDocumentPresentation } from "@/components/apps/DocumentPresentation";
import { DocumentEmbedHead } from "./DocumentEmbedHead";

// An uploaded embed renders inline from an object URL of its file, so no
// expiring capability URL reaches the page. An embed file is a document, a
// media file, a text file (drawn as text, whatever it holds) or another file.
// Its handles go by its kind:
// a picture's or video's every one of a link embed's, hugging what it draws,
// its height following its width; a sound none, nor tools; a Word or
// PowerPoint file's its foot alone; a sheet's (Excel, CSV) its corners alone.
// A phone shows a document's embed as a card or its file row (phoneEmbedForm).

const MANAGED_EMBED_MAX_BYTES = 50 * 1024 * 1024;
// A PDF's pages are PdfEmbed's.
type ManagedEmbedKind = "image" | "video" | "audio" | "docx" | "xlsx" | "pptx" | "csv" | "sheet" | "text" | "file";

type ManagedEmbedPreview = { kind: ManagedEmbedKind; url: string; text?: string };
// Status messages are kept as catalog keys and translated when shown.
type ManagedEmbedStatus = "" | "showsWhenConnected" | "embed.publicUnavailable" | "embed.fileNotFound" | "embed.loading" | "embed.loadFailed";

function managedEmbedKind(contentType: string): ManagedEmbedKind | null {
  if (contentType.startsWith("image/")) return "image";
  if (contentType.startsWith("video/")) return "video";
  if (contentType.startsWith("audio/")) return "audio";
  return null;
}

// A text file shows its words in the frame (the browser's plain text, 692 ×
// 320), drawn as text here so
// nothing in it runs; any other file shows its row there.
function otherEmbedKind(contentType: string): ManagedEmbedKind {
  return contentType.startsWith("text/") || contentType === "application/json" ? "text" : "file";
}

type DocumentKind = "docx" | "xlsx" | "pptx" | "csv" | "sheet";
const documentKind = (kind: ManagedEmbedKind | null): kind is DocumentKind =>
  kind === "docx" || kind === "xlsx" || kind === "pptx" || kind === "csv" || kind === "sheet";

export function ManagedEmbedBlock({ adapter, block, nested = false }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested?: boolean }) {
  const fileId = String(block.content.fileId ?? "");
  const name = shownFileName(String(block.content.name ?? "")) || blockTypeLabel("embed");
  const contentType = String(block.content.contentType ?? "").split(";")[0].trim().toLowerCase();
  // A Word, Excel or PowerPoint file shows in the page through Leafen's
  // document preview, a CSV file as a sheet; one stored without its type
  // goes by its name.
  const form = usePhoneEmbedForm(name, contentType);
  const kind = form === "row" ? "file" : managedEmbedKind(contentType) ?? embedDocumentKind(name, contentType) ?? (fileId ? otherEmbedKind(contentType) : null);
  const [preview, setPreview] = useState<ManagedEmbedPreview | null>(null);
  const [status, setStatus] = useState<ManagedEmbedStatus>("");
  // Read again, once the server may answer, a file it was away for.
  const [again, setAgain] = useState(0);
  const tries = useRef(triesInRow());
  const publicFileUrl = usePublicFileUrl();
  // A drawn document takes presses only once its "상호 작용" is pressed.
  const interact = useEmbedInteract(Boolean(preview && documentKind(preview.kind)));
  // A document's frame is 320px as an embed is made, or the height the block
  // keeps (480 when added from a file's preview).
  const size = useEmbedSize(adapter, block, nested);
  const shapeRef = useRef<HTMLDivElement>(null);
  // A sheet drawn as a plain table has its sheets' tabs beside its name.
  const sheets = useDocumentSheets();
  // A document that can't be drawn may offer its file instead (DocumentPreviewFrame).
  const fileActions = useBlockFileActions(block, adapter.session);

  useEffect(() => {
    setPreview(null);
    if (!adapter.session && !publicFileUrl) {
      setStatus("embed.publicUnavailable");
      return;
    }
    if (!fileId || !kind) {
      setStatus("embed.fileNotFound");
      return;
    }
    // A file of no kind the page draws is its row, which reads nothing yet, as a phone's card.
    if (kind === "file" || form === "card") {
      setStatus("");
      return;
    }
    let current = true;
    let objectURL = "";
    let stopWaiting = () => {};
    setStatus((now) => now === "showsWhenConnected" ? now : "embed.loading");
    void (async () => {
      const blob = await readStoredFileAt(fileId, publicFileUrl, async (address) => {
        const response = await fetch(address);
        if (!response.ok) throw new Error("embed file is unavailable");
        return response.blob();
      });
      if (blob.size > MANAGED_EMBED_MAX_BYTES) throw new Error("embed file exceeds the preview limit");
      if (!current) return;
      if (kind === "text") {
        const { text } = readShownText(new Uint8Array(await blob.arrayBuffer()));
        if (current) setPreview({ kind, url: "", text });
        return;
      }
      objectURL = URL.createObjectURL(new Blob([blob], { type: contentType }));
      const url = kind === "video" || kind === "audio" ? await forPlayer(objectURL) : objectURL;
      if (current) setPreview({ kind, url });
    })().then(() => {
      if (current) setStatus("");
    }).catch(async (error: unknown) => {
      const waits = await fileWaitsForServer(error);
      if (!current) return;
      setStatus(waits ? "showsWhenConnected" : "embed.loadFailed");
      if (waits) stopWaiting = retryWhenServerMayAnswer(() => setAgain((times) => times + 1), tries.current);
    });
    return () => {
      current = false;
      stopWaiting();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [adapter.session, contentType, fileId, form, kind, publicFileUrl, again]);

  if (form === "card") return <PhoneEmbedCard adapter={adapter} block={block} marks={{ "data-managed-embed": kind ?? "unsupported" }} />;
  if (kind === "text" || kind === "file") {
    return <EmbedFrame adapter={adapter} block={block} nested={nested} marks={{ "data-managed-embed": kind }}>
      {kind === "file" ? <div className={styles.fileEmbedRow}>
        {/* A phone's sheet row opens the sheet, as its card would. */}
        <ManagedFileBlock block={block} session={adapter.session} readOnly={adapter.readOnly} pageId={adapter.pageId} workspaceId={adapter.workspaceId}
          onPreview={form === "row" ? () => {
            if (!openUploadedEmbedPreview(block, { session: adapter.session, actions: fileActions, pageId: adapter.pageId, workspaceId: adapter.workspaceId })) fileActions.open();
          } : undefined} />
      </div> : preview?.kind === "text" ? <pre className={styles.textEmbed} data-text-embed="true">{preview.text}</pre>
        : <div className={styles.mediaEmpty} role="status">{status ? blockItemText(status) : ""}</div>}
    </EmbedFrame>;
  }

  let content = <div className={styles.mediaEmpty} role="status">{status ? blockItemText(status) : ""}</div>;
  if (preview?.kind === "image") {
    content = <img src={preview.url} alt={name} />;
  } else if (preview?.kind === "video") {
    content = <video src={preview.url} controls playsInline />;
  } else if (preview?.kind === "audio") {
    content = <audio src={preview.url} controls />;
  } else if (preview && documentKind(preview.kind)) {
    const url = preview.url;
    // A CSV file is drawn as a sheet, by the preview's sheet reader.
    content = <DocumentPreviewFrame kind={preview.kind} title={name} embedded failedClassName={styles.documentEmbedFailed}
      className={styles.documentEmbedFrame} style={{ height: size.height }}
      read={async () => (await fetch(url)).arrayBuffer()} sheet={sheets.at} onFrameMessage={sheets.heard}
      onDownload={fileActions.available ? fileActions.download : undefined} />;
  }
  const marks = { "data-managed-embed": kind ?? "unsupported" };
  if (documentKind(kind)) {
    return (
      <figure ref={size.figureRef} className={styles.embedBlock} contentEditable={false} {...marks} {...size.figureProps}>
        <DocumentEmbedHead adapter={adapter} block={block} name={name} kind={kind}
          tabs={<DocumentSheetTabs names={sheets.names} at={sheets.at} onPick={sheets.pick} label={blockItemText("file.previewSheets")} />}
          onPresent={() => {
            if (preview?.kind === "pptx") openDocumentPresentation({ name, read: async () => (await fetch(preview.url)).arrayBuffer() });
          }} />
        <div className={`${styles.embedFrame} ${styles.documentEmbedBox} ${interact.frameClassName}`} data-embed-frame="true">
          <PictureHandlePlace align={size.align} />
          <div ref={shapeRef} className={interact.contentClassName} style={{ height: size.height }} data-embed-shape>{content}</div>
          {interact.overlay}
          {!adapter.readOnly ? <BlockCornerHandles kind="embed" figureRef={size.figureRef} boxRef={shapeRef}
            grips={kind === "docx" || kind === "pptx" ? "foot" : "corners"} onSize={size.onSize} onEnd={(end) => size.onEnd(end, true)} /> : null}
        </div>
      </figure>
    );
  }
  return (
    <figure ref={size.figureRef} className={styles.embedBlock} contentEditable={false} {...marks} {...size.figureProps}>
      <div className={`${styles.embedFrame} ${styles.mediaEmbedFrame}`} data-embed-frame="true">
        {/* Its chosen wash goes round its box, a smaller picture's too. */}
        <PictureHandlePlace align={size.align} />
        {/* A picture at its own size no wider than the frame, at its start; a video and a sound across it. */}
        <div ref={shapeRef} className={styles.mediaEmbedShape} data-fill={kind === "image" ? undefined : "true"} data-embed-shape>
          {content}
          {preview && !adapter.readOnly && kind !== "audio" ? <>
            <ImageBlockTools adapter={adapter} block={block} mode="embed" align={size.align} />
            <BlockCornerHandles kind="embed" figureRef={size.figureRef} boxRef={shapeRef} grips="edges" onSize={size.onSize}
              onEnd={(end) => size.onEnd(end, false)} />
          </> : null}
        </div>
      </div>
    </figure>
  );
}
