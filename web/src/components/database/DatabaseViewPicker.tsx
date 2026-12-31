import type { MouseEvent as ReactMouseEvent } from "react";
import type { GraphView } from "@/contentGraph";
import { ChevronDown } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import { ViewTabGlyph } from "./databaseViewShared";
import type { NamedViewSource } from "./databaseDataSourcesContext";
import styles from "./databaseSheet";
import { useViewTabTip } from "./ViewTabTip";

/**
 * The tabs folded into the current view's pill, "⌄" after its name, which opens the list of all the views
 * (DatabaseViewTabs). On a desktop it is the view's tab: at most a tab's width, its name cut with "…" (CSS), and the
 * tab's dark tip under it naming the view whole while the pointer rests on it or the keys reach it. A touch screen's
 * picker brings no tip, as its tabs don't; a wiki's, its views' only picker beside its Home, keeps none it wasn't
 * seen with.
 */
export function DatabaseViewPicker({ view, source, name, phone, wiki, open, onOpen }: {
  view: GraphView;
  /** The source it shows, which its tip names over it (viewTabSource); needless where it brings no tip. */
  source?: NamedViewSource | null;
  /** The name it shows: a view being made shows "새 보기", the Sprint board's current sprint its sprint's. */
  name: string;
  phone: boolean;
  wiki: boolean;
  open: boolean;
  onOpen(event: ReactMouseEvent<HTMLButtonElement>): void;
}) {
  const tip = useViewTabTip(view, source ?? null);
  const tipped = !phone && !wiki;
  return (
    <div className={styles.viewTabWrap} data-view-overflow-wrap data-active="true" data-phone={phone ? "true" : undefined}>
      <button type="button" className={`${styles.viewTab} ${styles.viewOverflowButton}`} data-view-picker aria-haspopup="menu"
        data-phone={phone ? "true" : undefined} data-wiki-view-menu-trigger={wiki ? "" : undefined} aria-expanded={open}
        {...(tipped ? tip.handlers : {})} data-own-tip={tipped ? "" : undefined} onClick={onOpen}>
        <ViewTabGlyph view={view} className={styles.viewGlyph} /><span {...ownWords()}>{name}</span><ChevronDown size="small" />
      </button>
      {tipped ? tip.tip : null}
    </div>
  );
}
