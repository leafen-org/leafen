import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { AppCatalogBrowse } from "@/appPlatformWire.generated";
import { AppCatalogs } from "@/components/admin/AppCatalogsPanel";
import { isServicePlace } from "@/components/auth/commonSignIn";
import { ReadFailed } from "@/components/ReadFailed";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { saveEnglishAppsShown, useDisplayPreferences } from "@/lib/displayPreferences";
import { fileAccept } from "@/lib/fileAccept";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { whenPageStays } from "@/lib/pageLeaving";
import { narrowScreen } from "@/lib/screenKind";
import type { Session } from "@/types";
import {
  deviceInUse, filtered, filtersChanged, knowsUpdates, MARKET_FILTERS, marketCatalogs, ofKind, onShelf, ordered, type MarketApp, type MarketDevice,
  type MarketFilters, type MarketKind, type MarketPlace, type MarketShelf,
} from "./appMarketModel";
import { inLanguage, mayBeListed, someOnlyInEnglish } from "./appMarketLanguages";
import { BringInOffered } from "@/components/bringIn/BringInHere";
import { looksLikeSharedLink } from "@/components/bringIn/bringInModel";
import { AppMarketShelves } from "./AppMarketShelves";
import { AppMarketUnread, unreadCatalogs } from "./AppMarketUnread";
import { AppMarketAgent } from "./AppMarketAgent";
import { AppMarketDetail } from "./AppMarketDetail";
import { AppMarketFilters } from "./AppMarketFilters";
import { AppMarketMenu } from "./AppMarketMenu";
import { MarketGoing, MarketRow } from "./AppMarketParts";
import { useAppMarketActions } from "./useAppMarketActions";
import { useAppMarketData } from "./useAppMarketData";
import css from "./AppMarket.module.css";
import rows from "./AppMarketRow.module.css";
import languages from "./AppMarketLanguages.module.css";

/** What the market shows under its head: the list, an app's page, the agent's way, or the trusted catalogs. */
type View = { kind: "list" } | { kind: "app"; key: string } | { kind: "agent" } | { kind: "catalogs" };

/**
 * "앱 추가": the server's app market, for its administrator, over the whole
 * window — from the start screen's "앱 추가" and from Server admin › Apps.
 * Its head is the way back, its title, a search, one filter button
 * (AppMarketFilters) and "⋯" (AppMarketMenu). Under it one list of every
 * app on the app platform the server offers or has installed, as an app store lists them —
 * picture, name, one line, a round button that installs or opens it — by
 * name as it opens; pressing an app opens its page (AppMarketDetail). The
 * list keeps to the apps in the person's language, bringing in those in
 * English where it has fewer than five or the person keeps "영어 앱도 보기"
 * on (appMarketLanguages.ts) — the choice beside its count, offered where an
 * app would come in by it. The
 * list always ends with "에이전트에게 만들게 하기", and where nothing matches
 * the search or the filters, that is what shows (AppMarketAgent). A trusted
 * catalog the server couldn't read is named above the list with a way to read
 * it again (AppMarketUnread): "맞는 앱이 없습니다" is said only when every
 * catalog was read, as an app may be on the one that wasn't. Anyone
 * else — who has no way here — reads that the server's administrators
 * install its apps.
 *
 * The same list's page plugins aren't in it: they go into pages, so an
 * organization's settings browse them ("플러그인 추가", `kind`
 * "page-plugin") — the same market with no shelves, no devices and no
 * agent's way, as an agent makes an app on the app platform.
 *
 * In "앱 관리" the apps' market is one of its tabs, "둘러보기" (`frame`
 * "panel"): the same head but for the way back and the title, which the
 * tab's own screen has, and the list in that screen's column, which scrolls.
 */
