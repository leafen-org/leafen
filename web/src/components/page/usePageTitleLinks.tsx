import { closeHistory } from "@tiptap/pm/history";
import { useLayoutEffect, useMemo, useState } from "react";
import { usePressedEquation } from "@/components/database/cellEquationPress";
import { RichTextCellToolbar } from "@/components/database/RichTextCellToolbar";
import { useProductPages } from "@/components/product/productPagesContext";
import type { Page } from "@/types";
import { FieldLinks } from "../editor/NativeTiptapLinkPill";
import { requestNativeTiptapLinkEdit } from "../editor/nativeTiptapInlineUiEvents";
import type { PageTitleEngine } from "./pageTitleEngine";

/**
 * The links of a page's title, as the body's are: the pointer on one brings
 * its address, a copy button and "편집", a press opens it, and ⌘K over chosen
 * words opens the window that links them (no bar shows over a title's words),
 * or a link's own window over one's. A title only read has no "편집" and no
 * window. On a touch screen its links are its line of tools' (phoneTitleTools).
 * An equation pressed opens its TeX, by the same window as a cell's.
 */
export function usePageTitleLinks(page: Page, readOnly: boolean, engine: () => PageTitleEngine | null) {
  const product = useProductPages(), session = product?.session;
  const [core, setCore] = useState<PageTitleEngine | null>(null);
  // The field is made in its owner's layout effect; its links' windows follow it.
  useLayoutEffect(() => {
    const made = engine();
    if (made !== core) setCore(made);
  });
  const [request, setRequest] = useState(0);
  const source = useMemo(() => session ? { session, workspaceId: page.workspaceId } : undefined, [session, page.workspaceId]);
  const requested = () => {
    const editor = engine()?.editor;
    if (!editor) return;
    const { doc, selection: { from }, schema } = editor.state;
    if (schema.marks.link.isInSet(doc.resolve(from + 1).marks())) requestNativeTiptapLinkEdit(editor);
    else setRequest((asked) => asked + 1);
  };
  const equation = usePressedEquation(core?.field ?? null, () => !readOnly);
  const element = core && !core.editor.isDestroyed ? <>
    <FieldLinks field={{ editor: core.editor, readOnly, pages: product?.pages, source, fromElsewhere: core.fromElsewhere,
      endTyping: closeHistory, touchIsOwn: true }} />
    {readOnly ? null : <RichTextCellToolbar core={core.field} linkRequest={request} equation={equation} linkPages={source} linkOnly marksLinkTarget />}
  </> : null;
  return { requested, element };
}
