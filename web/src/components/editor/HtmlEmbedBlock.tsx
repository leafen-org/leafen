import { fileNameInLine, shownFileName } from "../../../../shared-web/src/fileNames";
import { useRef } from "react";
import { DocumentEmbedHead } from "./DocumentEmbedHead";
import { useEmbedInteract } from "./EmbedInteractOverlay";
import { BlockCornerHandles, PictureHandlePlace } from "./BlockCornerHandles";
import { useEmbedSize } from "./EmbedFrame";
import editorStyles from "./editorStyles.generated.module.css";
import { appPlatformBounds } from "@/appPlatformWire.generated";
import type { GraphBlock } from "@/contentGraph";
import { CodeIcon, OpenInNew } from "@/icons/leafen";
import { isSandboxedHtmlFile } from "@/lib/fileSecurity";
import { useHeldRevision, usePageHeld } from "@/lib/heldThings";
import { usePublicFileUrl } from "@/lib/publicFileUrls";
import { sandboxedHtmlContentType } from "@/fileSecurityPolicy.generated";
import { blockItemText } from "./blockItemLabels";
import { blockUploadProgressLabel } from "./fileDrop";
import { useMediaBlockUpload } from "./mediaBlockUpload";
import { BlockEmptyPopover, BlockEmptyUploadPane, BlockEmptyRow } from "./BlockEmptyPopover";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./HtmlEmbedBlock.module.css";
import { HeldPlace } from "./HeldFrame";
import { HtmlFrameStopped, HtmlFrameView } from "./HtmlFrameView";
import { PhoneEmbedCard, usePhoneEmbedForm } from "./PhoneEmbedCard";
import { useHtmlFrame } from "./useHtmlFrame";

// User HTML (docs/app-platform.md 14). An empty "HTML" block is a gray row;
// pressed, it opens a window to choose or drop an HTML file (no AI
// generation: there is no AI in the editor).
// An uploaded HTML file is drawn under its name, marked as user HTML, in a
// frame with no origin that the server opens with a ticket: no bridge and
// none of Leafen's data, so its own scripts may run. It stands as a
// document embed does: its head ("전체화면으로 열기"
// and "더 보기") and rounded frame, 500px high until sized, the page 16px in
// from its sides, its corners and foot to size it; until its "상호 작용" is
// pressed it takes no press or wheel, as a document's. A phone shows it as a
// card (PhoneEmbedCard).

export function HtmlEmbedEmpty({ adapter, block }: { adapter: NativeEditorGraphAdapter; block: GraphBlock }) {
  const { progress, error, setError, upload } = useMediaBlockUpload(adapter, block, "file");

  function choose(file: File | undefined) {
    if (!file) return;
    if (!isSandboxedHtmlFile(file)) {
      setError(blockItemText("htmlEmbed.wrongType"));
      return;
    }
    upload(file);
  }

  if (adapter.readOnly) return <BlockEmptyRow name="html" icon={<OpenInNew size="regular" />} label={blockItemText("htmlEmbed.title")} />;
  // The empty media blocks' row and window (BlockEmptyPopover); made from the
  // "/" menu, it opens on its upload choice, as the file blocks do.
  return (
    <BlockEmptyPopover blockId={block.id} name="html" icon={<OpenInNew size="regular" />} label={blockItemText("htmlEmbed.title")}
      width={540} tabs={[{ id: "upload", label: blockItemText("htmlEmbed.tab") }]} phoneTitle={blockItemText("htmlEmbed.phoneTitle")} phoneHalf
      rowHint={<>
        {progress ? <div className={styles.status} role="status" aria-live="polite">
          {blockUploadProgressLabel(progress)} · {fileNameInLine(progress.fileName)}</div> : null}
        {error ? <div className={styles.error} role="alert">{error}</div> : null}
      </>}>
      {() => (
        <BlockEmptyUploadPane accept=".html,.htm,text/html" choose={blockItemText("htmlEmbed.upload")} phoneChoose={blockItemText("htmlEmbed.phoneChoose")} progress={progress}
          drop={{ title: blockItemText("htmlEmbed.upload"), hint: blockItemText("htmlEmbed.drop"), icon: <CodeIcon size="wide" /> }}
          onFile={choose} />
      )}
    </BlockEmptyPopover>
  );
}

export function HtmlEmbedFrame({ adapter, block, nested = false }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; nested?: boolean }) {
  const fileId = String(block.content.fileId ?? "");
  const name = shownFileName(String(block.content.name ?? "")) || "HTML";
  const publicFileUrl = usePublicFileUrl();
  const form = usePhoneEmbedForm(name, sandboxedHtmlContentType);
  // A phone's card asks for no frame until it is opened.
  const state = useHtmlFrame(form ? "" : fileId, block.id, adapter.session, publicFileUrl, useHeldRevision(adapter.pageId));
  const held = usePageHeld(adapter.session, adapter.pageId, state.kind === "shut");
  const size = useEmbedSize(adapter, block, nested, { defaultHeight: appPlatformBounds.htmlFrameHeight });
  const shapeRef = useRef<HTMLDivElement>(null);
  const interact = useEmbedInteract(state.kind === "ready");

  if (form) return <PhoneEmbedCard adapter={adapter} block={block} marks={{ "data-html-embed": "card" }} />;
  return (
    <figure ref={size.figureRef} className={editorStyles.embedBlock} contentEditable={false} data-html-embed={state.kind} {...size.figureProps}>
      <DocumentEmbedHead adapter={adapter} block={block} name={name} kind="html"
        mark={<span className={styles.mark} title={blockItemText("htmlEmbed.markHint")}>{blockItemText("htmlEmbed.mark")}</span>}
        more={{ "aria-label": blockItemText("htmlEmbed.more"), "data-html-embed-more": "" }} />
      <div className={`${editorStyles.embedFrame} ${editorStyles.documentEmbedBox} ${styles.frame} ${interact.frameClassName}`} data-embed-frame="true">
        <PictureHandlePlace align={size.align} />
        <div ref={shapeRef} className={`${styles.shape} ${interact.contentClassName}`} style={{ height: size.height }} data-embed-shape data-shut={state.kind === "shut" || undefined}>
          {state.kind === "shut" ? <HeldPlace session={adapter.session} pageId={adapter.pageId} fills shown="html" name={name}
            thing={[...held.things.values()].find(({ blockId }) => blockId === block.id)} state={held.state} /> : <HtmlFrameView state={state} title={name} lazy />}
        </div>
        {interact.overlay}
        {!adapter.readOnly ? <BlockCornerHandles kind="embed" grips="corners-foot" figureRef={size.figureRef} boxRef={shapeRef}
          onSize={size.onSize} onEnd={(end) => size.onEnd(end, true)} /> : null}
      </div>
      <HtmlFrameStopped state={state} />
    </figure>
  );
}
