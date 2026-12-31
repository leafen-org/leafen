import { useCallback, useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { installedLine } from "@/components/admin/appInstallWords";
import { readServerPlatformApps } from "@/components/admin/platformAppsApi";
import { usePlatformAppInstall } from "@/components/admin/usePlatformAppInstall";
import { forgetLinkAsked, linkAsked, looksLikeSharedLink } from "@/components/bringIn/bringInModel";
import type { BringInAsked } from "@/components/bringIn/BringInFlow";
import { forgetSubmitAsked, submitAsked } from "@/components/take/submitAsked";
import type { ManageAppsPlace } from "@/components/manageApps/ManageApps";
import { useAppRemoval } from "@/components/manageApps/useAppRemoval";
import { useManagedApps } from "@/components/manageApps/useManagedApps";
import { useServiceSwitch } from "@/components/manageApps/useServiceSwitch";
import type { LinkTo } from "@/components/serviceChooser/placeLink";
import { LinkIcon, Plus } from "@/icons/leafen";
import { fieldEnter, fieldEscape, imeComposing } from "@/lib/fieldKeyBoundary";
import { lazyScreen } from "@/lib/lazyScreen";
import { useOptionalProductToast } from "@/lib/productToast";
import { phoneScreen } from "@/lib/screenKind";
import type { StartScreen as KeptStartScreen } from "@/lib/startScreenKept";
import { userErrorText } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { manageAddress } from "../../../../shared-web/src/appManage";
import { mayDoAddress } from "../../../../shared-web/src/appMayDo";
import { openNewTab, openOwnPlaceLater } from "../../../../shared-web/src/ownPlaces";
import { HiddenAppsCell, HiddenAppsWindow } from "./HiddenApps";
import { OfferedServiceCell, offeredHere, offeredPlace, standingOrder } from "./OfferedService";
import { PraiseCard, usePraiseCardShown } from "./PraiseCard";
import { StartBar } from "./StartBar";
import { isSwitchedService, type SwitchedService } from "./ServiceOffDialog";
import { StartCell } from "./StartCell";
import { StartFound, type FoundRow } from "./StartFound";
import { StartGrid, gridStops, pressAt, steppedTo, type StartGridHandle } from "./StartGrid";
import { StartMenu, type StartMenuRow } from "./StartMenu";
import { StartSearch } from "./StartSearch";
import { StartWallpaper } from "./StartWallpaper";
import { arranged, found, movedTo } from "./startArrangement";
import type { StartLink } from "./startLinks";
import { servicePath, type StartPlace } from "./startPlaces";
import type { PlaceMenuAt } from "./usePlacePress";
import { useShownOnceKnown } from "./useShownOnceKnown";
import { useStartArrangement } from "./useStartArrangement";
import { useStartField } from "./useStartField";
import { useStartServer } from "./useStartServer";
import css from "./StartScreen.module.css";

const SubmitWindow = lazyScreen(() => import("@/components/take/SubmitWindow").then((module) => ({ default: module.SubmitWindow })));
const BringInFlow = lazyScreen(() => import("@/components/bringIn/BringInFlow").then((module) => ({ default: module.BringInFlow })));
const ManageAppsWindow = lazyScreen(() => import("@/components/manageApps/ManageApps").then((module) => ({ default: module.ManageAppsWindow })));

/**
 * What a press is doing: "busy" until the place opens, "opened" in the browser from the app's window, "openedApart" there
 * because the window keeps another account of the server.
 */
export type Opening = "" | "busy" | "opened" | "openedApart" | "failed";

/** A way to a place of the server's; it says on `show` what the press is at. */
export type OpenPlace = (path: string, show: (state: Opening) => void) => Promise<boolean>;

type MenuOf = { place: StartPlace; hidden: boolean; cell: HTMLElement; at: PlaceMenuAt; back: HTMLElement | null };

/**
 * The start screen as an app screen: the places in the person's own order as
 * icons across the window, for the server's administrator the services never
 * on there yet, pale, among them (OfferedService.tsx), the apps they hid kept together at
 * the end, and after them, for the administrator, the place that adds an app, and
 * at the end of the first line, for the same, the praise card (PraiseCard.tsx).
 * Pressing one opens it: in a computer's browser in a tab of its own, the
 * start screen staying in its tab (`linkTo`), else right there (`open`). A
 * place's menu — the mouse's right button, a finger held on it — holds what
 * can be done with that place alone: the other ways to open it, hiding it
 * from the person's own screen, and, for the administrator, an app's details
 * and its newer version, and taking it off the server for everyone, which
 * asks first. The server asks again who the person is for each of these; the
 * pages have no turning off. A place pulled goes where it is let go. The
 * order and what is hidden are the person's alone, the same on every device.
 * It is drawn at once as this browser last had it (`first`); on a first visit,
 * once the places and their order are known, so none moves as the rest comes —
 * or a moment on, with those known by then.
 *
 * The search at its foot holds the keys while the screen rests
 * (useStartField.ts): what is typed finds places by their names, the hidden
 * ones too, over the field (StartFound.tsx), the first lit for Enter and the
 * arrows going up and down them, the places staying as they are. With nothing
 * typed the arrows light a place of the grid as they would go to it, Enter
 * opens it, Shift+F10 its menu, and Alt+Shift with an arrow moves it.
 */
export function StartScreen({ session, inApp, places, placesKnown, first, keep, administrator, platform, linkTo, open, openOnWeb, links, linkFailed }: {
  session: Session;
  /** The Mac and Windows app's window, not a browser. */
  inApp: boolean;
  places: readonly StartPlace[];
  /** The server has said which places there are and whether the person administers it, now or last time. */
  placesKnown: boolean;
  /** The order, the hidden places and the newer versions as this browser last had them, which the first picture is drawn with. */
  first: Pick<Partial<KeptStartScreen>, "arrangement" | "updates">;
  keep(part: Pick<Partial<KeptStartScreen>, "arrangement" | "updates">): void;
  administrator: boolean;
  /** Whether the server has the app platform, which installs apps. */
  platform: boolean;
  linkTo: LinkTo;
  /** Opens a place right here: in the browser's tab, in the app's window. */
  open: OpenPlace;
  /** Opens a place in this computer's browser, from the app's window. */
  openOnWeb: OpenPlace;
  /** The account's and the administrator's ways at the end of the foot's line, after "앱 관리"; null until they are known. */
  links: readonly StartLink[] | null;
  /** What a press of one of them couldn't do, "" for nothing. */
  linkFailed: string;
}) {
  const { t } = useTranslation(["desktopLanding", "serverConsole", "bringIn"]);
  const toast = useOptionalProductToast();
  const server = useStartServer(session, inApp);
  const { arrangement, known, kept, change } = useStartArrangement(session, {
    first: first.arrangement, keep: (said) => keep({ arrangement: said }), failed: (failure) => toast?.notify(userErrorText(failure, t("start.saveFailed")), "error"),
  });
  const { shown, hidden } = useMemo(() => arranged(places, arrangement), [arrangement, places]);
  const [words, setWords] = useState("");
  const typing = useStartField();
  const ids = useId();
  // The place the search's keys lit on the grid, by its key (StartCell `lit`); the line lit of what it found, for the words it was lit for.
  const [lit, setLit] = useState<string | null>(null);
  const [litRow, setLitRow] = useState({ words: "", index: 0 });
  const [menu, setMenu] = useState<MenuOf | null>(null);
  // The windows over the screen, each with what it gives the focus back to: the search, where it had it as the window opened.
  const [folder, setFolder] = useState<{ back: HTMLElement | null } | null>(null);
  const [managing, setManaging] = useState<{ place: ManageAppsPlace; back: HTMLElement | null } | null>(null);
  const manage = (place: ManageAppsPlace, back = typing.backTo(null)) => setManaging({ place, back });
  const openFolder = () => setFolder({ back: typing.backTo(null) });
  // What another Leafen shared, brought in by its link: the place for it on the screen, the link typed in the search, or the one the screen's address had.
  const [bringing, setBringing] = useState<{ asked: BringInAsked; back: HTMLElement | null } | null>(() => {
    const link = linkAsked();
    return link ? { asked: { link }, back: null } : null;
  });
  // A link the reviewed list is asked for with, from a service that has no window for it.
  const [submitting, setSubmitting] = useState(submitAsked);
  const bringIn = (asked: BringInAsked = {}) => setBringing({ asked, back: typing.backTo(null) });
  const grid = useRef<StartGridHandle>(null);
  const { openings, show } = useOpenings();

  // What the administrator manages, read once the screen is drawn: the newer versions its foot counts, and what the menus ask of.
  const managed = useManagedApps(session, administrator, true);
  const services = useServiceSwitch(session, managed.takeServices, (service) => opensOn(service));
  const removal = useAppRemoval(session);
  const install = usePlatformAppInstall(session, {
    installed: (_slug, name, version, done) => toast?.notify(t(`serverConsole:${installedLine(done)}`, { name, version }), "success"),
  });
  const updates = useMemo(() => new Map(managed.managed.updates.map(({ app, entry }) => [app.slug, entry])), [managed.managed.updates]);
  // Till they are read, the apps a newer version waited for when this browser last drew the screen.
  const updatesRead = managed.platform !== null && managed.catalogRead;
  const newer = useMemo(() => new Set(!administrator ? [] : updatesRead ? updates.keys() : first.updates ?? []), [administrator, first.updates, updates, updatesRead]);
  const told = useRef(keep);
  told.current = keep;
  useEffect(() => { if (administrator && updatesRead) told.current({ updates: [...updates.keys()] }); }, [administrator, updates, updatesRead]);
  const drawn = useShownOnceKnown(placesKnown && known);
  // The services never on here, drawn with the places for the administrator, each a place of its own for its menu.
  const offered = useMemo(() => (administrator ? offeredHere(arrangement.offered).filter(({ id }) => !places.some((place) => place.id === id))
    .map((service) => ({ service, place: offeredPlace(service) })) : []), [administrator, arrangement.offered, places]);
  const offeredPlaces = useMemo(() => offered.map(({ place }) => place), [offered]);
  const standing = useMemo(() => standingOrder(shown, offered), [offered, shown]);
  const matching = useMemo(() => (words.trim() ? found([...shown, ...offeredPlaces, ...hidden], words) : null), [hidden, offeredPlaces, shown, words]);
  const praise = usePraiseCardShown(administrator);

  // "앱 관리" over this screen covers the places' lines: what came of a place opened from it is said where its own news is.
  const sayOpened = (state: Opening) => {
    if (state === "failed") toast?.notify(t(inApp ? "openAppFailed" : "openFailed"), "error");
    else if (inApp && state === "opened") toast?.notify(t("opened"));
    else if (inApp && state === "openedApart") toast?.notify(t("openedApart"));
  };
  const openHere = (place: StartPlace) => {
    if (place.building) show(place.id, "opened");
    else void open(place.path, (state) => show(place.id, state));
  };
  const openAsPressed = (place: StartPlace) => {
    if (!place.building && linkTo(place.path)) openNewTab(place.path);
    else openHere(place);
  };
  // Turned on, a service never on here opens as its icon would: in a tab of its own, opened by the press itself, as a
  // browser stops one opened once the service is there; here on a phone and in the app's window.
  const opensOn = (service: SwitchedService) => {
    const path = servicePath(service);
    if (!linkTo(path)) return { to: () => void open(path, (state) => show(service, state)), no: () => undefined };
    const tab = openOwnPlaceLater();
    return { to: () => tab.to(path), no: tab.no };
  };
  // Pressed, one never on here says what it is and is turned on there.
  const askOn = (id: string) => {
    const one = offered.find(({ place }) => place.id === id);
    if (one) services.askOn(one.service.id, Boolean(one.service.needs));
  };
  const askOff = useCallback(async (place: StartPlace) => {
    // The services as they are now: how many people the server has, what else goes, whether its settings set them.
    const list = managed.list ?? await api.administratorServices(session).catch((failure: unknown) => {
      toast?.notify(userErrorText(failure, t("serverConsole:services.readFailed")), "error");
      return null;
    });
    const service = list?.items.find((each) => each.id === place.id);
    if (!list || !service) return;
    if (list.setByEnvironment) toast?.notify(t("serverConsole:services.switch.locked"), "default");
    else services.askOff(service, list);
  }, [managed.list, services, session, t, toast]);
  const askRemoval = useCallback(async (place: StartPlace) => {
    const overview = managed.platform ?? await readServerPlatformApps(session).catch((failure: unknown) => {
      toast?.notify(userErrorText(failure, t("serverConsole:apps.platform.readFailed")), "error");
      return null;
    });
    const app = overview?.apps.find((each) => each.slug === place.app);
    if (app) removal.ask(app, managed.list?.accounts ?? null);
  }, [managed.list, managed.platform, removal, session, t, toast]);

  const rowsOf = ({ place, hidden: away, back }: MenuOf): StartMenuRow[] => {
    if (offeredPlaces.includes(place)) return [{ key: "on", label: t("start.turnOn"), run: () => askOn(place.id) }];
    const opens: StartMenuRow[] = place.building ? [] : [
      { key: "open", label: t("start.open"), run: () => openHere(place) },
      ...(inApp ? [{ key: "web", label: t("start.openOnWeb"), run: () => void openOnWeb(place.path, (state) => show(place.id, state)) }]
        // A phone's browser keeps a tab beside out of sight.
        : phoneScreen() ? [] : [{ key: "tab", label: t("start.openNewTab"), run: () => openNewTab(place.path) }]),
    ];
    if (away) return [...opens, { key: "show", label: t("start.show"), run: () => change({ show: [place.id] }) }];
    const update = administrator && place.app ? updates.get(place.app) : undefined;
    return [
      ...opens,
      // An app's screen has the whole tab: what it may do as this person is set here, over its page, as a phone sets an app's from its icon.
      ...(place.app && !place.building ? [{ key: "mayDo", label: t("start.mayDo"), run: () => openAsPressed({ ...place, path: mayDoAddress(place.path) }) }] : []),
      // Whoever was given an app to manage does it over its page too, an administrator or not.
      ...(place.app && place.manages ? [{ key: "manage", label: t("start.manageApp"), run: () => openAsPressed({ ...place, path: manageAddress(place.path) }) }] : []),
      ...(administrator && place.app ? [{ key: "about", label: t("start.about"), apart: true, run: () => manage({ tab: "installed", app: place.app }, back) }] : []),
      ...(update ? [{ key: "update", label: t("start.update"), run: () => install.fromCatalog(update) }] : []),
      ...(kept ? [{ key: "hide", label: t("start.hide"), apart: !(administrator && place.app), run: () => change({ hide: [place.id] }) }] : []),
      ...(administrator && place.app ? [{ key: "remove", label: t("start.removeApp"), apart: true, danger: true, run: () => void askRemoval(place) }] : []),
      ...(administrator && isSwitchedService(place.id) && !place.building && !managed.list?.setByEnvironment
        ? [{ key: "off", label: t("start.turnOff"), apart: true, danger: true, run: () => void askOff(place) }] : []),
    ];
  };

  const draw = (place: StartPlace, help?: string, away = false) => {
    const opening = openings[place.id] ?? "";
    const line = place.building ? (opening ? place.building.line : "") : opening === "failed" ? t(inApp ? "openAppFailed" : "openFailed")
      : inApp && opening === "busy" ? t("opening") : inApp && opening === "opened" ? t("opened") : inApp && opening === "openedApart" ? t("openedApart") : "";
    return (
      <StartCell key={place.id} id={place.id} name={place.name} icon={place.icon} about={place.about}
        unread={away ? 0 : arrangement.unread[place.id]} asks={place.id === "drive"} updates={!away && Boolean(place.app && newer.has(place.app))}
        building={place.building?.badge} line={line} failed={opening === "failed"} busy={opening === "busy"} chosen={menu?.place.id === place.id}
        link={place.building ? null : linkTo(place.path)} onPress={() => openHere(place)} order={away ? undefined : standing.get(place.id)} describedBy={help} lit={away ? undefined : litOf(place.id)}
        attributes={{ "data-desktop-landing-card": place.id, "data-desktop-landing-opening": opening || undefined, "data-desktop-landing-building": place.building ? true : undefined }} />
    );
  };
  // What the search's keys light a cell of the grid by; drawn lit while the search has the focus and nothing typed.
  const litOf = (key: string) => ({ key, id: `${ids}-place-${key}`, now: typing.held && !words && lit === key });

  const openMenu = (place: StartPlace, cell: HTMLElement, at: PlaceMenuAt, away: boolean) =>
    setMenu({ place, cell, at, hidden: away, back: typing.backTo(cell.querySelector<HTMLElement>("[data-start-press]")) });
  const order = arrangement.order.length ? arrangement.order : places.map(({ id }) => id);
  const move = (id: string, to: number, back = false) => {
    const whole = [...order, ...places.map((place) => place.id).filter((each) => !order.includes(each))];
    change({ order: movedTo(whole, shown.map((place) => place.id), id, to), ...(back ? { show: [id] } : {}) });
  };
  // The last hidden app back on the screen, its window has nothing to show.
  useEffect(() => { if (!hidden.length) setFolder(null); }, [hidden.length]);

  // At the end of the foot's line, all of them at once: one that came later would move the others.
  const ways: readonly StartLink[] = !links ? NO_LINKS : !administrator ? links : [{
    key: "manage", label: t("start.manage"), count: newer.size ? t("start.updates", { count: newer.size }) : undefined, waits: newer.size ? t("start.updateWaits") : undefined,
    run: () => manage({ tab: newer.size ? "updates" : "installed" }), attributes: { "data-start-manage": newer.size },
  }, ...links];

  // What the search found, and after it, for the administrator who installs apps, the way to look for the words in the app store.
  const link = matching && looksLikeSharedLink(words) ? words.trim() : "";
  const store = administrator && platform && matching && !link ? words.trim() : "";
  const rows: FoundRow[] = !matching ? [] : [
    ...(link ? [{ key: "bring-in", label: t("bringIn:entry"), icon: <span className={css.add}><LinkIcon size="empty" /></span>, run: () => { setWords(""); bringIn({ link, look: true }); } }] : []),
    ...matching.map((place) => ({ key: place.id, label: place.name, icon: place.icon, run: () => { setWords(""); if (offeredPlaces.includes(place)) askOn(place.id); else openAsPressed(place); } })),
    ...(store ? [{ key: "store", label: t("start.searchStore", { words: store }), icon: <span className={css.add}><Plus size="empty" /></span>, apart: true,
      run: () => manage({ tab: "browse", words: store }) }] : []),
  ];
  // The first place found is lit, and where none is, nothing: Enter doesn't go on to the app store by itself.
  const litIndex = litRow.words === words ? litRow.index : matching?.length || link ? 0 : -1;
  const lightRow = (index: number) => {
    setLitRow({ words, index });
    document.getElementById(`${ids}-found-${index}`)?.scrollIntoView({ block: "nearest" });
  };
  const keys = (event: KeyboardEvent<HTMLInputElement>) => {
    if (imeComposing(event)) return;
    if (words) {
      if (fieldEscape(event)) {
        event.preventDefault();
        setWords("");
      } else if (fieldEnter(event)) {
        event.preventDefault();
        rows[litIndex]?.run();
      } else if ((event.key === "ArrowDown" || event.key === "ArrowUp") && rows.length && !event.altKey && !event.shiftKey) {
        event.preventDefault();
        lightRow(event.key === "ArrowDown" ? Math.min(rows.length - 1, litIndex + 1) : Math.max(0, litIndex - 1));
      }
      return;
    }
    const element = grid.current?.element();
    if (!element) return;
    const cells = gridStops(element);
    const from = cells.find((cell) => cell.dataset.startKey === lit) ?? null;
    const place = from && [...shown, ...offeredPlaces].find((each) => each.id === from.dataset.startPlace);
    if (fieldEnter(event)) {
      if (!from) return;
      event.preventDefault();
      pressAt(from)?.click();
    } else if ((event.key === "F10" && event.shiftKey) || event.key === "ContextMenu") {
      if (!from || !place) return;
      event.preventDefault();
      openMenu(place, from, null, false);
    } else if (fieldEscape(event) && lit) {
      event.preventDefault();
      setLit(null);
    } else if (STEPS.has(event.key) && !event.ctrlKey && !event.metaKey && event.altKey === event.shiftKey) {
      const next = from ? steppedTo(element, from, event.key, !event.altKey) : (event.key === "End" ? cells.at(-1) : cells[0]) ?? null;
      if (!next) return;
      event.preventDefault();
      if (event.altKey) {
        if (place && from) grid.current?.move(place.id, shown.findIndex((each) => each.id === next.dataset.startPlace));
      } else setLit(next.dataset.startKey ?? null);
      (event.altKey ? from : next)?.scrollIntoView({ block: "nearest" });
    }
  };

  return (
    <>
      <div className={css.room} {...typing.roomProps}>
        <StartSearch field={typing.field} words={words} onWords={setWords} onKeys={keys} awake={typing.awake} fieldProps={typing.fieldProps}
          lit={matching ? (litIndex >= 0 && rows.length ? `${ids}-found-${litIndex}` : "") : typing.held && lit ? `${ids}-place-${lit}` : ""}
          list={matching ? `${ids}-found` : ""}
          found={matching ? (
            <StartFound id={`${ids}-found`} label={t("start.label")} rows={rows} lit={litIndex} onLight={(index) => setLitRow({ words, index })}
              none={matching.length || store || link ? "" : t("start.searchNone", { words: words.trim() })} />
          ) : null} />
        <div className={css.desk}>
          <StartWallpaper />
          <div className={css.frame} data-start-frame="">
            <StartGrid ref={grid} places={!drawn ? NONE : shown} draw={(place, help) => draw(place, help)} moves={kept} label={t("start.label")} onMove={move}
              onMenu={(place, cell, at) => openMenu(place, cell, at, false)} onCloseMenu={() => setMenu(null)} standing={drawn ? offeredPlaces : NONE}
              after={!drawn ? null : (
                <>
                  {offeredPlaces.map((place) => (
                    <OfferedServiceCell key={place.id} place={place} order={standing.get(place.id)} chosen={menu?.place.id === place.id} lit={litOf(place.id)} onPress={() => askOn(place.id)} />
                  ))}
                  {hidden.length ? <HiddenAppsCell apps={hidden} lit={litOf("start:hidden")} onOpen={openFolder} /> : null}
                  <StartCell name={t("bringIn:entry")} about={t("bringIn:entryAbout")} icon={<span className={css.add}><LinkIcon size="empty" /></span>} quiet lit={litOf("start:bring-in")}
                    onPress={() => bringIn()} attributes={{ "data-desktop-landing-bring-in": true }} />
                  {administrator && platform ? (
                    <StartCell name={t("start.addApp")} icon={<span className={css.add}><Plus size="empty" /></span>} quiet lit={litOf("start:add")}
                      onPress={() => manage({ tab: "browse" })} attributes={{ "data-desktop-landing-add-app": true }} />
                  ) : null}
                  {praise ? <PraiseCard session={session} litOf={litOf} /> : null}
                </>
              )} />
          </div>
        </div>
        <StartBar server={server} links={ways} failed={linkFailed} backTo={typing.backTo} />
      </div>
      {folder && hidden.length ? (
        <HiddenAppsWindow apps={hidden} grid={grid} shown={shown.length} draw={(place) => draw(place, undefined, true)}
          onMenu={(place, cell, at) => openMenu(place, cell, at, true)} onCloseMenu={() => setMenu(null)}
          onOut={(id, to) => move(id, to, true)} onClose={() => setFolder(null)} returnFocus={folder.back} />
      ) : null}
      {menu ? (
        <StartMenu label={t("start.menu", { name: menu.place.name })} anchor={menu.cell.querySelector<HTMLElement>("[data-start-icon]") ?? menu.cell}
          opener={menu.back} at={menu.at} rows={rowsOf(menu)} onClose={() => setMenu(null)} />
      ) : null}
      {managing ? (
        <ManageAppsWindow session={session} place={managing.place} platform={platform} back={t("startScreen")} opensBeside={inApp} onClose={() => setManaging(null)}
          returnFocus={managing.back}
          open={(path) => open(path, sayOpened)} />
      ) : null}
      {submitting ? <SubmitWindow linkId={submitting} onClose={() => { forgetSubmitAsked(); setSubmitting(""); }} /> : null}
      {bringing ? (
        <BringInFlow session={session} asked={bringing.asked} onOpenApps={administrator && platform ? (looked) => manage({ tab: "browse", words: looked }) : undefined}
          onOpenImport={() => void open("/settings?section=import", sayOpened)} onClose={() => { forgetLinkAsked(); setBringing(null); }} returnFocus={bringing.back} />
      ) : null}
      {services.dialog}
      {removal.dialog}
      {install.dialog}
      {services.restarting ? <p className={css.restarting} role="status" data-start-restarting="">{t("manageApps.restarting")}</p>
        // The desktop app's own server takes the change as it starts next: now, or with the app.
        : administrator && managed.list?.restart === "manual" && managed.list.items.some((each) => each.next) ? (
          <p className={css.restarting} data-start-waiting="">
            <span role="status">{t("serverConsole:services.switch.waiting")}</span>
            <button type="button" className={css.restart} disabled={services.busy} onClick={services.restartNow}>{t("serverConsole:restore.restartNow")}</button>
          </p>
        ) : null}
    </>
  );
}

const NONE: readonly StartPlace[] = [];
/** The keys that go from place to place on the grid. */
const STEPS = new Set(["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"]);
const NO_LINKS: readonly StartLink[] = [];

/** What each place's last press is doing, by its id. */
function useOpenings() {
  const [openings, setOpenings] = useState<Readonly<Record<string, Opening>>>({});
  const show = useCallback((id: string, state: Opening) => setOpenings((now) => ({ ...now, [id]: state })), []);
  // Back from the place opened a browser may show this screen as it was left, mid-press.
  useEffect(() => {
    const back = (event: PageTransitionEvent) => { if (event.persisted) setOpenings({}); };
    window.addEventListener("pageshow", back);
    return () => window.removeEventListener("pageshow", back);
  }, []);
  return { openings, show };
}
