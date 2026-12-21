import { shownFileName } from "../../../../shared-web/src/fileNames";
import { useSyncExternalStore } from "react";
import type { GraphBlock } from "@/contentGraph";
import { LinkCaptureIcon } from "@/icons/leafen";
import { appleTouchDevice } from "@/lib/iosViewport";
import { usePublicFileUrl } from "@/lib/publicFileUrls";
import { followScreenKind, phoneScreen } from "@/lib/screenKind";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./PhoneEmbedCard.module.css";
import { phoneEmbedCardWords, phoneEmbedForm } from "./phoneEmbedForm";
import { openUploadedEmbedPreview } from "./uploadedEmbedPreview";
import { useBlockFileActions } from "./useBlockFileActions";
import editorStyles from "./editorStyles.generated.module.css";
import { ownWords } from "@/lib/textDirection";

/**
 * What a phone shows this uploaded embed as (phoneEmbedForm); null on any
 * other screen, which draws its frame, and on a published page, which has no
 * preview window to open a card's file in.
 */
export function usePhoneEmbedForm(name: string, contentType: string) {
  const phone = useSyncExternalStore(followScreenKind, phoneScreen, () => false);
  const published = usePublicFileUrl() !== null;
  return phone && !published ? phoneEmbedForm(name, contentType, appleTouchDevice()) : null;
}

/**
 * An uploaded document's or HTML file's embed on a phone, as a card: 44px
 * high, round 6px inside a line, 8px in, the embed's mark, its name and its
 * kind at the end. Pressed, it opens the file in Leafen's preview, whose head
 * downloads it — rather than saving the file, which would leave the person
 * to find it and an app to read it with — and a file the preview draws nothing of, as a
 * .doc, opens as its file row does. A long press opens the block's menu
 * (useBlockLongPress).
 */
export function PhoneEmbedCard({ adapter, block, marks }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock;
  /** What names the figure: its data attributes. */
  marks: Record<`data-${string}`, string | undefined>;
}) {
  const name = shownFileName(String(block.content.name ?? ""));
  const words = phoneEmbedCardWords(name, String(block.content.contentType ?? ""));
  const actions = useBlockFileActions(block, adapter.session);
  function open() {
    if (!openUploadedEmbedPreview(block, { session: adapter.session, actions, pageId: adapter.pageId, workspaceId: adapter.workspaceId })) actions.open();
  }
  return <figure className={editorStyles.embedBlock} contentEditable={false} {...marks} data-phone-embed="card">
    <button type="button" className={styles.card} disabled={!actions.available} onClick={open}>
      <LinkCaptureIcon className={styles.mark} aria-hidden="true" />
      <span className={styles.title} {...ownWords()}>{words.title}</span>
      <span className={styles.kind}>{words.kind}</span>
    </button>
  </figure>;
}
