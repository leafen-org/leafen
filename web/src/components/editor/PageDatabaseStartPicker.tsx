import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { TableIcon, X } from "@/icons/leafen";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { databaseStarterLabel, databaseStarterMadeAtOnce, type DatabaseStarterSelection, type DatabaseStarterTemplate } from "@/lib/databaseStarterCatalog";
import { DatabaseStarterGallery } from "@/components/database/DatabaseStarterGallery";
import { DatabaseStarterCustomizer } from "@/components/database/DatabaseStarterCustomizer";
import { useStarterTemplatesHeldAt } from "@/components/database/useStarterTemplatesHeld";
import { Backdrop, keepLayerKeys, useOverlayLayer } from "@/lib/overlayLayer";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { AddPageSearchList, type AddPageSearchListKeys } from "@/components/sidebar/AddPageSearchList";
import { AddPagePlaceButton, AddPagePlaceChooser } from "@/components/sidebar/AddPagePlace";
import type { AddPagePlace } from "@/components/sidebar/addPageWindowStore";
import type { DialogTeamspace } from "@/components/teamspace/teamspaceDialogModel";
import { useProductPages } from "@/components/product/productPagesContext";
import { popoverAnchorOf, type PopoverAnchor } from "@/lib/popoverPlacement";
import type { Session, Workspace } from "@/types";
import type { EditorPageStarterActions } from "./editorRuntimeTypes";
import { moveStartedPage, pageStartPlace, samePlace, useStartPlaces } from "./pageDatabaseStartPlace";
import windowStyles from "@/components/sidebar/AddPageWindow.module.css";
import styles from "./PageDatabaseStartPicker.module.css";

/**
 * Opening, searching and customizing an empty page creates nothing. Typing
 * in its field turns its cards into the add window's list (AddPageSearchList):
 * "↗ 상위 검색 결과", "템플릿" and "··· 추가 옵션" with its new “q” database, the
 * first row picked, the arrows taking the pick round and Enter making it.
 */
export function PageDatabaseStartPicker({ actions, pageId, onClose }: { actions: EditorPageStarterActions; pageId: string; onClose(): void }) {
  const productPages = useProductPages();
  // Where the page stands as the window opens (pageDatabaseStartPlace.ts).
  const [own] = useState(() => pageStartPlace(productPages, pageId));
  const workspace = productPages?.workspaces?.find(({ id }) => id === productPages.workspaceId);
  return own && productPages?.session && workspace
    ? <PlacedStartWindow actions={actions} own={own} session={productPages.session} workspace={workspace} pageId={pageId} onClose={onClose} />
    : <StartWindow actions={actions} pageId={pageId} onClose={onClose} />;
}

function PlacedStartWindow({ own, session, workspace, ...props }: StartWindowProps & { own: AddPagePlace; session: Session; workspace: Workspace }) {
  const places = useStartPlaces(session, workspace);
  return <StartWindow {...props} placed={{ own, ...places }} />;
}

type StartWindowProps = { actions: EditorPageStarterActions; pageId: string; onClose(): void };
type StartPlaces = { own: AddPagePlace; teamspaces: readonly DialogTeamspace[]; places: readonly DialogTeamspace[]; canAddPrivate: boolean };

/**
 * Its head is the add window's (AddPageWindow.module.css .head): three
 * columns 24 apart and in, the field 296 in the middle at 1440, 240 at 606;
 * "×", then "추가 대상" and the place for a page at a top, whose first
 * column is then at least 190; "빈 데이터베이스" at the end. The place
 * chosen there is where the database goes (moveStartedPage).
 */
