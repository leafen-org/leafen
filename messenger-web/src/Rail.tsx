// The frame's top bar (history, search, help) and its tab rail (the
// workspace, Home, DMs, Activity, Files, To-dos, More), as Slack's.
import { useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";

import type { Person } from "./Frame";
import { ProfileMenu } from "./ProfileMenu";
import { FocusMenu } from "./FocusMenu";
import type { HuddlePlaces } from "./huddle/HuddlesTop";
import * as I from "./icons";
import { useMyPref } from "./myPrefs";
import { railOrder, type RailTab } from "./railTabs";
import { broadcast, useLive } from "./liveBus";
import { useNarrow } from "./phone";
import { NewMenu, RecentMenu, WorkspaceMark } from "./RailMenus";
import { useRailPeek, type Peek } from "./RailPeek";
import { MoreTabs, TabMenu } from "./RailTabMenus";
import { IconButton } from "./ui";
import { SimpleNav, SimpleTop } from "./SimpleLayout";
import { ThemeDrawn } from "./Themes";
import type { Words } from "./words";

export function TopBar({ t, workspace, org, onSearch, searching, onEndSearch, simple }: {
  // The organization the search goes through (orgShown), where it is shown.
  t: Words; workspace: string; org?: string; onSearch?: () => void; searching?: string; onEndSearch?: () => void;
  // In the simplified layout, what its bar holds beside the search.
  simple?: { language: string; me: Person | null; sidebar: HuddlePlaces };
}) {
  const search = (
    <span className="m-search-holder">
      <button type="button" className={`m-search${searching ? " m-searching" : ""}`} aria-label={t("searchIn", { workspace: org ?? workspace })} onClick={onSearch}>
        <I.Search size={15} />
        <span>{searching ? t("searchingFor", { query: searching }) : t("searchIn", { workspace: org ?? workspace })}</span>
      </button>
      {searching && (
        <button type="button" className="m-search-end" aria-label={t("endSearch")} onClick={onEndSearch}>
          <I.Close size={14} />
        </button>
      )}
    </span>
  );
  if (simple) return <SimpleTop t={t} search={search} {...simple} />;
  return (
    <header className="m-top">
      <div className="m-top-history">
        <IconButton label={t("back")} onClick={() => window.history.back()}><I.ArrowLeft size={18} /></IconButton>
        <IconButton label={t("forward")} onClick={() => window.history.forward()}><I.ArrowRight size={18} /></IconButton>
        <RecentMenu t={t} />
      </div>
      {search}
      <div className="m-top-end">
        <ThemeDrawn />
        <IconButton label={t("help")} onClick={() => broadcast({ type: "open_shortcuts" })}><I.Help size={18} /></IconButton>
      </div>
    </header>
  );
}

// How tall a tab is, and what stands over and under the tabs.
const TAB = 68;
const AROUND = 58 + 164;

/** How many tabs the rail's height has room for, as Slack's: in a low
 * window the last of them fold into More. */
function useFits(count: number) {
  const rail = useRef<HTMLElement>(null);
  const [height, setHeight] = useState(Infinity);
  useLayoutEffect(() => {
    const box = rail.current?.parentElement;
    if (!box) return;
    // The window's height, not the rail's own: one too tall would hold itself so.
    const set = () => setHeight(window.innerHeight - rail.current!.getBoundingClientRect().top - window.scrollY);
    set();
    const sized = new ResizeObserver(set);
    sized.observe(box);
    window.addEventListener("resize", set);
    return () => {
      sized.disconnect();
      window.removeEventListener("resize", set);
    };
  }, []);
  const phone = useNarrow();
  const room = Math.floor((height - AROUND) / TAB);
  // Along a phone's bottom there is room for four and More.
  if (phone) return { rail, fits: Math.min(count, 4) };
  return { rail, fits: room >= count ? count : Math.max(1, room - 1) };
}

export type { RailTab } from "./railTabs";

export function Rail(props: {
  t: Words;
  language: string;
  workspace: string;
  me: Person | null;
  // Where a huddle may begin ("+").
  sidebar: HuddlePlaces;
  onHome: () => void;
  onTodos?: () => void;
  onDms?: () => void;
  onActivity?: () => void;
  onFiles?: () => void;
  onTools?: () => void;
  // None while a search's results are shown.
  on: RailTab | "search";
  // The unread activity and the due to-dos, as Slack's badges count them;
  // whether something waits unread in the sidebar (Home's dot).
  badges?: { activity?: number; todos?: number };
  homeDot?: boolean;
  // What a tab holds, over it while the pointer rests there.
  peek?: Peek;
  // In the simplified layout, where the reader is (SimpleLayout.tsx).
  simple?: Pick<Parameters<typeof SimpleNav>[0], "inside" | "place" | "thread" | "onCloseThread">;
}) {
  const { t, workspace, me } = props;
  // 환경설정 › 홈 "읽지 않은 활동이 있는 경우 Home 아이콘에 점" (on as it comes).
  const dotKept = useMyPref("home_dot");
  const homeDot = props.homeDot && dotKept !== "false";
  const every: Record<RailTab, [string, ReactNode, boolean, (() => void) | undefined, number?]> = {
    home: [t("home"), <I.Home filled={props.on === "home"} />, props.on === "home", props.onHome, homeDot && props.on !== "home" ? -1 : undefined],
    dms: [t("dms"), <I.Bubbles filled={props.on === "dms"} />, props.on === "dms", props.onDms],
    activity: [t("activity"), <I.Bell filled={props.on === "activity"} />, props.on === "activity", props.onActivity, props.badges?.activity],
    files: [t("files"), <I.Files filled={props.on === "files"} />, props.on === "files", props.onFiles],
    todos: [t("todos"), <I.CheckCircle filled={props.on === "todos"} />, props.on === "todos", props.onTodos, props.badges?.todos],
    tools: [t("agentsAndTools"), <I.Robot filled={props.on === "tools"} />, props.on === "tools", props.onTools],
  };
  // The tabs the reader shows, in their order (환경설정 › 탐색), and icons alone.
  const shown = railOrder(useMyPref("nav_tabs"));
  const iconsOnly = useMyPref("nav_icons_only") === "true";
  const { rail, fits } = useFits(shown.length);
  // More's menu, at its button; and a tab's own, at the pointer ("more" for More's).
  const [more, setMore] = useState<DOMRect | null>(null);
  const [menu, setMenu] = useState<{ x: number; y: number; tab?: RailTab } | null>(null);
  const moreButton = useRef<HTMLButtonElement>(null);
  const peek = useRailPeek({ t, on: props.on, peek: props.peek });
  const asked = (tab?: RailTab) => (event: MouseEvent) => (event.preventDefault(), peek.close(), setMenu({ x: event.clientX, y: event.clientY, tab }));
  const folded = shown.slice(fits).map((tab) => [tab, ...every[tab]] as const);
  const foldedOn = folded.some(([, , , selected]) => selected);
  // More counts what its tabs count, as Slack's badge does (a dot when they only wait).
  const foldedCount = folded.reduce((sum, [, , , , , badge]) => sum + Math.max(0, badge ?? 0), 0);
  const foldedWaits = folded.some(([, , , , , badge]) => badge);
  const openMore = () => folded.length > 0 && setMore(moreButton.current!.getBoundingClientRect());
  // ⌃1 the first tab, ⌃2 the next…, ⌃0 More (useShortcuts.ts).
  useLive((event) => {
    if (event.type === "rail_key") event.at === 0 ? openMore() : every[shown[Number(event.at) - 1]]?.[3]?.();
  });
  if (props.simple) {
    const tabs = shown.map((tab) => [tab, ...every[tab]] as const).map(([tab, label, icon, on, run, count]) => ({ tab, label, icon, on, run, count }));
    return <SimpleNav t={t} workspace={workspace} tabs={tabs} {...props.simple} />;
  }
  return (
    <nav className={`m-rail${iconsOnly ? " m-rail-icons-only" : ""}`} role="tablist" aria-orientation="vertical" ref={rail}>
      <WorkspaceMark t={t} workspace={workspace} />
      {shown.slice(0, fits).map((tab) => [tab, ...every[tab]] as const).map(([tab, label, icon, selected, onClick, badge]) => (
        <button key={tab} type="button" role="tab" aria-selected={selected} className="m-rail-tab" onClick={() => (peek.close(), onClick?.())} onContextMenu={asked(tab)} {...peek.hover(tab)}>
          <span className="m-rail-tab-icon">
            {icon}
            {badge ? <span className={iconsOnly || badge < 0 ? "m-rail-badge m-rail-dot" : "m-rail-badge"}>{iconsOnly || badge < 0 ? "" : badge > 99 ? "99+" : badge}</span> : null}
          </span>
          <span className="m-rail-label">{label}</span>
        </button>
      ))}
      {folded.length > 0 && (
        <span className="m-menu-holder">
          <button type="button" ref={moreButton} className="m-rail-tab" aria-haspopup="menu" aria-expanded={Boolean(more)} aria-selected={foldedOn} role="tab" onClick={openMore} onContextMenu={asked()}>
            <span className="m-rail-tab-icon">
              <I.Dots />
              {foldedWaits && (iconsOnly || foldedCount === 0
                ? <span className="m-rail-badge m-rail-dot" aria-hidden="true" />
                : <span className="m-rail-badge">{foldedCount > 99 ? "99+" : foldedCount}</span>)}
            </span>
            <span>{t("more")}</span>
          </button>
          {more && (
            <MoreTabs t={t} at={more} onClose={() => setMore(null)}
              tabs={folded.map(([tab, label, icon, on, run, count]) => ({ tab, label, icon, on, run, count, place: shown.indexOf(tab) + 1 }))} />
          )}
        </span>
      )}
      {peek.window}
      {menu && <TabMenu t={t} at={menu} tab={menu.tab} shown={shown} iconsOnly={iconsOnly} onClose={() => setMenu(null)} />}
      <div className="m-rail-end">
        <NewMenu t={t} sidebar={props.sidebar} me={me?.id ?? ""} />
        <FocusMenu t={t} language={props.language} />
        {me && <ProfileMenu t={t} language={props.language} me={me} />}
      </div>
    </nav>
  );
}