export function AppMarket({ session, kind = "service-app", frame = "window", back, onClose, open, opensBeside = false, onInstalledApps, words = "" }: {
  session: Session;
  /** The kind it lists: the apps on the app platform, as it opens, or the page plugins. */
  kind?: MarketKind;
  /** Over the whole window, or a part of the screen that holds it. */
  frame?: "window" | "panel";
  /** The words of the way back: where the market was opened from. */
  back: string;
  onClose(): void;
  /** Goes to a place of the server's: an app opened from here; where it shows beside this page, till it is there or didn't go. */
  open(path: string): void | Promise<unknown>;
  /**
   * Whether `open` shows an app beside this page — in a tab of the app's window or this computer's browser — rather than
   * in its place: who gave `open` says what came of it.
   */
  opensBeside?: boolean;
  /** The apps installed here, for the server's administrator. */
  onInstalledApps(): void;
  /** The words it opens searched for: what was typed in the start screen's search. */
  words?: string;
}) {
  const { t, i18n } = useTranslation(["serverConsole", "common"]);
  const data = useAppMarketData(session, kind);
  const englishShown = useDisplayPreferences().englishAppsShown;
  // The shelf, apps or games, and the device the list is for: the one in use as the market opens.
  const [shelf, setShelf] = useState<MarketShelf>("apps");
  const [device, setDevice] = useState<MarketDevice>(() => deviceInUse(narrowScreen()));
  const [query, setQuery] = useState(words);
  const [filters, setFilters] = useState<MarketFilters>(MARKET_FILTERS);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [view, setView] = useState<View>({ kind: "list" });
  // What the person asks an agent for in their own words, kept while the market is open; null until they write any.
  const [wish, setWish] = useState<string | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const layerRef = useRef<HTMLDivElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const listTop = useRef(0);
  const cameFrom = useRef("");
  // The app being gone to, whose button says the press was heard till it shows.
  const [going, setGoing] = useState("");
  // An app's page is another document, which takes this one's place once it can be drawn: the market stays as it is till
  // then — closed first, the screen under it showed alone meanwhile, as if the app hadn't opened — and is there again for
  // the person who comes back. An app shown beside it is on its way till it is there, or didn't go. Anything else closes
  // it: a place this page draws itself.
  const go = (path: string, key: string) => {
    if (opensBeside && isServicePlace(path)) {
      setGoing(key);
      void Promise.resolve(open(path)).catch(() => undefined).finally(() => setGoing((now) => (now === key ? "" : now)));
      onClose();
      return;
    }
    if (opensBeside || !isServicePlace(path)) onClose();
    else {
      setGoing(key);
      // Asked to go, it may stay all the same, or be shown again as it was left.
      window.addEventListener("beforeunload", () => setTimeout(() => void whenPageStays().then(() => setGoing(""))), { once: true });
    }
    open(path);
  };
  const actions = useAppMarketActions(session, go, () => fileRef.current?.click(), kind === "page-plugin");

  const plugins = kind === "page-plugin";
  const title = t(plugins ? "apps.market.pluginsTitle" : "apps.market.title");
  const search = t(plugins ? "apps.market.pluginsSearch" : "apps.browse.search");
  const place = useMemo<MarketPlace>(() => (kind === "page-plugin" ? { kind } : { kind, shelf, device }), [device, kind, shelf]);
  const kindApps = useMemo(() => data.apps.filter((app) => ofKind(app, kind)), [data.apps, kind]);
  const shown = useMemo(() => ordered(inLanguage(filtered(kindApps, place, filters, query), i18n.language, englishShown), filters.sort),
    [englishShown, filters, i18n.language, kindApps, place, query]);
  const offersEnglish = useMemo(() => someOnlyInEnglish(kindApps, i18n.language), [i18n.language, kindApps]);
  // The categories of the shelf's apps that may be listed, for its filter: games are a shelf of their own; the page plugins have no shelves.
  const categories = useMemo(() => [...new Set(kindApps.filter((app) => (plugins || onShelf(app, shelf)) && mayBeListed(app, i18n.language))
    .map((app) => app.category).filter(Boolean))].sort(), [i18n.language, kindApps, plugins, shelf]);
  const app = view.kind === "app" ? data.apps.find((each) => each.key === view.key) : undefined;
  const unread = useMemo(() => (data.browse ? unreadCatalogs(data.browse.catalogs).length > 0 : false), [data.browse]);
  const listedAgain = (next: AppCatalogBrowse) => { data.setBrowse(next); announceAppsChanged(); };

  // Escape steps back to the list first, then leaves the market.
  const backToList = () => setView({ kind: "list" });
  const panel = frame === "panel";
  const { zIndex } = useOverlayLayer(!panel, {
    kind: "dialog", ref: layerRef, initialFocus: "first",
    onEscape: () => (view.kind === "list" ? onClose() : backToList()),
  });

  // What scrolls the list: its own body in the window, the screen that holds it in a panel.
  const scroller = () => (panel ? scrollerOf(bodyRef.current) : bodyRef.current);

  // An app's page opens at its top; back on the list, the list is where it was, the app's row holding the focus.
  function openApp(chosen: MarketApp) {
    listTop.current = scroller()?.scrollTop ?? 0;
    cameFrom.current = chosen.key;
    setView({ kind: "app", key: chosen.key });
  }
  useEffect(() => {
    const body = bodyRef.current;
    if (!body) return;
    const scrolls = scroller();
    if (view.kind !== "list") {
      if (scrolls) scrolls.scrollTop = 0;
      body.querySelector<HTMLElement>("[data-market-detail-back], [data-market-view-back]")?.focus();
      return;
    }
    if (scrolls && cameFrom.current) scrolls.scrollTop = listTop.current;
    const row = cameFrom.current ? body.querySelector<HTMLElement>(`[data-market-key="${CSS.escape(cameFrom.current)}"] button`) : null;
    cameFrom.current = "";
    row?.focus({ preventScroll: true });
  }, [view]);

  const viewBack = (
    <button type="button" className={css.backLink} onClick={backToList} data-market-view-back>
      <span aria-hidden="true">←</span> {title}
    </button>
  );

  const body = data.refused ? (
    <p className={css.note} data-market-not-administrator>{t(plugins ? "apps.market.pluginsAdministratorsOnly" : "apps.market.administratorsOnly")}</p>
  ) : !data.browse ? (
    data.error ? <ReadFailed message={data.error} onRetry={() => void data.read()} />
      : <p className={css.note} role="status" data-market-loading>{t("common:appPeople.loading")}</p>
  ) : view.kind === "app" && app ? (
    <AppMarketDetail session={session} app={app} device={device} onBack={backToList} onPress={actions.press} />
  ) : view.kind === "agent" ? (
    <>{viewBack}<AppMarketAgent session={session} words={query} wish={wish} onWish={setWish} /></>
  ) : view.kind === "catalogs" && data.browse ? (
    <>
      {viewBack}
      <h2 className={css.viewTitle}>{t("apps.catalogs.title")}</h2>
      <AppCatalogs session={session} kind={kind} browse={data.browse} onBrowse={listedAgain} />
    </>
  ) : (
    <>
      {shown.length ? (
        <>
          <div className={languages.countRow}>
            <p className={css.count} data-market-count={shown.length}>
              {t(plugins ? "apps.market.countPlugins" : shelf === "games" ? "apps.market.countGames" : "apps.market.count", {
                count: shown.length, device: t(`apps.market.devices.${device}`),
                order: t(filters.sort === "updated" ? "apps.browse.sort.updated" : "apps.market.byName") })}
            </p>
            {offersEnglish ? (
              <label className={languages.englishApps}>
                <input type="checkbox" checked={englishShown} onChange={(event) => saveEnglishAppsShown(session, event.target.checked)}
                  data-market-english-apps />
                {t("apps.market.englishApps")}
              </label>
            ) : null}
          </div>
          <ul className={rows.list} data-market-list>
            {shown.map((each) => <MarketRow key={each.key} app={each} onOpen={openApp} onPress={actions.press} />)}
          </ul>
          {plugins ? null : (
            <button type="button" className={css.listEnd} onClick={() => setView({ kind: "agent" })} data-market-list-end>
              {t("apps.market.listEnd")} <strong>{t("apps.market.agent.title")}</strong>
            </button>
          )}
        </>
      ) : looksLikeSharedLink(query) ? <BringInOffered session={session} words={query} /> : plugins ? (
        unread ? null : <p className={css.note} data-market-none>{query.trim()
          ? t("apps.market.pluginsNoneFor", { words: query.trim() }) : t("apps.market.pluginsNone")}</p>
      ) : (
        // Nothing on the shelf for this device, the search or the filters: the agent's way in its place —
        // with no word that nothing matches while a catalog wasn't read, said above.
        <AppMarketAgent session={session} words={query} wish={wish} onWish={setWish} heading={unread ? undefined : query.trim()
          ? t("apps.market.agent.noneFor", { words: query.trim() }) : t("apps.market.agent.none")} />
      )}
    </>
  );

  const market = (
    <MarketGoing.Provider value={going}>
    <div ref={layerRef} className={panel ? css.panel : css.market} data-app-market={kind}
      {...(panel ? {} : { style: { zIndex }, role: "dialog", "aria-modal": true, "aria-labelledby": "app-market-title" })}>
      <header className={css.head}>
        {panel ? null : (
          <>
            <button type="button" className={css.backLink} onClick={onClose} data-market-close>
              <span aria-hidden="true">←</span> {back}
            </button>
            <h1 id="app-market-title" className={css.title}>{title}</h1>
          </>
        )}
        <label className={css.search}>
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="7" cy="7" r="5" /><path d="M11 11l3.5 3.5" /></svg>
          <input type="search" value={query} placeholder={search} aria-label={search}
            onChange={(event) => { setQuery(event.target.value); if (view.kind !== "list") backToList(); }} data-market-search />
        </label>
        <button type="button" className={`${css.iconButton} ${filtersChanged(filters) ? css.iconButtonOn : ""}`} aria-haspopup="dialog"
          aria-label={t("apps.market.filters.title")} aria-pressed={filtersChanged(filters)} onClick={() => setFiltersOpen(true)} data-market-filter>
          <svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><path d="M2 4h14M5 9h8M7.5 14h3" /></svg>
        </button>
        <AppMarketMenu onAgent={plugins ? undefined : () => setView({ kind: "agent" })} onGitHub={actions.askGitHub} onChooseFile={() => fileRef.current?.click()}
          onInstalled={() => { onClose(); onInstalledApps(); }} onCatalogs={() => setView({ kind: "catalogs" })} />
      </header>
      {view.kind === "list" && data.browse && !plugins ? (
        <AppMarketShelves shelf={shelf} device={device} onDevice={setDevice}
          onShelf={(next) => { setShelf(next); setFilters((current) => ({ ...current, category: "" })); }} />
      ) : null}
      <div ref={bodyRef} className={css.body}>
        <main className={css.main}>
          {data.browse && data.installedUnread && view.kind === "list" ? <ReadFailed message={data.installedUnread} onRetry={() => void data.read()} /> : null}
          {data.browse && view.kind === "list" ? <AppMarketUnread session={session} kind={kind} catalogs={data.browse.catalogs} onBrowse={listedAgain} /> : null}
          {body}
        </main>
      </div>
      {data.browse ? (
        <input ref={fileRef} type="file" accept={fileAccept(".leafenapp,.zip,application/zip")} hidden data-market-file
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = "";
            if (file) void actions.fromFile(file);
          }} />
      ) : null}
      {filtersOpen ? (
        <AppMarketFilters filters={filters} categories={categories} catalogs={marketCatalogs(kindApps)} updates={knowsUpdates(kindApps)}
          onManageCatalogs={() => { setFiltersOpen(false); setView({ kind: "catalogs" }); }}
          onApply={(next) => { setFilters(next); setFiltersOpen(false); backToList(); }} onClose={() => setFiltersOpen(false)} />
      ) : null}
      {actions.dialogs}
    </div>
    </MarketGoing.Provider>
  );
  return panel ? market : createPortal(market, document.body);
}

/** The nearest ancestor that scrolls what is in it. */
function scrollerOf(element: HTMLElement | null): HTMLElement | null {
  for (let at = element?.parentElement ?? null; at; at = at.parentElement) {
    if (/auto|scroll/u.test(getComputedStyle(at).overflowY) && at.scrollHeight > at.clientHeight) return at;
  }
  return null;
}
