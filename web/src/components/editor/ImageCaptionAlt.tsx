import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { GraphBlock } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { ImageAltTextWindow } from "./ImageAltText";
import css from "./ImageCaptionAlt.module.css";

/** Whether a picture's caption line offers "ALT": a picture with no alt text, to its writer. */
export function captionOffersAlt(block: GraphBlock | null | undefined, adapter: { readOnly?: boolean }, suggesting: boolean) {
  return block?.type === "image" && !adapter.readOnly && !suggesting && !String(block.content.altText ?? block.content.alt ?? "");
}

/**
 * "ALT" at the end of a picture's caption line while the picture has no alt
 * text ("대체 텍스트 추가"; a picture that did not load and an uploaded one
 * alike): a 12px, weight 500 word
 * at the picture's end. It is there while the caption is empty, as it is
 * opened to be written, and fades out over 300ms once a letter is in it, back
 * as it is emptied, whatever the pointer does: a written caption's words run
 * to the line's end with nothing over them (one letter typed hides it, the
 * caption's last letter taken back shows it again; a long caption's first
 * line under a picture in a 321px column runs under its hidden "ALT").
 * A press opens the alt text window; once the picture has alt text, the
 * picture's own "ALT" stands at its foot instead. Pressed under an empty
 * caption, the window opens at "ALT" and the caption closes after it.
 */
export function ImageCaptionAlt({ block, adapter, empty, onOpenChange }: {
  block: GraphBlock; adapter: NativeEditorGraphAdapter; empty: boolean; onOpenChange?: (open: boolean) => void;
}) {
  const { t } = useTranslation("blockHandle");
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpenState] = useState(false);
  const setOpen = (next: boolean) => { setOpenState(next); onOpenChange?.(next); };
  return <span className={css.place} contentEditable={false} data-caption-alt data-written={empty ? undefined : "true"}>
    <button ref={button} type="button" className={css.button} aria-label={t("altText.add")}
      onMouseDown={(event) => { event.preventDefault(); event.stopPropagation(); }}
      onClick={(event) => { event.stopPropagation(); setOpen(true); }}>{t("altText.addShort")}</button>
    {open && button.current ? <ImageAltTextWindow anchor={{ badge: button.current }} alt=""
      onClose={() => setOpen(false)} onSave={(text) => {
        const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
        if (live && text.trim()) adapter.updateBlock(live, { altText: text.trim() });
      }} /> : null}
  </span>;
}
