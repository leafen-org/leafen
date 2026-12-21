import { useMemo, useState, type CSSProperties, type KeyboardEvent, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Search } from "@/icons/leafen/searchIcon";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { ownWords } from "@/lib/textDirection";
import { tabsByApp } from "@/lib/windowTabs/find";
import { isStartTab, type WindowTabs } from "@/lib/windowTabs/tabs";
import { TabIcon } from "./TabIcon";
import css from "./TabMenus.module.css";

export type AllTabsProps = { tabs: WindowTabs; onShow(id: string): void; onClose(): void };

/** Every open tab, an app's together, found by name: the arrows step, Enter shows. The app's window shows it in a small window of its own. */
export function AllTabsList({ tabs, onShow, onClose, list: ref, input, style, whole }: AllTabsProps & {
  list: RefObject<HTMLDivElement | null>;
  input: RefObject<HTMLInputElement | null>;
  style?: CSSProperties;
  /** It is its window's whole page, whose frame is the window's. */
  whole?: boolean;
}) {
  const { t } = useTranslation("windowTabs");
  const [words, setWords] = useState("");
  const newTab = t("newTab");
  const found = useMemo(() => tabsByApp(tabs.tabs, words, newTab), [tabs.tabs, words, newTab]);
  const [picked, setPicked] = useState(tabs.shown);
  const now = found.some((tab) => tab.id === picked) ? picked : found[0]?.id;
  const show = (id: string) => {
    onClose();
    onShow(id);
  };
  const key = (event: KeyboardEvent) => {
    if (imeComposing(event)) return;
    const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (by && found.length) {
      event.preventDefault();
      const next = found[(found.findIndex((tab) => tab.id === now) + by + found.length) % found.length];
      setPicked(next.id);
      ref.current?.querySelector(`[data-tab-line="${CSS.escape(next.id)}"]`)?.scrollIntoView({ block: "nearest" });
    } else if (now && fieldEnter(event)) {
      show(now);
    }
  };
  return (
    <div ref={ref} className={css.all} data-whole={whole || undefined} role="dialog" aria-label={t("allTabs")} style={style} onKeyDown={key}>
      <label className={css.find}>
        <Search aria-hidden="true" />
        <input ref={input} value={words} placeholder={t("find")} aria-label={t("find")} onChange={(event) => setWords(event.target.value)} />
      </label>
      <div className={css.list} role="listbox" aria-label={t("allTabs")}>
        {found.map((tab, index) => (
          <button key={tab.id} type="button" role="option" aria-selected={tab.id === now} tabIndex={-1} className={css.tabLine} data-tab-line={tab.id}
            data-first={index > 0 && found[index - 1].icon !== tab.icon ? true : undefined} data-resting={tab.resting || undefined}
            onPointerMove={() => setPicked(tab.id)} onClick={() => show(tab.id)}>
            {tab.icon ? <TabIcon src={tab.icon} /> : <span className={css.noIcon} />}
            <span className={css.tabName} {...ownWords()}>{(isStartTab(tab) ? "" : tab.name) || newTab}</span>
            {tab.state.unread ? <span className={css.count}>{tab.state.unread}</span> : null}
          </button>
        ))}
        {found.length ? null : <p className={css.none}>{t("noneFound")}</p>}
      </div>
    </div>
  );
}
