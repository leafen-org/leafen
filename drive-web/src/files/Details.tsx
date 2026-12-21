// The details pane: the item picked, its preview tile, its description, who
// has access, and its details — or a word to pick one.
import { useEffect, useRef, useState } from "react";
import { holdsTab, losesTab } from "@leafen/shared-web/tabRest";
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { ActivityTab } from "./ActivityTab";
import { ApprovalsTab } from "./Approvals";
import { DriveDetails, Part, SharingParts } from "./DetailParts";
import { formatNumericDay as dayOf, formatSize, kindName, shownKind } from "../format";
import { folderPath, go } from "../router";
import { useKeeping } from "./keeping";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { toDetailsButton } from "../shell/DetailsButton";
import { useDrive } from "../state";
import { DescriptionEditor } from "./DescriptionEditor";
import { DescriptionShown } from "./DescriptionShown";
import { eachShown } from "./doing";
import { plainLines, wordsOf, type DescriptionLine } from "./descriptionLines";
import { Thumbnail } from "./Thumbnail";
import { outOfReach } from "./following";
import { FileLabels } from "../labels/chips";
import { showLabelSection } from "../labels/labelsApi";
import { LabelSection } from "../labels/LabelSection";


/** The description being written and whose it is: putting the pane away leaves it for when it is opened on the same item again. */
let draft: { id: string; lines: DescriptionLine[] } | null = null;
// It is in this page alone: its tab in the Leafen app's window doesn't rest over it.
holdsTab(() => draft !== null);
// Closed, it goes: asked about once it isn't what the item had.
let asItWas = "";
losesTab(() => draft !== null && JSON.stringify(draft.lines) !== asItWas);

const linesOf = (file: DriveFile) => file.leafenDescription ?? plainLines(file.description ?? "");

/**
 * The pane beside the list; in the preview, under its own title and with one part alone. `title`: a pane of one part with no tabs, as the
 * preview's; `only` the part it shows there (the details, or the approvals); `approval` the one of them it is opened at.
 */
