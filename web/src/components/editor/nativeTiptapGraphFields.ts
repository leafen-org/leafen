import type { NativeProjectedBlock } from "./nativeTiptapBinding";
import { fragmentToNativeRichText } from "./nativeTiptapInline";

/** Captions/cells remain native graph fields, rather than new Y.Text roots. */
export function nativeTiptapGraphProps(block: NativeProjectedBlock): Record<string, unknown> {
  const props = { ...block.container.attrs.props };
  if (block.node.type.name === "nativeTableCells") props.cells = Array.from({ length: block.node.childCount },
    (_, index) => fragmentToNativeRichText(block.node.child(index).content));
  block.container.forEach(node => {
    if (node.type.name !== "nativeCaption") return;
    props.caption = fragmentToNativeRichText(node.content);
    // A caption the page holds stays open with its words all taken out, its
    // "캡션 작성" showing, until the caret leaves it or Backspace closes it,
    // image, file, code and bookmark captions alike; one shown only for its
    // words would otherwise go
    // with the last of them (blockCaptionShown).
    if (node.content.size === 0) props.captionVisible = true;
  });
  return props;
}

export function nativeTiptapGraphFieldsEqual(a: NativeProjectedBlock, b: NativeProjectedBlock) {
  if (a.node.type.name === "nativeTableCells" && !a.node.eq(b.node)) return false;
  const caption = (block: NativeProjectedBlock) => {
    let result = null as typeof block.node | null;
    block.container.forEach(node => { if (node.type.name === "nativeCaption") result = node; });
    return result;
  };
  const first = caption(a), last = caption(b);
  return first === last || !!first && !!last && first.eq(last);
}