function StartWindow({ actions, pageId, onClose, placed }: StartWindowProps & { placed?: StartPlaces }) {
  const { t } = useTranslation(["editor", "sidebar", "common"]);
  const productPages = useProductPages();
  const [place, setPlace] = useState<AddPagePlace | null>(placed?.own ?? null);
  // The templates already held where the database goes come last: the place
  // chosen for a page at a top, else the page this one is in.
  const inPage = productPages?.pages.find(({ id }) => id === pageId);
  const held = useStarterTemplatesHeldAt(place, !placed && inPage?.parentId ? inPage.parentId : undefined);
  const [chooser, setChooser] = useState<PopoverAnchor | null>(null);
  const labelId = useId();
  const dialogRef = useRef<HTMLElement>(null), overlayRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const typed = query.trim();
  const listKeys = useRef<AddPageSearchListKeys>(null);
  const [template, setTemplate] = useState<DatabaseStarterTemplate | null>(null);
  const [failed, setFailed] = useState(false), [busy, setBusy] = useState(false);
  const work = useRef<AbortController | null>(null);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], initialFocus: searchRef,
    onEscape: () => { if (!work.current) onClose(); },
  });
  useEffect(() => () => { work.current?.abort(); }, []);
  /** `words` (a new database's, typed in the field) go after the page's title in its name. */
  async function choose(source?: DatabaseContainerSource, selection?: DatabaseStarterSelection, name?: string, words?: string) {
    if (work.current) return;
    const controller = new AbortController(); work.current = controller;
    setBusy(true); setFailed(false);
    try {
      const saved = selection ? await actions.onStartTemplate(selection, controller.signal, name)
        : source ? await actions.onStartLinkedDatabase(source, controller.signal)
        : await actions.onStartDatabase("blank", controller.signal, words);
      if (saved && productPages && placed && place && !samePlace(place, placed.own)) moveStartedPage(productPages, pageId, place);
      if (!controller.signal.aborted) { if (saved) onClose(); else setFailed(true); }
    } catch { if (!controller.signal.aborted) setFailed(true); }
    finally { if (!controller.signal.aborted) { work.current = null; setBusy(false); } }
  }
  function chooseTemplate(picked: DatabaseStarterTemplate) {
    const selection = databaseStarterMadeAtOnce(picked);
    if (selection) void choose(undefined, selection, databaseStarterLabel(picked.name)); else setTemplate(picked);
  }
  function onSearchKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (!typed) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      listKeys.current?.move(event.key === "ArrowDown" ? 1 : -1);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      listKeys.current?.choose();
    }
  }
  return createPortal(<div ref={overlayRef} className={windowStyles.overlay} style={{ zIndex }} onKeyDown={keepLayerKeys}>
    <Backdrop className={windowStyles.backdrop}
      onClick={() => { if (!work.current) onClose(); }} />
    <section ref={dialogRef} role="dialog" aria-modal="true" aria-labelledby={template ? undefined : labelId}
      aria-label={template ? t("sidebar:addWindow.customize", { title: databaseStarterLabel(template.name) }) : undefined}
      className={windowStyles.window} aria-busy={busy || undefined} data-page-database-start-picker>
      {template ? <DatabaseStarterCustomizer key={template.key} template={template} busy={busy} failed={failed} previewAuthor={actions.previewAuthor}
        onCancel={() => { setTemplate(null); setFailed(false); }} onApply={selection => void choose(undefined, selection, databaseStarterLabel(template.name))} /> : <>
        <header className={`${windowStyles.head} ${styles.head}`} data-place={place ? undefined : "none"}>
          <div className={windowStyles.headStart}>
            <button type="button" className={windowStyles.close} aria-label={t("common:actions.close")} disabled={busy} onClick={onClose}><X size="micro" aria-hidden="true" /></button>
            {place && placed ? <AddPagePlaceButton place={place} teamspaces={placed.teamspaces} open={chooser !== null}
              onPress={(button) => setChooser((value) => (value ? null : popoverAnchorOf(button)))} /> : null}
          </div>
          <label className={windowStyles.search}><span id={labelId} className={styles.srOnly}>{t("editor:starter.chooseDatabase")}</span>
            <input ref={searchRef} value={query} disabled={busy} aria-label={t("sidebar:addWindow.search")} placeholder={t("sidebar:addWindow.search")} onChange={event => setQuery(event.target.value)} onKeyDown={onSearchKeyDown} /></label>
          <div className={styles.end}><button type="button" className={styles.blank} disabled={busy} onClick={() => void choose()}><TableIcon size="regular" trim />{busy ? t("editor:starter.creating") : t("sidebar:addWindow.blankDatabase")}</button></div>
        </header>
        <div className={styles.body}>{failed ? <p role="alert">{t("editor:couldntCreateDatabase")}</p> : null}
          {typed ? <AddPageSearchList ref={listKeys} query={typed} kinds={["database"]} busy={busy} loadSources={actions.loadDatabaseSources}
            onKind={() => void choose(undefined, undefined, undefined, typed)} onSource={source => void choose(source)} onTemplate={chooseTemplate} />
            : <DatabaseStarterGallery busy={busy} loadSources={actions.loadDatabaseSources} held={held} onSource={source => void choose(source)} onTemplate={chooseTemplate} />}
        </div>
      </>}
    </section>
    {chooser && place && placed ? <AddPagePlaceChooser anchor={chooser} place={place} places={placed.places} canAddPrivate={placed.canAddPrivate}
      onPick={(next) => { setPlace(next); setChooser(null); }} onClose={() => setChooser(null)} /> : null}
  </div>, document.body);
}
