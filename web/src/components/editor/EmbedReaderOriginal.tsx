import { touchScreen } from "@/lib/screenKind";
import { blockItemText } from "./blockItemLabels";
import styles from "./EmbedReaderOriginal.module.css";

/**
 * A link's embed for a reader on a touch screen: "원본 보기" over its frame's
 * top right, which opens the address it was given (the chip always there;
 * an editor's is the block's "⋯", ImageBlockTools). A reader on a
 * computer has none, as before.
 */
export function EmbedReaderOriginal({ href }: { href: string }) {
  if (!href || !touchScreen()) return null;
  return <a className={styles.chip} href={href} target="_blank" rel="noreferrer" contentEditable={false}
    data-embed-reader-original>{blockItemText("image.tips.original")}</a>;
}
