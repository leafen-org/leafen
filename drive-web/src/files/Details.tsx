// The details pane: the item picked, by its details (DetailsBody.tsx), its
// activity or its approvals; how many are picked, where they are several; or
// a word to pick one.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { ActivityTab } from "./ActivityTab";
import type { Asked } from "./approvalBand";
import { ApprovalsTab } from "./Approvals";
import { DriveDetails } from "./DetailParts";
import { DetailsBody } from "./DetailsBody";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { fromDetails } from "../shell/DetailsButton";
import { useDrive } from "../state";
import { usePaneSaid } from "./paneSaid";
import { outOfReach } from "./following";
import { HeadLabels } from "../labels/HeadLabels";
import { showLabelSection } from "../labels/labelsApi";
import { appPlaceOf, useAppPlaces } from "./appPlaces";

/**
 * The pane beside the list; in the preview, under its own title and with one part alone. `title`: a pane of one part with no tabs, as the
 * preview's; `only` the part it shows there (the details, or the approvals); `approval` the one of them it is opened at.
 */
export function Details({ title, only, approval, ask, onApproval, onClose }: {
  title?: string; only?: "details" | "approvals"; approval?: string; /** The answer asked first of the approval it is opened at. */ ask?: Asked | null; onClose?: () => void;
  /** Hears which approval is open in it, null for their list. */ onApproval?: (approval: string | null) => void;
} = {}) {
  const { focused: picked, picked: several, place, setDetailsOpen, tick, lost, detailsTab, setDetailsTab: setTab, setDetailsPart } = useDrive();
  // What it tells of: what is picked, else the folder being shown.
  const focused = picked ?? place?.folder ?? null;
  const [file, setFile] = useState<DriveFile | null>(focused);
  // An app's file has its details alone: who sees it, its history and its labels are the app's.
  useAppPlaces();
  const app = file ? appPlaceOf(file) : undefined;
  // Approvals are a file's, for who may ask for them and for whoever it has some to show; one in the trash has none to ask for.
  const approvable = !!file && file.mimeType !== FOLDER && file.mimeType !== SHORTCUT;
  const [approvals, setApprovals] = useState<{ id: string; some: boolean } | null>(null);
  const answered = approvals && approvals.id === file?.id ? approvals : null;
  const withApprovals = approvable && !file.trashed && (!!file.capabilities?.canStartApproval || answered?.some === true);
  // Left at the approvals, what has none shows its activity, the tab beside them, and the pane goes on from there; its details while that isn't known.
  const noApprovals = !withApprovals && (!approvable || !!file.trashed || !!answered);
  const tab = app ? "details" : title ? (only ?? "details") : detailsTab === "approvals" && !withApprovals ? (noApprovals ? "activity" : "details") : detailsTab;
  const leaves = !title && !app && detailsTab === "approvals" && noApprovals && file?.id === focused?.id;
  useEffect(() => {
    if (leaves) setTab("activity");
  }, [leaves, setTab]);
  // The approvals' pane puts in its head what leads back from one of them, and its menu.
  const reviews = Boolean(title) && only === "approvals";
  const [lead, setLead] = useState<HTMLElement | null>(null);
  const [tail, setTail] = useState<HTMLElement | null>(null);
  useEffect(() => setFile(focused), [focused]);
  const asksApprovals = approvable && !app && !file.trashed && !file.capabilities?.canStartApproval && !title;
  useEffect(() => {
    if (!asksApprovals || !file) return;
    let live = true;
    api.approvals(file.id).then((answer) => live && setApprovals({ id: file.id, some: answer.items.length > 0 }), () => undefined);
    return () => {
      live = false;
    };
  }, [asksApprovals, file?.id]); // eslint-disable-line react-hooks/exhaustive-deps
  // The part the pane was opened for is for the item it was opened on.
  const shown = focused?.id ?? place?.id;
  const opened = useRef(shown);
  // Each item's details open at their top.
  const pane = useRef<HTMLElement>(null);
  useLayoutEffect(() => [pane.current, ...(pane.current?.children ?? [])].forEach((part) => part?.scrollTo(0, 0)), [shown]);
  useEffect(() => {
    if (opened.current !== shown) setDetailsPart(null);
    opened.current = shown;
  }, [shown, setDetailsPart]);
  useEffect(() => {
    if (!focused) return;
    let live = true;
    // One gone from the person's reach meanwhile shows nothing more of it: the pane asks to pick an item.
    api.get(focused.id).then((fresh) => live && setFile(fresh), (error: unknown) => live && outOfReach(error) && setFile(null));
    return () => {
      live = false;
    };
    // What is done to it shows by itself (state.tsx): another item, or a change read again, or one gone (following.ts), is read.
  }, [focused?.id, tick, lost]); // eslint-disable-line react-hooks/exhaustive-deps
  const [said, say] = usePaneSaid();
  const hide = (
    <button className="icon-button small" aria-label={t(onClose ? "details.close" : "view.hideDetails")} onClick={() => (onClose ? onClose() : (setDetailsOpen(false), fromDetails()))}>
      <Icon name="close" size={22} />
    </button>
  );
  // Several picked are told of by how many they are.
  if (!title && several.length > 1) {
    return (
      <aside className="details" aria-label={t("details.tabDetails")}>
        <div className="details-head">
          <span className="details-picked"><Icon name="checkCircle" size={20} /></span>
          <span className="details-name"><span className="details-title" tabIndex={-1}>{t("details.picked", { count: several.length })}</span></span>
          {hide}
        </div>
        <div className="details-empty">
          <div className="empty-art" aria-hidden />
        </div>
      </aside>
    );
  }
  return (
    <aside className="details" aria-label={t("details.tabDetails")} ref={pane}>
      <div className="details-head">
        {reviews && <span className="details-lead" ref={setLead} />}
        {reviews && <span className="details-stamp"><Icon name="initials" size={22} /></span>}
        {!title && file && <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} limited={file.inheritedPermissionsDisabled} shortcut={file.mimeType === SHORTCUT} />}
        {!title && !file && place && (place.drive || place.root ? <Icon name={place.drive ? "sharedDrive" : "drive"} /> : <KindIcon kind="folder" />)}
        <span className="details-name">
          <span className="details-title" tabIndex={-1}>{title ?? file?.name ?? place?.name ?? ""}</span>
          {!title && file?.labelInfo && <HeadLabels file={file} before onAll={() => (setTab("details"), showLabelSection(file.id))} />}
        </span>
        {reviews && <span className="details-tail" ref={setTail} />}
        {hide}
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
          {!title && !app && <div className="tabs" role="tablist">
            <button role="tab" aria-selected={tab === "details"} className={`tab${tab === "details" ? " selected" : ""}`} onClick={() => setTab("details")}>
              {t("details.tabDetails")}
            </button>
            <button role="tab" aria-selected={tab === "activity"} className={`tab${tab === "activity" ? " selected" : ""}`} onClick={() => setTab("activity")}>
              {t("details.tabActivity")}
            </button>
            {withApprovals && <button role="tab" data-tab="approvals" aria-selected={tab === "approvals"} className={`tab${tab === "approvals" ? " selected" : ""}`} onClick={() => setTab("approvals")}>
              {t("details.tabApprovals")}
            </button>}
          </div>}
          {tab === "activity" ? (
            <ActivityTab id={file.id} folder={file.mimeType === FOLDER} version={file.version} />
          ) : tab === "approvals" ? (
            <ApprovalsTab file={file} head={reviews ? { lead, tail } : undefined} first={approval} ask={ask} onOpened={onApproval} />
          ) : (
            <DetailsBody file={file} titled={Boolean(title)} onHide={() => (onClose ? onClose() : setDetailsOpen(false))} onSaid={say} />
          )}
        </>
      )}
      {said}
    </aside>
  );
}
