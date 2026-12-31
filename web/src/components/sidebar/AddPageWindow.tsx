import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { FileBlank, TableIcon, X } from "@/icons/leafen";
import { canAddTeamspacePage, type DialogTeamspace } from "@/components/teamspace/teamspaceDialogModel";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { popoverAnchorOf, type PopoverAnchor } from "@/lib/popoverPlacement";
import { holdingTyping, holdTypingWhile, pressPageBeingMade, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import type { Page, Workspace } from "@/types";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { closeAddPageWindow, openAddPageWindow, useAddPageWindowRequest, type AddPagePlace, type AddPageRequest } from "./addPageWindowStore";
import { whenPageMadeHereRefused } from "@/lib/pageMadeHereRefused";
import styles from "./AddPageWindow.module.css";

import { DatabaseStarterGallery, type DatabaseStarterSourceLoader } from "@/components/database/DatabaseStarterGallery";
import { DatabaseStarterCustomizer } from "@/components/database/DatabaseStarterCustomizer";
import { useStarterTemplatesHeldAt } from "@/components/database/useStarterTemplatesHeld";
import { linkedDatabaseName } from "@/components/editor/databaseTitles";
import { databaseStarterLabel, databaseStarterMadeAtOnce, type DatabaseStarterAuthor, type DatabaseStarterTemplate } from "@/lib/databaseStarterCatalog";
import type { DatabaseStarterCreationChoice, AddRootPageDetails } from "@/lib/databaseStarterCreation";
import { authenticatedProductErrorMessage } from "@/lib/authenticatedProductErrors";
import { useClosedForLink } from "@/lib/productWindows";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { onceHeldRests, ownsHeldWords } from "@/lib/heldInPlace";
import { makesPrivatePages } from "@/lib/privatePlaces";
import { movedNow, refusedAsMoved } from "@/lib/movedWorkspace";

import { AddPageSearchList, type AddPageKind as Kind, type AddPageSearchListKeys } from "./AddPageSearchList";
import { AddPagePlaceButton, AddPagePlaceChooser } from "./AddPagePlace";

/**
 * The add window wherever something opened it: the page or database made
 * last in the place picked, then opened, a page at its title. The
 * window puts what it makes at the end of the teamspace or the private pages
 * however it was opened, where the
 * private pages' "+" and "새로 › 페이지", which make a page without it, put
 * theirs at the top.
 */
export function AddPageWindowHost({ teamspaces, workspace, onCreateRootPage, onOpenPage, loadDatabaseSources, previewAuthor }: {
  teamspaces: readonly DialogTeamspace[];
  /** Whose private pages the window may add to (makesPrivatePages). */
  workspace?: Workspace | null;
  onCreateRootPage: (database: boolean, place: AddRootPageDetails) => Promise<Page | null>;
  /** Opens what the window made; `replace` puts it in the place of the page shown in the history. */
  onOpenPage: (page: Page, replace: boolean) => void;
  loadDatabaseSources?: DatabaseStarterSourceLoader;
  previewAuthor?: DatabaseStarterAuthor;
}) {
  const request = useAddPageWindowRequest();
  // Nothing is added to a workspace moved to another server: said, the window doesn't open.
  useLayoutEffect(() => { if (request && refusedAsMoved(workspace?.id)) closeAddPageWindow(); }, [request, workspace?.id]);
  if (!request || movedNow(workspace?.id)) return null;
  return (
    <AddPageWindow request={request} teamspaces={teamspaces} canAddPrivate={makesPrivatePages(workspace)} onClose={closeAddPageWindow}
      loadDatabaseSources={workspace?.guest ? undefined : loadDatabaseSources} previewAuthor={previewAuthor} onCreate={(place, database, title, databaseChoice) => {
        // A page, named or not, opens at its title; a database,
        // named or blank, opens with nothing holding the keys.
        const opensAtTitle = !database && !databaseChoice;
        const make = async () => {
          const page = await onCreateRootPage(database, { teamspaceId: place.kind === "teamspace" ? place.teamspaceId : undefined, title, databaseChoice,
            atEnd: true });
          if (!page) return false;
          // Refused by the server once open, the window shows again as it was, its name typed (pageMadeHereRefused.ts).
          whenPageMadeHereRefused(page.id, () => openAddPageWindow({ place, mode: request.mode, title }));
          if (opensAtTitle) requestPageTitleFocus(page.id);
          // A database it made takes the place of the page shown in the
          // history: back goes where that page came from.
          onOpenPage(page, database);
          return true;
        };
        // What is typed until a page opens at its title goes into that title.
        return opensAtTitle ? holdTypingWhile(make) : make();
      }} />
  );
}

/**
 * The window a teamspace's or the private pages' "+" opens: "추가 대상" with the place to add to, which another
 * teamspace or the private pages can take, a field in the middle, and
 * "빈 페이지" and "빈 데이터베이스" (only the latter when a database was
 * asked for) over the shared starter gallery and the
 * existing sources. Typing in the field turns all of them into one list
 * (AddPageSearchList) — the sources and templates the words find, then a new
 * page or database named so —, Enter making the row picked, in the page
 * window as in the database window.
 */
export function AddPageWindow({ request, teamspaces, canAddPrivate, onCreate, onClose, loadDatabaseSources, previewAuthor }: {
  request: AddPageRequest;
  /** The teamspaces the reader joined, in their sidebar order. */
  teamspaces: readonly DialogTeamspace[];
  canAddPrivate: boolean;
  /** Makes the page or database there and opens it; false when it couldn't. */
  onCreate: (place: AddPagePlace, database: boolean, title: string, databaseChoice?: DatabaseStarterCreationChoice) => Promise<boolean>;
  onClose: () => void;
  loadDatabaseSources?: DatabaseStarterSourceLoader;
  previewAuthor?: DatabaseStarterAuthor;
}) {
  const { t } = useTranslation(["sidebar", "common"]);
  const labelId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const overlayRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const places = teamspaces.filter(canAddTeamspacePage);
  // Asked for at the private pages by one who may add none there, it is at
  // the first teamspace they may add to.
  const [place, setPlace] = useState(() => (request.place.kind === "private" && !canAddPrivate && places[0]
    ? { kind: "teamspace" as const, teamspaceId: places[0].id } : request.place));
  const [query, setQuery] = useState(request.title ?? "");
  // The templates the teamspace picked already holds at its top come last;
  // what a search finds keeps their own order.
  const held = useStarterTemplatesHeldAt(place);
  const listKeys = useRef<AddPageSearchListKeys>(null);
  const [template, setTemplate] = useState<DatabaseStarterTemplate | null>(null);
  const createWork = useRef(false);
  // Where the window was pressed while it made something (pressPageBeingMade).
  const pressedWhileMaking = useRef<{ x: number; y: number } | null>(null);
  // A page made here opens with nothing focused; only a window closed
  // without one gives the focus back to what opened it.
  const made = useRef(false);
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const [busy, setBusy] = useState(false);
  // Why it couldn't be added, in the words the server's refusal has
  // elsewhere (a data loss prevention term, no access), or the general line.
  const [failure, setFailure] = useState<string | null>(null);
  const failed = failure !== null;
  const [chooser, setChooser] = useState<PopoverAnchor | null>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], initialFocus: searchRef, waitsForHeldTyping: true,
    shouldRestoreFocus: () => !made.current,
    onEscape: () => { if (!busy) onClose(); },
  });
  // What is typed from the press that opened it on finds as it is typed, and the field takes the focus as it rests (heldInPlace.ts).
  useLayoutEffect(() => {
    if (!holdingTyping() || !searchRef.current) return;
    ownsHeldWords(searchRef.current, { names: setQuery, stay: true });
    onceHeldRests(() => searchRef.current, () => searchRef.current?.focus({ preventScroll: true }));
  }, []);
  // A link going to a place here closes it as Escape does (closeWindowsForLink), unless it is making a page.
  useClosedForLink(() => { if (!createWork.current) onClose(); });
  const title = query.trim();
  const kinds: Kind[] = request.mode === "database" ? ["database"] : ["page", "database"];

  async function create(kind: Kind, named: string, choice?: DatabaseStarterCreationChoice) {
    if (createWork.current) return;
    createWork.current = true;
    setBusy(true);
    setFailure(null);
    let refusal = "";
    const created = await onCreate(place, kind === "database", named, choice).catch((error: unknown) => {
      refusal = authenticatedProductErrorMessage(error, "pageCreate");
      return false;
    });
    createWork.current = false;
    if (!mounted.current) return;
    setBusy(false);
    made.current = created;
    if (created) onClose();
    else setFailure(refusal || t("addWindow.failed"));
  }

  function onSearchKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (!title) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      listKeys.current?.move(event.key === "ArrowDown" ? 1 : -1);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      listKeys.current?.choose();
    }
  }

  function chooseTemplate(picked: DatabaseStarterTemplate) {
    const selection = databaseStarterMadeAtOnce(picked);
    if (selection) void create("database", databaseStarterLabel(picked.name), { kind: "template", selection });
    else setTemplate(picked);
  }
  function chooseSource(source: DatabaseContainerSource) {
    void create("database", linkedDatabaseName(undefined, source.title), { kind: "source", source });
  }

  const kindIcon = (kind: Kind) => (kind === "page"
    ? <FileBlank size="regular" aria-hidden="true" /> : <TableIcon size="regular" aria-hidden="true" />);

  const layer = (
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }}
      onPointerDownCapture={(event) => { pressedWhileMaking.current = createWork.current ? { x: event.clientX, y: event.clientY } : null; }}
      onMouseDownCapture={(event) => { if (createWork.current) event.preventDefault(); }}
      onPointerUpCapture={() => {
        const point = pressedWhileMaking.current;
        pressedWhileMaking.current = null;
        if (point && createWork.current) pressPageBeingMade(point);
      }}>
      <Backdrop className={styles.backdrop}
        onClick={() => { if (!busy) onClose(); }} />
      <section ref={dialogRef} className={styles.window} role="dialog" aria-modal="true"
        aria-labelledby={template ? undefined : labelId}
        aria-label={template ? t("addWindow.customize", { title: databaseStarterLabel(template.name) }) : undefined}
        aria-busy={busy || undefined} data-add-page-window={request.mode}>
        {template ? <DatabaseStarterCustomizer template={template} busy={busy} failed={failed} previewAuthor={previewAuthor} onCancel={() => { setTemplate(null); setFailure(null); }}
          onApply={selection => void create("database", databaseStarterLabel(template.name), { kind: "template", selection })} /> : <>
        <header className={styles.head}>
          <div className={styles.headStart}>
            <button type="button" className={styles.close} aria-label={t("common:actions.close")} disabled={busy} onClick={onClose}>
              <X size="micro" aria-hidden="true" />
            </button>
            <AddPagePlaceButton labelId={labelId} place={place} teamspaces={teamspaces} open={chooser !== null}
              onPress={(button) => setChooser((value) => (value ? null : popoverAnchorOf(button)))} />
          </div>
          <label className={styles.search}>
            <input ref={searchRef} value={query} placeholder={t("addWindow.search")} aria-label={t("addWindow.search")}
              onChange={(event) => setQuery(event.target.value)} onKeyDown={onSearchKeyDown} />
          </label>
          <span className={styles.headEnd} />
        </header>
        <div className={styles.body}>
          {title ? (
            <AddPageSearchList ref={listKeys} query={title} kinds={kinds} busy={busy}
              loadSources={loadDatabaseSources} onKind={(kind) => void create(kind, title)} onSource={chooseSource} onTemplate={chooseTemplate} />
          ) : <>
            <div className={styles.cards} data-single={kinds.length === 1 ? "true" : undefined}>
              {kinds.map((kind) => (
                <button key={kind} type="button" className={styles.card} data-add-page-blank={kind} disabled={busy}
                  onClick={() => void create(kind, "")}>
                  {kindIcon(kind)}
                  <span>{t(kind === "page" ? "addWindow.blankPage" : "addWindow.blankDatabase")}</span>
                </button>
              ))}
            </div>
            <DatabaseStarterGallery busy={busy} loadSources={loadDatabaseSources} held={held} onTemplate={chooseTemplate} onSource={chooseSource} />
          </>}
          {failure ? <p className={styles.failed} role="status">{failure}</p> : null}
        </div>
        </>}
      </section>
      {chooser ? (
        <AddPagePlaceChooser anchor={chooser} place={place} places={places} canAddPrivate={canAddPrivate}
          onPick={(next) => { setPlace(next); setChooser(null); }} onClose={() => setChooser(null)} />
      ) : null}
    </div>
  );
  return createPortal(layer, document.body);
}