export function Details({ title, only, approval, onClose }: { title?: string; only?: "details" | "approvals"; approval?: string; onClose?: () => void } = {}) {
  const { focused: picked, place, setDetailsOpen, about, refresh, fail, tick, lost, detailsTab, setDetailsTab: setTab, detailsPart, setDetailsPart } = useDrive();
  // What it tells of: what is picked, else the folder being shown, as the original's.
  const focused = picked ?? place?.folder ?? null;
  const [file, setFile] = useState<DriveFile | null>(focused);
  // Approvals are a file's, for who may ask for them and for whoever it has some to show.
  const approvable = !!file && file.mimeType !== FOLDER && file.mimeType !== SHORTCUT;
  const [approvals, setApprovals] = useState<string | null>(null);
  const withApprovals = approvable && (!!file.capabilities?.canStartApproval || approvals === file.id);
  const tab = title ? (only ?? "details") : detailsTab === "approvals" && file && !withApprovals ? "details" : detailsTab;
  // The approvals' pane puts in its head what leads back from one of them, and its menu.
  const reviews = Boolean(title) && only === "approvals";
  const [lead, setLead] = useState<HTMLElement | null>(null);
  const [tail, setTail] = useState<HTMLElement | null>(null);
  const [location, setLocation] = useState("");
  const keeping = useKeeping();
  const [describing, setDescribing] = useState<DescriptionLine[] | null>(() => (draft && draft.id === focused?.id ? draft.lines : null));
  const describe = (lines: DescriptionLine[] | null) => {
    draft = lines && file && { id: file.id, lines };
    asItWas = JSON.stringify(lines);
    setDescribing(lines);
  };
  useEffect(() => setFile(focused), [focused]);
  const asksApprovals = approvable && !file.capabilities?.canStartApproval && !title;
  useEffect(() => {
    if (!asksApprovals || !file) return;
    let live = true;
    api.approvals(file.id).then((answer) => live && answer.items.length > 0 && setApprovals(file.id), () => undefined);
    return () => {
      live = false;
    };
  }, [asksApprovals, file?.id]); // eslint-disable-line react-hooks/exhaustive-deps
  // Another item's details begin with its own description, as the original's.
  useEffect(() => {
    if (draft && draft.id !== focused?.id) draft = null;
    if (!draft) setDescribing(null);
  }, [focused?.id]);
  // The part the pane was opened for is for the item it was opened on.
  const shown = focused?.id ?? place?.id;
  const opened = useRef(shown);
  useEffect(() => {
    if (opened.current !== shown) setDetailsPart(null);
    opened.current = shown;
  }, [shown, setDetailsPart]);
  useEffect(() => {
    if (!focused) return;
    let live = true;
    // One gone from the person's reach meanwhile shows nothing more of it: the pane asks to pick an item, as the original's.
    api.get(focused.id).then((fresh) => live && setFile(fresh), (error: unknown) => live && outOfReach(error) && setFile(null));
    return () => {
      live = false;
    };
    // What is done to it shows by itself (state.tsx): another item, or a change read again, or one gone (following.ts), is read.
  }, [focused?.id, tick, lost]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const parent = file?.parents?.[0];
    if (!parent) return setLocation("");
    if (parent === about.rootFolderId) return setLocation(t("nav.myDrive"));
    let live = true;
    api.get(parent).then((folder) => live && setLocation(folder.name), () => live && setLocation(""));
    return () => {
      live = false;
    };
  }, [file?.parents, about.rootFolderId]);
  // Shown as it is written, before the server has it; refused, the editor has it again, so what was written isn't lost.
  const saveDescription = async (lines: DescriptionLine[]) => {
    describe(null);
    if (!file || JSON.stringify(lines) === JSON.stringify(linesOf(file))) return;
    const written = { description: wordsOf(lines), leafenDescription: lines };
    const { failed } = await eachShown([file], ({ id }) => ({ id, ...written }), ({ id }) => api.update(id, { leafenDescription: lines }), { answered: (now) => now, refused: refresh });
    if (!failed.length) return;
    fail(failed[0].error);
    if (opened.current !== file.id) return;
    draft = { id: file.id, lines };
    setDescribing(lines);
  };
  return (
    <aside className="details" aria-label={t("details.tabDetails")}>
      <div className="details-head">
        {reviews && <span className="details-lead" ref={setLead} />}
        {reviews && <span className="details-stamp"><Icon name="initials" size={22} /></span>}
        {!title && file && <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} limited={file.inheritedPermissionsDisabled} />}
        {!title && !file && place && (place.drive || place.root ? <Icon name={place.drive ? "sharedDrive" : "drive"} /> : <KindIcon kind="folder" />)}
        <span className="details-name">
          <span className="details-title" tabIndex={-1}>{title ?? file?.name ?? place?.name ?? ""}</span>
          {!title && file?.labelInfo && <FileLabels file={file} words onPress={() => (setTab("details"), showLabelSection())} />}
        </span>
        {reviews && <span className="details-tail" ref={setTail} />}
        <button className="icon-button small" aria-label={t(onClose ? "details.close" : "view.hideDetails")} onClick={() => (onClose ? onClose() : (setDetailsOpen(false), toDetailsButton()))}>
          <Icon name="close" size={22} />
        </button>
      </div>
      {!file && place && (
        <div className="tabs" role="tablist">
          {(["details", "activity"] as const).map((name) => (
            <button key={name} role="tab" aria-selected={(tab === "activity") === (name === "activity")} className={`tab${(tab === "activity") === (name === "activity") ? " selected" : ""}`} onClick={() => setTab(name)}>
              {t(name === "details" ? "details.tabDetails" : "details.tabActivity")}
            </button>
          ))}
        </div>
      )}
      {!file && place && tab === "activity" ? (
        <ActivityTab id={place.id} folder version={String(tick)} />
      ) : !file && place?.drive ? (
        <DriveDetails id={place.id} />
      ) : !file ? (
        <div className="details-empty">
          <div className="empty-art" aria-hidden />
          <p>{t("details.select")}</p>
        </div>
      ) : (
        <>
          {!title && <div className="tabs" role="tablist">
            <button role="tab" aria-selected={tab === "details"} className={`tab${tab === "details" ? " selected" : ""}`} onClick={() => setTab("details")}>
              {t("details.tabDetails")}
            </button>
            <button role="tab" aria-selected={tab === "activity"} className={`tab${tab === "activity" ? " selected" : ""}`} onClick={() => setTab("activity")}>
              {t("details.tabActivity")}
            </button>
            {withApprovals && <button role="tab" aria-selected={tab === "approvals"} className={`tab${tab === "approvals" ? " selected" : ""}`} onClick={() => setTab("approvals")}>
              {t("details.tabApprovals")}
            </button>}
          </div>}
          {tab === "activity" ? (
            <ActivityTab id={file.id} folder={file.mimeType === FOLDER} version={file.version} />
          ) : tab === "approvals" ? (
            <ApprovalsTab file={file} head={reviews ? { lead, tail } : undefined} first={approval} />
          ) : (
            // While its description is written the rest steps aside for it, as the original's.
            <div className={`details-body parted${describing ? " describing" : ""}`}>
              <div className="details-about">
              {!title && !describing && (
                <div className="details-art">
                  <Thumbnail file={file} size={file.mimeType === FOLDER ? 107 : 96} />
                </div>
              )}
              {describing ? (
                <DescriptionEditor
                  key={file.id}
                  start={describing}
                  onKeep={(lines) => (draft = { id: file.id, lines })}
                  onHide={() => (onClose ? onClose() : setDetailsOpen(false))}
                  onCancel={() => describe(null)}
                  onSave={(lines) => void saveDescription(lines)}
                />
              ) : (
                <>
                  {file.description && (
                    <>
                      <h3 className="description-head">{t("details.description")}</h3>
                      <DescriptionShown words={file.description} lines={file.leafenDescription} />
                    </>
                  )}
                  {file.capabilities?.canEdit !== false && (
                    <button className="outline-button" data-tip={file.description ? t("details.changeDescriptionTip") : undefined} onClick={() => describe(linesOf(file))}>
                      {t(file.description ? "details.changeDescription" : "details.addDescription")}
                    </button>
                  )}
                </>
              )}
              </div>
              <SharingParts file={file} />
              {file.mimeType !== FOLDER && file.mimeType !== SHORTCUT && <LabelSection file={file} />}
              <Part icon="info" title={file.mimeType === FOLDER ? t("details.folderDetails") : t("details.fileDetails")} start asked={detailsPart ? false : null}>
              <dl className="facts">
                <dt>{t("details.type")}</dt>
                <dd>{kindName(shownKind(file))}</dd>
                {file.size !== undefined && (
                  <>
                    <dt>{t("details.size")}</dt>
                    <dd>{formatSize(file.size)}</dd>
                    <dt>{t("details.storageUsed")}</dt>
                    <dd>{formatSize(file.quotaBytesUsed)}</dd>
                  </>
                )}
                {/* A picture's width by its height, under the original's same name. */}
                {file.imageMediaMetadata?.width !== undefined && file.imageMediaMetadata.height !== undefined && (
                  <>
                    <dt>{t("details.size")}</dt>
                    <dd>{t("details.dimensions", { width: file.imageMediaMetadata.width, height: file.imageMediaMetadata.height })}</dd>
                  </>
                )}
                {location && (
                  <>
                    <dt>{t("details.location")}</dt>
                    <dd>
                      {/* As the original's: the folder it is in, a chip that goes there. */}
                      <button className="detail-place" onClick={() => go(folderPath(file.parents?.[0] ?? about.rootFolderId, about.rootFolderId))}>
                        {file.parents?.[0] === about.rootFolderId ? <Icon name="drive" size={18} /> : <KindIcon kind="folder" size={18} />}
                        <span>{location}</span>
                      </button>
                    </dd>
                  </>
                )}
                <dt>{t("details.owner")}</dt>
                <dd>{file.owners?.[0]?.me ? t("owner.me") : file.owners?.[0]?.displayName}</dd>
                <dt>{t("details.modified")}</dt>
                <dd className="detail-dated">
                  {t("details.modifiedBy", { when: dayOf(file.modifiedTime), who: file.lastModifyingUser?.me ? t("owner.me") : (file.lastModifyingUser?.displayName ?? "") })}
                  {/* A file's own versions from beside when it changed, as the original's. */}
                  {file.mimeType !== FOLDER && file.capabilities?.canReadRevisions !== false && !file.mimeType.startsWith("application/vnd.google-apps") && (
                    <button className="icon-button small" aria-label={t("menu.versions")} data-tip={t("menu.versions")} onClick={() => keeping.versions(file)}>
                      <Icon name="restore" size={18} />
                    </button>
                  )}
                </dd>
                {file.viewedByMeTime && (
                  <>
                    <dt>{t("details.opened")}</dt>
                    <dd>{t("details.openedByMe", { when: dayOf(file.viewedByMeTime) })}</dd>
                  </>
                )}
                <dt>{t("details.created")}</dt>
                <dd>{dayOf(file.createdTime)}</dd>
              </dl>
              {file.leafenSearchedText && <p className="muted">{t(file.leafenSearchedText === "partial" ? "details.searchedPartial" : "details.searchedUnread")}</p>}
              </Part>
            </div>
          )}
        </>
      )}
    </aside>
  );
}
