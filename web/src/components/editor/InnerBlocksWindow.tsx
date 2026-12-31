import { useEffect, useId, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { X } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { blockItemText } from "./blockItemText";
import { Editor } from "./Editor";
import { editorBlockById } from "./editorBlockIndex";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { InsideOpen } from "./nativeTiptapLiveState";
import { useInsideOpen } from "./nativeTiptapReactContext";
import styles from "./InnerBlocks.module.css";

/**
 * The blocks a page's editor doesn't draw in the block holding them, opened
 * from the row standing for them (InnerBlocksRow): an editor of the same
 * page, of what that block holds alone, in a window of its own — read and
 * changed there as anywhere on the page. What goes deeper still stands
 * behind a row there, with a window over this one.
 */
export function InnerBlocksWindow({ adapter }: { adapter: NativeEditorGraphAdapter }) {
  const { inside, close } = useInsideOpen();
  const gone = Boolean(inside && !editorBlockById(adapter.graph, inside.id));
  // Its holder deleted, here or by someone else, it has nothing to show.
  useEffect(() => { if (gone) close(); }, [close, gone]);
  return inside && !gone ? <OpenWindow key={inside.id} adapter={adapter} inside={inside} onClose={close} /> : null;
}

function OpenWindow({ adapter, inside, onClose }: { adapter: NativeEditorGraphAdapter; inside: InsideOpen; onClose(): void }) {
  const { t } = useTranslation(["common"]);
  const overlayRef = useRef<HTMLDivElement>(null), dialogRef = useRef<HTMLElement>(null), titleId = useId();
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose });
  return createPortal(<div ref={overlayRef} className={styles.overlay} style={{ zIndex }}>
    <Backdrop className={styles.backdrop} onClick={onClose} />
    <section ref={dialogRef} className={styles.window} role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1} data-inner-blocks-window>
      <header className={styles.head}>
        <h2 id={titleId} dir="auto">{inside.words.trim() || blockItemText("innerBlocks.inside")}</h2>
        <button type="button" className={styles.close} aria-label={t("common:actions.close")} onClick={onClose}><X size="small" aria-hidden="true" /></button>
      </header>
      <div className={`${styles.body} nscroll`} data-page-scroll>
        <Editor adapter={adapter} rootBlockId={inside.id} loading={false} showPageStarter={false}
          onAddParagraph={() => { adapter.insertChild(inside.id); }}
          onAddDatabase={() => { const block = adapter.insertChild(inside.id);
            if (block) adapter.database.onChooseDatabase?.({ lineId: block.id, replaceLine: true, create: true }); }} />
      </div>
    </section>
  </div>, document.body);
}
