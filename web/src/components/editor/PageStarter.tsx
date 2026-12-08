import { type KeyboardEvent, type RefObject, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNativeToolbar } from "@/lib/nativeToolbar";
import { createFocusManager } from "@react-aria/focus";
import type { GraphViewType } from "@/contentGraph";
import { DocPlainTextIcon, TableIcon } from "@/icons/leafen";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { useOptionalProductToast } from "@/lib/productToast";
import { useProductPages } from "@/components/product/productPagesContext";
import { inDesktopTab } from "@/lib/desktopTabs";
import { PageDatabaseStartPicker } from "./PageDatabaseStartPicker";
import { PageStarterMore, type StarterPill } from "./PageStarterMore";
import { useStarterPillsFolded } from "./pageStarterFold";
import type { EditorPageStarterActions, NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./editorStyles.generated.module.css";

/** How long a page opening takes to settle under its starter. */
const STARTER_SETTLES_MS = 400;

/** Notion's starter lies over the page's foot: its box 254px above the
 * bottom of the page's scroller however tall the head above it is (seen
 * 2026-10-31 at 900, 700 and 450px tall, with a cover and without); how far
 * an empty page reaches under it is the editor's (EditorCanvas). Without a
 * scroller it stays in the flow. */
const STARTER_FOOT = 254;

/** In the Mac and Windows apps Notion's tab bar (40 tall) is in its page's
 * own document, over the page, and the starter keeps its place over that
 * document's foot: 40 lower over the page than in the browser — the pills'
 * middle 38–39 above the window's bottom at 488 and 640 tall, its sidebar
 * open or folded (Notion 7.44.1's Windows app, measured 2026-12-06), where
 * it stood 78 above it here. The strip here is a view of its own over the
 * page's, so the page reaches that foot by the strip's height. */
const DESKTOP_TAB_BAR = 40;

/**
 * How far a page discussion under the title pushes the starter down from the
 * foot, as Notion's does (seen 2026-12-03 in Chrome 1440 at 723 and 823 tall,
 * with a cover and without, a comment with two to four replies): while the
 * discussion is no taller than a comment with two one-line replies the
 * starter keeps its place over the foot, over the discussion's end if it
 * reaches there; once it is taller, the starter goes down by the
 * discussion's height, whatever the head above it, and so stays under it.
 * Notion's discussion of a comment and two replies runs 160 tall, and 167
 * less than the box that holds it here; the push is that height and 87.
 */
const DISCUSSION_KEEPS_FOOT = 336;
const discussionPush = (held: number) => held > DISCUSSION_KEEPS_FOOT ? held - 167 + 87 : 0;

function usePinnedToScrollerFoot(ref: RefObject<HTMLDivElement | null>, visible: boolean) {
  useLayoutEffect(() => {
    const starter = ref.current;
    const surface = starter?.offsetParent;
    let scroller = starter?.parentElement ?? null;
    while (scroller && !/(auto|scroll)/.test(getComputedStyle(scroller).overflowY)) scroller = scroller.parentElement;
    if (!visible || !starter || !(surface instanceof HTMLElement) || !scroller) return;
    const foot = scroller;
    // While the page that shows it opens, it shows once its place holds for
    // a frame, and there at once; it slides only as the page changes after
    // (a cover added). Placed as the page opened, it slid from mid-page down
    // to its place as the head above it settled a frame later (2026-11-13:
    // 391 → 637px over 220 ms; Notion's stands in place).
    starter.style.transition = "none";
    starter.style.visibility = "hidden";
    const opened = performance.now();
    let held = "";
    let sliding: number | undefined;
    let frame = window.requestAnimationFrame(function settle() {
      const now = starter.style.top;
      if (now === held || performance.now() - opened > STARTER_SETTLES_MS) {
        starter.style.removeProperty("visibility");
        sliding = window.setTimeout(() => starter.style.removeProperty("transition"), STARTER_SETTLES_MS);
        return;
      }
      held = now;
      frame = window.requestAnimationFrame(settle);
    });
    // The page's discussion under its title, drawn in the head above the editor (PageHeader).
    const discussion = foot.querySelector<HTMLElement>("[data-page-comments-inline-host]");
    const place = () => {
      const top = surface.getBoundingClientRect().top - foot.getBoundingClientRect().top + foot.scrollTop;
      const push = discussionPush(discussion?.getBoundingClientRect().height ?? 0);
      starter.style.top = `${foot.clientHeight - STARTER_FOOT + (inDesktopTab() ? DESKTOP_TAB_BAR : 0) + push - top}px`;
      starter.dataset.pinned = "true";
    };
    place();
    const observer = new ResizeObserver(place);
    for (const element of [foot, surface, surface.parentElement, discussion]) if (element) observer.observe(element);
    return () => {
      observer.disconnect();
      window.cancelAnimationFrame(frame);
      window.clearTimeout(sliding);
      delete starter.dataset.pinned;
      starter.style.removeProperty("top");
      starter.style.removeProperty("transition");
      starter.style.removeProperty("visibility");
    };
  }, [ref, visible]);
}

/** Notion's empty-page starting points: a database chooser, a new form (not
 * for a guest) and "⋯" (the page as a database in another view, or an
 * import); its AI pills and "템플릿" are left out (seen 2026-10-31). Writing uses the
 * editor's blank line; Escape returns to that line. With a hint it is that
 * line alone, as a database template's empty body (Notion's, seen
 * 2026-10-30). */
export function PageStarter({ actions, adapter, onAddDatabase, onText, hint, visible = true }: {
  actions?: EditorPageStarterActions;
  hint?: string;
  adapter: NativeEditorGraphAdapter;
  placeholderBlockId: string | null;
  onAddDatabase: () => void;
  onText: () => void;
  visible?: boolean;
}) {
  const { t } = useTranslation("editor");
  const toast = useOptionalProductToast();
  const productPages = useProductPages();
  // A guest's row has no form, as Notion's guest's "데이터베이스 · 템플릿 · ⋯" (seen 2026-10-31).
  const guest = productPages?.workspaces?.find((workspace) => workspace.id === productPages.workspaceId)?.guest === true;
  const [pickerOpen, setPickerOpen] = useState(false), [creating, setCreating] = useState<GraphViewType | null>(null);
  const work = useRef<AbortController | null>(null);
  useEffect(() => () => { work.current?.abort(); }, []);
  useEffect(() => { if (!visible) { setPickerOpen(false); work.current?.abort(); } }, [visible]);
  const starterRef = useRef<HTMLDivElement>(null), rowRef = useRef<HTMLDivElement>(null);
  const { toolbarProps } = useNativeToolbar({ "aria-label": t("starter.region"), orientation: "horizontal" }, starterRef);
  usePinnedToScrollerFoot(starterRef, visible && !hint);
  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.defaultPrevented) return;
    if (event.key === "Escape") { event.preventDefault(); event.stopPropagation(); onText(); return; }
    if (event.key === "Home" || event.key === "End") {
      event.preventDefault();
      const buttons = createFocusManager(starterRef);
      if (event.key === "Home") buttons.focusFirst(); else buttons.focusLast();
      return;
    }
    toolbarProps.onKeyDown?.(event);
  }
  // The page shows the database it became; Notion says nothing more.
  async function startView(view: GraphViewType) {
    if (!actions || work.current) return;
    const controller = new AbortController(); work.current = controller; setCreating(view);
    try {
      await actions.onStartDatabase(view, controller.signal);
    } catch (error) {
      // The page put in the trash or locked meanwhile says so (productErrorHeldMeaning.ts).
      if (!controller.signal.aborted) {
        const said = heldRefusalReason(error) || t("couldntCreateDatabase");
        if (toast) toast.notify(said, "error");
        else adapter.moveContext?.onStatus?.(said, "error");
      }
    } finally {
      if (work.current === controller) { work.current = null; setCreating(null); }
    }
  }
  const openImport = productPages?.openImport;
  const busy = creating !== null;
  // The pills before "⋯"; those a narrow row has no room for go into its menu (pageStarterFold.ts).
  const pills: StarterPill[] = [
    { id: "database", label: t("starter.database"), icon: <TableIcon size="regular" aria-hidden="true" />,
      disabled: busy, onPress: () => actions ? setPickerOpen(true) : onAddDatabase() },
    ...(actions && !guest ? [{ id: "form", label: creating === "form" ? t("starter.creating") : t("starter.form"),
      icon: <DocPlainTextIcon size="regular" aria-hidden="true" />, disabled: busy, onPress: () => void startView("form") }] : []),
  ];
  const shown = pills.length - useStarterPillsFolded(rowRef, visible && !hint && Boolean(actions), pills.length);
  const button = (pill: StarterPill, folded: boolean) => <button key={pill.id} type="button"
    className={styles.pageStarterButton} data-page-starter-action data-page-starter-pill
    data-page-starter-folded={folded || undefined} aria-hidden={folded || undefined} tabIndex={folded ? -1 : undefined}
    disabled={pill.disabled} onClick={pill.onPress}>
    <span className={styles.pageStarterIcon}>{pill.icon}</span><span className={styles.pageStarterText}>{pill.label}</span>
  </button>;
  if (hint) {
    return visible ? <div className={styles.pageStarterHint} contentEditable={false}>
      <button type="button" data-page-starter-hint onClick={onText}>{hint}</button>
    </div> : null;
  }
  return <>
    {visible ? <div {...toolbarProps} ref={starterRef} className={styles.pageStarter} contentEditable={false} onKeyDown={onKeyDown}>
      <div className={styles.pageStarterLabel}>{t("starter.getStarted")}</div>
      <div ref={rowRef} className={styles.pageStarterPrimary} role="group" aria-label={t("starter.actions")}>
        {pills.map((pill, index) => button(pill, index >= shown))}
        {actions ? <PageStarterMore disabled={busy} folded={pills.slice(shown)} onView={(view) => void startView(view)}
          onImport={openImport ? () => openImport({ pageId: adapter.pageId,
            title: productPages?.pages.find((page) => page.id === adapter.pageId)?.title ?? "" }) : undefined} /> : null}
      </div>
    </div> : null}
    {pickerOpen && actions && visible ? <PageDatabaseStartPicker actions={actions} pageId={adapter.pageId} onClose={() => setPickerOpen(false)} /> : null}
  </>;
}
