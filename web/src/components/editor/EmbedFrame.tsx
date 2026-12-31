import { type ReactNode, useRef, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { BlockCornerHandles, framePastColumn, frameShareStyle, PictureHandlePlace, type BlockBoxSize } from "./BlockCornerHandles";
import { embedBoxFrameWidth, embedBoxWidth, embedNarrowed, fileBlockAlignment } from "./blockFileMenuModel";
import { keptWidthPatch, useKeptFrameShare } from "./frameKeptWidth";
import { ImageBlockTools } from "./ImageBlockTools";
import { useCaptionUnder } from "./mediaCaptionPlace";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";

/** An embed's frame height until sized. */
export const EMBED_FRAME_HEIGHT = 320;

/**
 * An embed's size as its handles leave it: its figure's ref and attributes,
 * the height of a frame that has its own, and a drag's moves and end. The end
 * keeps the block's px width (keptWidthPatch) and, where the frame has a
 * height of its own rather than its media's shape, that height.
 */
export function useEmbedSize(adapter: NativeEditorGraphAdapter, block: GraphBlock, nested: boolean,
  { defaultHeight = EMBED_FRAME_HEIGHT, captionUnder = true }: { defaultHeight?: number; captionUnder?: boolean } = {}) {
  const figureRef = useRef<HTMLElement>(null), noCaption = useRef<HTMLElement>(null);
  const [dragged, setDragged] = useState<BlockBoxSize | null>(null);
  const storedWidth = useKeptFrameShare(figureRef, block.content, "embed");
  const storedHeight = typeof block.content.height === "number" && block.content.height > 0 ? block.content.height : undefined;
  const width = dragged?.width ?? storedWidth, height = dragged?.height ?? storedHeight ?? defaultHeight;
  const box = dragged ? undefined : embedBoxWidth(block);
  const align = fileBlockAlignment(block.content.align, nested);
  // Its caption sits under its frame at its width, as a link's embed's (an
  // uploaded picture's, PDF's and HTML file's under their block).
  useCaptionUnder(captionUnder ? figureRef : noCaption, `${box ?? ""}\n${width ?? ""}\n${align}`);
  return {
    figureRef, align, height,
    figureProps: {
      "data-align": align, "data-sized": width && width < 100 || box ? "true" : undefined,
      "data-boxed": box && !width ? "true" : undefined, "data-resizing": dragged ? "true" : undefined, ...framePastColumn(width),
      style: width && width !== 100 ? frameShareStyle(width, "embed") : box ? { width: embedBoxFrameWidth(box) } : undefined,
    },
    onSize: setDragged,
    onEnd(size: BlockBoxSize | null, ownHeight: boolean) {
      setDragged(null);
      const patch = keptWidthPatch(size, block.content);
      if (!size) return;
      if (ownHeight && (patch || size.height !== storedHeight)) adapter.updateBlock(block, { ...patch, height: size.height });
      else if (!ownHeight && patch) adapter.updateBlock(block, patch);
    },
  };
}

/**
 * A text file's, another file's or a PDF's embed in a frame of its own: the
 * column wide, 8px in, 320px high until its sides or
 * foot are dragged, as a link's embed (LinkEmbedBlock), its tools on hover —
 * a link's PDF in the box the block API gave it (embedBoxWidth).
 */
export function EmbedFrame({ adapter, block, nested, marks, mode = "embed", alignWhenNarrowed = false, captionUnder = false, frameClassName = "", readerTools = false, children }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; nested: boolean;
  /** What names the figure: its data attributes. */
  marks: Record<`data-${string}`, string | undefined>;
  /** "web" for a link's, "embed" for a file's (ImageBlockTools). */
  mode?: "web" | "embed";
  /** Offers the alignment tool only on a frame narrower than its column, as a PDF's. */
  alignWhenNarrowed?: boolean;
  /** Its caption sits under its frame at its width, as a link's embed's. */
  captionUnder?: boolean;
  frameClassName?: string;
  /**
   * Whether a signed-in reader has its tools that change nothing (ImageBlockTools), as a guest over
   * an uploaded PDF's embed does; over a frame of a page or a linked file they have none.
   */
  readerTools?: boolean;
  children: ReactNode;
}) {
  const size = useEmbedSize(adapter, block, nested, { captionUnder });
  const boxRef = useRef<HTMLDivElement>(null);
  return (
    <figure ref={size.figureRef} className={styles.embedBlock} contentEditable={false} {...marks} {...size.figureProps}>
      <div ref={boxRef} className={`${styles.embedFrame} ${styles.webEmbedFrame} ${frameClassName}`} data-embed-frame="true" style={{ height: size.height }}>
        <PictureHandlePlace align={size.align} />
        {children}
        {!adapter.readOnly ? <>
          <ImageBlockTools adapter={adapter} block={block} mode={mode} align={size.align}
            canAlign={!alignWhenNarrowed || embedNarrowed(block)} />
          <BlockCornerHandles kind="embed" figureRef={size.figureRef} boxRef={boxRef} grips="edges" onSize={size.onSize}
            onEnd={(end) => size.onEnd(end, true)} />
        </> : readerTools && adapter.session ? <ImageBlockTools adapter={adapter} block={block} mode={mode} align={size.align} canAlign={false} /> : null}
      </div>
    </figure>
  );
}
