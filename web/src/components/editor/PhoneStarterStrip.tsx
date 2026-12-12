import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { GraphViewType } from "@/contentGraph";
import { DotsHorizontal, ImportIcon, KeyboardIcon } from "@/icons/leafen";
import { softKeyboardShown } from "@/lib/softKeyboard";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow } from "../shell/PhoneSheet";
import { ViewTypeIcon } from "@/components/database/databaseViewShared";
import { phoneTitleToolsBeside } from "./phoneTitleTools";
import type { StarterPill } from "./PageStarterMore";
import styles from "./PhoneStarterStrip.module.css";

const VIEWS = ["table", "board", "list", "timeline", "calendar", "gallery"] as const satisfies readonly GraphViewType[];
const STRIP_HEIGHT = 44;

/**
 * An empty page's starting points on a phone: while its title has the caret
 * and the keyboard is up, a strip on the keyboard, the screen's width — the
 * starter's pills (PageStarter) as round chips from 10 in, "··· 더 보기"
 * after them, and the keyboard's cell at the end, which puts the keyboard
 * away and the strip with it. "더 보기" lists the page as a database in each
 * view, then an import, in a sheet. Nothing is drawn in the page itself.
 */
export function PhoneStarterStrip({ pills, busy, onView, onImport }: {
  pills: readonly StarterPill[];
  busy: boolean;
  onView(view: GraphViewType): void;
  onImport?: () => void;
}) {
  const { t } = useTranslation(["editor", "databaseView"]);
  const anchor = useRef<HTMLSpanElement>(null);
  const [top, setTop] = useState<number | null>(null);
  const [more, setMore] = useState(false);
  useEffect(() => {
    let frame = 0;
    const place = () => {
      frame = 0;
      const title = anchor.current ? phoneTitleToolsBeside(anchor.current) : null;
      const viewport = window.visualViewport;
      const shown = Boolean(title && !title.name && !title.value && title.editor.isFocused && softKeyboardShown());
      setTop(shown ? (viewport?.offsetTop ?? 0) + (viewport?.height ?? window.innerHeight) - STRIP_HEIGHT : null);
    };
    const schedule = () => { if (!frame) frame = window.requestAnimationFrame(place); };
    place();
    document.addEventListener("focusin", schedule);
    document.addEventListener("focusout", schedule);
    window.visualViewport?.addEventListener("resize", schedule);
    window.visualViewport?.addEventListener("scroll", schedule);
    return () => {
      if (frame) window.cancelAnimationFrame(frame);
      document.removeEventListener("focusin", schedule);
      document.removeEventListener("focusout", schedule);
      window.visualViewport?.removeEventListener("resize", schedule);
      window.visualViewport?.removeEventListener("scroll", schedule);
    };
  }, []);
  // A chip pressed keeps the title's caret, so the keyboard stays as its list or sheet opens.
  const keep = (event: { preventDefault(): void }) => event.preventDefault();
  const choose = (action: () => void) => { setMore(false); action(); };
  return <>
    <span ref={anchor} hidden data-phone-starter-anchor />
    {top !== null ? createPortal(
      <div className={styles.strip} style={{ top }} role="toolbar" aria-label={t("editor:starter.actions")} data-phone-starter-strip>
        <div className={styles.chips}>
          {pills.map((pill) => (
            <button key={pill.id} type="button" className={styles.chip} disabled={pill.disabled} onPointerDown={keep}
              onClick={pill.onPress} data-page-starter-action data-page-starter-pill>
              <span className={styles.icon} aria-hidden="true">{pill.icon}</span>{pill.label}
            </button>
          ))}
          <button type="button" className={styles.chip} disabled={busy} onPointerDown={keep} onClick={() => setMore(true)}
            data-page-starter-action data-phone-starter-more>
            <span className={styles.icon} aria-hidden="true"><DotsHorizontal size="regular" /></span>{t("editor:starter.more")}
          </button>
        </div>
        <button type="button" className={styles.keyboard} aria-label={t("editor:phoneToolbar.keyboard")}
          onClick={() => { if (document.activeElement instanceof HTMLElement) document.activeElement.blur(); }}>
          <KeyboardIcon size="large" aria-hidden="true" />
        </button>
      </div>, document.body) : null}
    {more ? (
      <PhoneSheet size="half" title={t("editor:starter.moreOptions")} onClose={() => setMore(false)} data={{ "data-phone-starter-more-sheet": "" }}>
        <PhoneSheetGroup>
          {VIEWS.map((view) => <PhoneSheetRow key={view} more={false} icon={<ViewTypeIcon type={view} size="regular" />}
            label={t(`databaseView:viewTypes.${view}`)} onPress={() => choose(() => onView(view))} data={{ "data-page-starter-view": view }} />)}
          {onImport ? <PhoneSheetRow more={false} icon={<ImportIcon size="regular" />} label={t("editor:starter.import")}
            onPress={() => choose(onImport)} data={{ "data-page-starter-import": "" }} /> : null}
        </PhoneSheetGroup>
      </PhoneSheet>
    ) : null}
  </>;
}
