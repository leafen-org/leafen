import { useContext, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { createGraphProperty, type GraphDataSource, type GraphProperty, type GraphView } from "@/contentGraph";
import { ChevronRight, PaintBrushIcon, Plus, RestoreIcon, Trash, X } from "@/icons/leafen";
import { confirmAction } from "../ConfirmActionDialog";
import { SearchClearButton } from "../PageActionSearch";
import { useInSettingsPanel, useOpenSettingsScreen, useSettingsScreenHead } from "./settingsScreenHead";
import type { DatabaseDeletedProperty } from "@/databaseDataSourceWire.generated";
import type { DatabaseDeletedPropertiesSurface } from "@/lib/databaseDeletedProperties";
import type { DbProperty, Page } from "@/lib/types";
import { commitRelationProperty, RELATION_CREATION_BOUNDS, relationDatabaseOptions, type RelationDatabaseOption, type RelationPropertyCommand } from "@/lib/relationPropertyCreationModel";
import { placeBesideRow, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { PropertyType } from "@/lib/types";
import { configForType, localizedPropertyTypeLabel } from "./propertyTypes";
import { TablePropertyTypeList, useTablePropertyTypeChoice } from "./TablePropertyTypeChoices";
import tableStyles from "./TableAddProperty.module.css";
import { databaseViewLabels } from "./databaseViewLabels";
import { PropertyIcon } from "./PropertyIcon";
import { RelationPropertyCreationDialog } from "./RelationPropertyCreationDialog";
import { DatabasePropertyVisibilityList } from "./DatabasePropertyVisibilityList";
import { DatabaseTimelineVisibilityTabs } from "./DatabaseTimelineVisibilityTabs";
import { DatabasePropertyEditPanel } from "./DatabasePropertyEditPanel";
import { DatabaseTaskSettingsHeader } from "./DatabaseTaskSettingsHeader";
import { orderViewProperties } from "./viewPropertyOrder";
import { viewShowingMadeProperty } from "./viewPropertyMade";
import styles from "./databaseSheet";
import deletedStyles from "./DatabaseDeletedPropertiesScreen.module.css";
import cardStyle from "./DatabaseCardPropertyStyle.module.css";
import footStyles from "./DatabaseSourcePropertiesFoot.module.css";
import scrollStyles from "./DatabaseSourcePropertiesScroll.module.css";
import { watchEdgeFadeAsSized } from "@/lib/edgeFade";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { DatabaseNewPropertyScreen, type NewPropertyChoice } from "./DatabaseNewPropertyScreen";
import { newPropertySource } from "./tableAddPropertyModel";
import { DatabaseDataSourcesContext, surfaceDataSourceName } from "./databaseDataSourcesContext";
import { PhoneSettingsListContext } from "./PropertySettingRow";
import { ownWords } from "@/lib/textDirection";
import { lettersInOrder } from "@/lib/lettersInOrder";
import { revealColumnBesidePanel } from "./revealColumnBesidePanel";
import { useMadePropertyWrite } from "./useMadePropertyWrite";
import { PanelGuideLink } from "@/components/GuideHelp";

type PropertiesMenuProps = {
  contextIdentity: string;
  dataSource: GraphDataSource;
  dataSources: readonly GraphDataSource[];
  properties: readonly GraphProperty[];
  snapshotIdentity: string;
  view: GraphView;
  writable: boolean;
  /**
   * Saves properties; a new one made from this view with the view as it then
   * shows it (`shownIn`), as a property made from a table's column is.
   */
  onCommitProperties(properties: readonly GraphProperty[], shownIn?: GraphView): void;
  onCreateProperty?(type: GraphProperty["type"], name: string, config?: Record<string, unknown>): Promise<GraphProperty | null>;
  onUpdateView(view: GraphView): void;
  searchRelationDatabases?: (query: string, signal: AbortSignal) => Promise<RelationDatabaseOption[]>;
  /** The database's Deleted properties, listed under its properties. */
  deletedProperties?: DatabaseDeletedPropertiesSurface;
  /** The row pages a formula's editor previews its result for. */
  pagesById?: Record<string, Page>;
  /** The properties of the databases its relations reach, for a rollup's target. */
  propertiesByDataSourceId?: Readonly<Record<string, readonly DbProperty[]>>;
  /**
   * Which of the two property lists this is: the view's, which shows,
   * hides and orders its properties, or the data source's, which opens each
   * property's settings and adds, restores and deletes them; or a
   * timeline's "표 속성": its table's list, each row's "›" opening the
   * property's settings, and "새 속성".
   */
  mode?: "visibility" | "edit" | "timelineTable";
  /** The property whose settings it opens on. */
  initialDetailId?: string;
  onClose?(): void;
  /** Moves a property to the deleted properties. */
  onDeleteProperty?(propertyId: string): void;
  /** Closes the settings these are in, as a property copied from its settings does; the focus back to their button when the keys did. */
  onDone?(restoreFocus?: boolean): void;
  /**
   * In a phone's settings sheet the list heads the sheet, "속성", back to the
   * settings, and a property's settings head it "속성 편집", back to the list.
   */
  phoneBack?(): void;
};

/** The panel's list fades at each end it scrolls on past, 1.7px a pixel still to scroll there, 34px at most (lib/edgeFade.ts). */
const fadeListEdges = (list: HTMLDivElement | null) => (list ? watchEdgeFadeAsSized(list, 1.7) : undefined);

const settingsPanelOf = (from: HTMLElement | null) => from?.closest<HTMLElement>("[data-docked-panel]") ?? null;

export function DatabasePropertiesMenu({
  contextIdentity,
  dataSource,
  dataSources,
  properties,
  snapshotIdentity,
  view,
  writable,
  onCommitProperties,
  onCreateProperty,
  onUpdateView,
  searchRelationDatabases,
  deletedProperties,
  pagesById,
  propertiesByDataSourceId,
  mode = "visibility",
  initialDetailId,
  onClose,
  onDeleteProperty,
  onDone,
  phoneBack,
}: PropertiesMenuProps) {
  const labels = databaseViewLabels();
  const openScreen = useOpenSettingsScreen(), sourcesSurface = useContext(DatabaseDataSourcesContext);
  const { t } = useTranslation(["rowProperties", "propertyTypes", "databaseView"]);
  const [search, setSearch] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const phoneSettings = useContext(PhoneSettingsListContext);
  const [visibilityTab, setVisibilityTab] = useState<"bars" | "table">("bars");
  const [detailId, setDetailId] = useState<string | null>(initialDetailId ?? null);
  // Opened at a property (a cell's "속성 편집", a relation just made), its
  // panel's own "←" is the way back; from the list, a row leads back
  // to it.
  const [openedAtDetail, setOpenedAtDetail] = useState(Boolean(initialDetailId));
  // A new relation opens in the settings' place, from its "새 속성".
  const [relationOpen, setRelationOpen] = useState<{ anchor: HTMLElement | null; name?: string; icon?: string } | null>(null);
  // In the view settings panel "새 속성" turns the panel into its own screen, "←
  // 〈database〉의 새 속성" (DatabaseNewPropertyScreen); the property made there
  // opens its settings, whose "←" comes back to a fresh one. Elsewhere (a
  // phone's sheet) it lists the types beside the list, as the table's "+"
  // does, a press outside both closing the list's host too (closesHost). A
  // relation is one of the types and asks which database first. The view settings'
  // list has "새 속성" alone.
  const panelScreen = useInSettingsPanel() && !phoneBack;
  const [newOpen, setNewOpen] = useState(false);
  // Come back to from a relation's databases, the screen is a fresh one: its name empty and holding the keys, its types from the top.
  const [newScreen, setNewScreen] = useState(0);
  const [madeFromNew, setMadeFromNew] = useState(false);
  const screenRef = useRef<HTMLDivElement>(null);
  const [typesOpen, setTypesOpen] = useState(false);
  const newRef = useRef<HTMLButtonElement>(null);
  const typesRef = useRef<HTMLDivElement>(null);
  const typeChoice = useTablePropertyTypeChoice(undefined,
    newPropertySource(dataSource.id, properties), typesOpen);
  const typesPlace = usePopoverPlacement(typesRef, typesOpen ? (size, viewport) => placeBesideRow(newRef.current, size, viewport) : null,
    [typesOpen], undefined, { kind: "submenu", onEscape: () => setTypesOpen(false), onOutsidePress: () => setTypesOpen(false),
      inside: () => [newRef.current] });
  // A property made here, a relation too, is made from the view whose
  // settings these are: it comes last in that view and shows there
  // (viewShowingMadeProperty), and the database's other tables that set what
  // they show leave it out, as one made from a table's column does — all in
  // one write. A timeline's table panel leaves its view as it is.
  // Its settings open at once and the write follows the frame (useMadePropertyWrite).
  const shownWhereMade = (made: GraphProperty) => mode === "timelineTable" ? undefined : viewShowingMadeProperty(view, properties, made);
  const madeWrite = useMadePropertyWrite(onCommitProperties, properties);
  function make(type: PropertyType, name: string, config?: Record<string, unknown>) {
    const { property } = createGraphProperty([...properties], dataSource.id, type, name, config);
    madeWrite.write(property, shownWhereMade(property));
    return property;
  }
  function chooseType(type: PropertyType | null) {
    setTypesOpen(false);
    if (!type || !onCreateProperty) return;
    if (type === "relation") { setRelationOpen({ anchor: newRef.current }); return; }
    openDetail(make(type, localizedPropertyTypeLabel(type)).id, newRef.current);
  }
  // From the panel's screen: named as typed or for its type, with the icon picked and its type's settings.
  function makeNew({ type, name, icon }: NewPropertyChoice) {
    if (!onCreateProperty) return;
    if (type === "relation") { setRelationOpen({ anchor: screenRef.current, name, icon }); return; }
    const made = make(type, name.trim() || localizedPropertyTypeLabel(type),
      { ...(configForType(type, undefined, dataSource.id) ?? {}), ...(icon ? { icon } : {}) });
    setNewOpen(false);
    setMadeFromNew(true);
    openDetail(made.id, screenRef.current);
  }
  const [deleted, setDeleted] = useState<DatabaseDeletedProperty[]>([]);
  const [deletedCursor, setDeletedCursor] = useState<string>();
  const [deletedBusy, setDeletedBusy] = useState(false);
  // "삭제한 속성 N ›" opens its own screen.
  const [deletedOpen, setDeletedOpen] = useState(false);
  // Deleted properties are read again whenever the schema changes.
  useEffect(() => {
    if (!deletedProperties || mode !== "edit") return;
    const controller = new AbortController();
    deletedProperties.load(controller.signal).then((page) => {
      setDeleted(page.items);
      setDeletedCursor(page.nextCursor);
    }, () => {});
    return () => controller.abort();
  }, [deletedProperties, mode, properties]);
  // However many there are, the next ones load when asked for.
  async function loadMoreDeleted() {
    if (!deletedProperties || !deletedCursor) return;
    setDeletedBusy(true);
    try {
      const page = await deletedProperties.load(undefined, deletedCursor);
      setDeleted((current) => [...current, ...page.items.filter((item) => !current.some(({ id }) => id === item.id))]);
      setDeletedCursor(page.nextCursor);
    } catch {
      // The button stays for another try.
    } finally {
      setDeletedBusy(false);
    }
  }
  async function changeDeleted(action: () => Promise<void>, propertyId: string) {
    setDeletedBusy(true);
    try {
      await action();
      setDeleted((current) => current.filter(({ id }) => id !== propertyId));
      return true;
    } catch {
      // The list stays as it was; the next open reads it again.
      return false;
    } finally {
      setDeletedBusy(false);
    }
  }
  // A restored property opens on its settings; its line, and the button in it, are gone by then.
  async function restoreDeleted(propertyId: string, button: HTMLElement) {
    const panel = settingsPanelOf(button);
    if (!deletedProperties || !await changeDeleted(() => deletedProperties.restore(propertyId), propertyId)) return;
    setDeletedOpen(false);
    openDetail(propertyId, panel);
  }
  // Asked first, since it can't be undone.
  async function deleteForever(propertyId: string) {
    if (!deletedProperties) return;
    const confirmed = await confirmAction({ message: labels.deletePropertyForeverConfirm, detail: labels.cannotUndo,
      confirmLabel: labels.deletePropertyForever, danger: true });
    if (confirmed) await changeDeleted(() => deletedProperties.deletePermanently(propertyId), propertyId);
  }
  async function deleteAllForever() {
    if (!deletedProperties) return;
    const confirmed = await confirmAction({ message: labels.deleteAllPropertiesForeverConfirm, detail: labels.cannotUndo,
      confirmLabel: labels.deletePropertyForever, danger: true });
    if (!confirmed) return;
    setDeletedBusy(true);
    try {
      let cursor: string | undefined;
      let items = deleted;
      do {
        for (const property of items) await deletedProperties.deletePermanently(property.id);
        if (!cursor && !deletedCursor) break;
        const page = await deletedProperties.load(undefined, cursor ?? deletedCursor);
        items = page.items;
        cursor = page.nextCursor;
      } while (items.length);
      setDeleted([]);
      setDeletedCursor(undefined);
      setDeletedOpen(false);
    } catch {
      // What is left shows when the screen reads them again.
    } finally {
      setDeletedBusy(false);
    }
  }
  // In the view's order.
  const ordered = orderViewProperties(properties, Array.isArray(view.config.propertyOrder)
    ? view.config.propertyOrder.filter((id): id is string => typeof id === "string") : undefined);
  const visible = ordered.filter((property) => lettersInOrder(property.name, search));
  const detail = properties.find((property) => property.id === detailId) ?? (madeWrite.made?.id === detailId ? madeWrite.made : undefined);
  // The panel's heading: "속성" over the list, "← 삭제한 속성" over the deleted
  // ones and "← 속성 편집" over a property opened from the list, each "←" back
  // to the list.
  const leaveDetail = () => { setDetailId(null); if (madeFromNew) { setMadeFromNew(false); setNewOpen(true); } };
  // Opened from the docked settings — picked, made or restored there — a property's settings roll its column beside them,
  // as from its column (revealColumnBesidePanel).
  const openDetail = (propertyId: string, from: HTMLElement | null) => {
    setDetailId(propertyId);
    const panel = settingsPanelOf(from);
    const trigger = panel && document.querySelector<HTMLElement>('[data-database-settings-trigger][aria-expanded="true"]');
    if (panel && trigger) revealColumnBesidePanel(trigger, propertyId, () => panel);
  };
  useSettingsScreenHead(phoneBack || mode === "visibility" ? null
    : detail ? (openedAtDetail ? null : { title: labels.editProperties, onBack: leaveDetail })
    : newOpen ? { title: t("databaseView:newPropertyIn", { name: surfaceDataSourceName(sourcesSurface, dataSource) }), onBack: () => setNewOpen(false) }
    : mode === "timelineTable" ? null
    : deletedOpen ? { title: labels.deletedProperties, onBack: () => setDeletedOpen(false) }
    : { title: labels.properties });
  // The window still stands over the screen as it is drawn anew: its name takes the keys once it is gone, what is typed from the press going in.
  function backToNew() {
    setRelationOpen(null);
    setNewScreen((screen) => screen + 1);
    if (fieldFocusOnOpen()) focusOpenedField(() => screenRef.current?.querySelector<HTMLElement>("[data-new-property-name]"), { scroll: false });
  }
  // A relation asks which database first, in the settings' place; its settings follow. From "새 속성" its "←" comes back there, and
  // putting it away puts the settings away with it.
  const relationCreation = {
    snapshot: { databases: relationDatabaseOptions(dataSources), snapshotIdentity },
    context: {
      bounds: RELATION_CREATION_BOUNDS,
      identity: contextIdentity,
      notifyFailure: () => {},
      commit: async (command: RelationPropertyCommand) => commitRelationProperty(command, properties, {
        change: (property) => madeWrite.after(onCommitProperties)!([property]),
        make: () => make("relation", command.name, command.propertyConfig),
      }),
      searchDatabases: searchRelationDatabases,
    },
  };
  const relationDialog = (open: { anchor: HTMLElement | null; name?: string; icon?: string }) => onCreateProperty ? (
    <RelationPropertyCreationDialog anchor={open.anchor} initialName={open.name} initialIcon={open.icon} databaseId={dataSource.id}
      snapshot={relationCreation.snapshot} context={relationCreation.context}
      onBack={newOpen ? backToNew : undefined}
      onCancel={(byKeys) => { setRelationOpen(null); if (newOpen) onDone?.(byKeys); }}
      onCreated={(property) => {
        setRelationOpen(null);
        if (newOpen) { setNewOpen(false); setMadeFromNew(true); }
        openDetail(property.id, open.anchor);
      }} />
  ) : null;
  if (detail) {
    return (
      <>
        {phoneBack ? <DatabaseTaskSettingsHeader title={labels.editProperties} backLabel={labels.backToProperties}
          onBack={() => { setOpenedAtDetail(false); setDetailId(null); }} /> : null}
        <DatabasePropertyEditPanel property={detail} focusName={madeFromNew ? "select" : undefined}
          onClose={() => { setOpenedAtDetail(false); setDetailId(null); }} onDuplicated={onDone && (() => onDone())} editing={{
          contextIdentity, dataSource, dataSources, properties, snapshotIdentity, view, writable, pagesById,
          propertiesByDataSourceId, onCommitProperties: madeWrite.after(onCommitProperties)!, onUpdateView: madeWrite.after(onUpdateView)!,
          onDeleteProperty: madeWrite.after(onDeleteProperty), relationCreation: writable ? relationCreation : undefined,
        }} />
      </>
    );
  }

  if (newOpen && onCreateProperty) {
    return (
      <div ref={screenRef} className={styles.sourcePropertiesMenu} data-property-edit="new" data-new-property-screen>
        <DatabaseNewPropertyScreen key={newScreen} onMake={makeNew}
          idSource={newPropertySource(dataSource.id, properties)} />
        {relationOpen ? relationDialog(relationOpen) : null}
      </div>
    );
  }

  if (deletedOpen && mode === "edit" && deletedProperties) {
    // Each with its icon and name, "되돌리기" and "삭제", then "모두 영구 삭제하기".
    return (
      <div className={`${styles.sourcePropertiesMenu} ${phoneBack ? "" : deletedStyles.screen}`} data-deleted-properties>
        {phoneBack && <DatabaseTaskSettingsHeader title={labels.deletedProperties} backLabel={labels.properties} onBack={() => setDeletedOpen(false)} />}
        <div className={`${styles.sourcePropertyList} ${deletedStyles.list}`}>
          {deleted.map((property) => (
            <div key={property.id} className={styles.sourcePropertyRow} data-deleted-property={property.id}>
              <span className={styles.propertyToggle}>
                <PropertyIcon property={property} size="regular" />
                <span {...ownWords()}>{property.name}</span>
              </span>
              <button type="button" disabled={!writable || deletedBusy} data-restore-property
                aria-label={labels.restorePropertyNamed(property.name)} onClick={(event) => void restoreDeleted(property.id, event.currentTarget)}>
                <RestoreIcon size="small" aria-hidden="true" />
              </button>
              <button type="button" disabled={!writable || deletedBusy} data-delete-property-forever
                aria-label={labels.deletePropertyForeverNamed(property.name)} onClick={() => void deleteForever(property.id)}>
                <Trash size="small" aria-hidden="true" />
              </button>
            </div>
          ))}
          {deletedCursor ? (
            <button type="button" className={styles.sourcePropertyRow} disabled={deletedBusy} data-deleted-properties-more
              onClick={() => void loadMoreDeleted()}>
              <span className={styles.propertyToggle}>{t("databaseView:loadMore")}</span>
            </button>
          ) : null}
        </div>
        {deleted.length ? (
          <button type="button" className={`${styles.sourcePropertyDeleteAll} ${deletedStyles.deleteAll}`} disabled={!writable || deletedBusy} data-delete-properties-forever
            onClick={() => void deleteAllForever()}>
            <Trash size="regular" aria-hidden="true" />{labels.deleteAllPropertiesForever}
          </button>
        ) : null}
      </div>
    );
  }

  return (
    <div className={styles.sourcePropertiesMenu} data-closable={onClose ? "true" : undefined} data-settings-list-holder={panelScreen ? "" : undefined}>
      {phoneBack && <DatabaseTaskSettingsHeader title={labels.properties} backLabel={labels.backToViewSettings} onBack={phoneBack} />}
      <label className={styles.sourcePropertySearch}>
        {/* The view's property list and "속성 편집" open with their search focused. */}
        <input ref={searchRef} value={search} placeholder={labels.searchProperties} aria-label={labels.searchProperties}
          autoFocus={(mode === "visibility" || !phoneBack) && fieldFocusOnOpen()} onChange={(event) => setSearch(event.currentTarget.value)} />
        {/* "입력 값 지우기" once it holds words: over the field's end, or at the end of a phone sheet's row. */}
        <SearchClearButton value={search} inputRef={searchRef} over className={phoneBack || phoneSettings ? styles.sourcePropertySearchClear : undefined}
          onClear={() => setSearch("")} />
      </label>
      {/* In the view settings panel the list scrolls alone between the search and the foot, its scrollbar
          only beside it (DatabaseSourcePropertiesScroll.module.css); elsewhere it lies among the screen's rows. */}
      <div ref={panelScreen ? fadeListEdges : undefined} className={scrollStyles.scroll}
        data-settings-list={panelScreen ? "" : undefined} data-edge-fade={panelScreen ? "" : undefined}>
      {mode === "visibility" ? (<>
        {view.type === "timeline" ? <DatabaseTimelineVisibilityTabs view={view} tab={visibilityTab} onTab={setVisibilityTab} writable={writable}
          onUpdateView={onUpdateView} /> : null}
        {visibilityTab === "bars" || view.type !== "timeline" || view.config?.timelineShowTable === true ? (
          <DatabasePropertyVisibilityList view={view} properties={properties} search={search} writable={writable}
            onUpdateView={onUpdateView} timelineTable={view.type === "timeline" && visibilityTab === "table"} />
        ) : null}
        {/* Cards laid out "작게" say which properties take a line of their own from here too. */}
        {openScreen && view.config?.cardLayout === "compact" && (view.type === "gallery" || view.type === "board") && (
          <div className={cardStyle.footer}><button type="button" className={`${styles.sourcePropertyMore} ${cardStyle.row}`} data-card-property-style
            onClick={() => openScreen("compactCards")}><PaintBrushIcon size="regular" aria-hidden="true" /><span>{labels.changePropertyStyle}</span></button></div>
        )}
      </>) : mode === "timelineTable" ? (
        <DatabasePropertyVisibilityList view={view} properties={properties} search={search} writable={writable}
          onUpdateView={onUpdateView} timelineTable onOpenProperty={setDetailId} />
      ) : (
        <div className={styles.sourcePropertyList}>
          {visible.map((property) => (
            <div key={property.id} className={styles.sourcePropertyRow} data-source-property={property.id}>
              <button type="button" className={styles.propertyToggle} aria-label={t("propertyOptions", { name: property.name })}
                onClick={(event) => openDetail(property.id, event.currentTarget)}>
                <PropertyIcon property={property} size="regular" />
                <span {...ownWords()}>{property.name}</span>
              </button>
              <button type="button" tabIndex={-1} aria-hidden="true" onClick={(event) => openDetail(property.id, event.currentTarget)}>
                <ChevronRight size="tiny" aria-hidden="true" />
              </button>
            </div>
          ))}
        </div>
      )}
      {mode === "edit" && !visible.length && <div className={styles.sourcePropertyEmpty}>{labels.noSearchResults}</div>}
      </div>
      {typesOpen && typeof document !== "undefined" ? createPortal(
        <div ref={typesRef} className={tableStyles.menu} role="dialog" aria-label={t("rowProperties:newPropertyType")}
          data-new-source-property-types style={popoverPlacementStyle(typesPlace)}>
          <TablePropertyTypeList choice={typeChoice} onFinish={chooseType} />
        </div>,
        document.body,
      ) : null}
      {relationOpen ? relationDialog(relationOpen) : null}
      {/* Its foot stays under the list in the view settings panel (DatabaseSourcePropertiesFoot.module.css). */}
      <div className={footStyles.foot}>
        {mode !== "visibility" && writable && onCreateProperty && (
          <div className={styles.sourcePropertyActions}>
            <button ref={newRef} type="button" aria-haspopup="dialog" aria-expanded={typesOpen} data-new-source-property
              onClick={() => {
                if (panelScreen) { setNewOpen(true); return; }
                if (typesOpen) { setTypesOpen(false); return; } typeChoice.reset(); setTypesOpen(true);
              }}>
              <Plus size="small" /> {labels.newProperty}
            </button>
            {mode === "edit" ? <PanelGuideLink place="properties" /> : null}
          </div>
        )}
        {mode === "edit" && deletedProperties && deleted.length > 0 && (
          <button type="button" className={styles.sourcePropertyMore} data-deleted-properties-open onClick={() => setDeletedOpen(true)}>
            <Trash size="regular" aria-hidden="true" />
            <span>{labels.deletedProperties}</span>
            <small>{deletedCursor ? `${deleted.length}+` : deleted.length}</small>
            <ChevronRight size="tiny" aria-hidden="true" />
          </button>
        )}
      </div>
      {onClose && (
        <button type="button" className={styles.sourcePropertyClose} aria-label={labels.closeProperties} onClick={() => onClose?.()}>
          <X size="small" />
        </button>
      )}
    </div>
  );
}
