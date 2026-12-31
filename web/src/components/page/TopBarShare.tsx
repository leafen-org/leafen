import type { ProductStatusSink } from "@/lib/productStatus";
import { LocalAddressHint } from "@/components/product/LocalAddressHint";
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { createPortal } from "react-dom";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneSheet } from "@/components/shell/PhoneSheet";
import { SharePhoneOffline, sharePhoneStyles } from "./TopBarSharePhone";
import { useDialog } from "react-aria";
import { Tab, TabList, TabPanel, Tabs } from "react-aria-components";
import { placeAround, popoverBackdropStyle, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { Backdrop, routeOverlayKeyDown } from "@/lib/overlayLayer";
import { TopBarShareAccessPanel } from "./TopBarShareAccessPanel";
import { useShareInviteDraft } from "./TopBarShareInviteDraft";
import { useShareSiteDraft } from "./TopBarSharePublishTab";
import { TopBarSharePublish } from "./TopBarSiteFromAbove";
import type { GeneralAccessChange } from "./TopBarShareGeneralAccess";
import type { WebLinkRole } from "./TopBarShareWebRole";
import { useShareInheritanceActions } from "./TopBarShareInheritanceActions";
import { TopBarEditRequest } from "./TopBarEditRequest";
import { ShareHelpFoot, SharePhoneHelp, TopBarShareHead } from "./TopBarShareHead";
import access from "./TopBarShareAccess.module.css";
import { publishSheetFill } from "./TopBarSitePublishIntro";
import { copyText } from "@/lib/clipboard";
import { newId } from "@/lib/ids";
import { promisesReadAgain, userErrorText } from "@/lib/settingsErrors";
import { ShareErrorLine, shareErrorText, shareFieldErrors, type ShareChangeKind } from "./ShareErrorLine";
import { isUncertainWrite } from "@/lib/uncertainWrites";
import { publicMutationService } from "@/lib/publicMutationService";
import { organizationModule } from "@/lib/organizationModule";
import { PUBLIC_CONTENT_CHANGED_EVENT, takePageShareOpener, useShareReadAgain } from "./pageShareEvents";
import { publicMutationRoles, type PublicMutationInput, type PublicMutationPermission,
  type PublicMutationOtherAccess, type PublicMutationRole, type PublicMutationShareInheritanceInput, type PublicMutationState } from "@/publicMutationWire.generated";
import type { Session } from "@/types";
import { styles } from "./topBarStyles";
import { absolutePageUrl } from "@/lib/navigation";
import { pushRoute } from "@/lib/router";
import { useFullAccessReason } from "@/lib/pageActionAccessContext";
import { usePageLinkCopyNotice } from "@/lib/usePageLinkCopyNotice";
import { useOptionalProductToast } from "@/lib/productToast";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { askDiscardInvite } from "./shareDiscardQuestion";
import { sharePermissionLabel, shareRoleRank } from "./TopBarSharePermissionPicker";
import { PageIconGlyph } from "./PageIcon";
import { questionOverShare, shareLayerUnder, underQuestion, useFocusBackFromQuestion } from "./shareUnderQuestion";
import { expiryYetToCome, pageTitle, shareParentTitle, shareTeamspaceName, topOfPagesAbove, webLinkHref, type ShareMutationOutcome as MutationOutcome, type SharePage } from "./topBarShareModel";
import { shareSubjectOf, useShareRules } from "./useShareRules";
import { alreadyHasWords } from "./shareInvitedAbove";
import { tellShareEditedPage } from "./shareEditsPage";
import { sharesThroughDevice, shareThroughDevice } from "./shareThroughDevice";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { isClosedName } from "@/lib/closedMentions";

type ShareTab = "share" | "publish";
/** Unlinking a page's sharing from its parent's, or linking it again; or who may connect agents. */
type InheritanceRequest = { inheritance: Omit<PublicMutationShareInheritanceInput, "expectedRevision"> }
  | { agentGrantScope: "full_access" | "access" };

const clipboardBounds = { maxTextCharacters: 4096, maxHtmlCharacters: 0, maxEntries: 0, maxEntryCharacters: 0, maxTotalEntryCharacters: 0 };

/** The page's share window: a touch screen's is the phone's sheet (TouchSheetLayout). */
export function TopBarShare(props: Parameters<typeof ShareWindow>[0]) {
  return <TouchSheetLayout><ShareWindow {...props} /></TouchSheetLayout>;
}

function ShareWindow({
  id,
  anchorRef,
  initialInvite = "",
  initialTab = "share",
  pageUrl,
  page,
  pages,
  session,
  canRequestEdit = true,
  onClose,
  onStatus: givenStatus, onRestore,
}: {
  id: string;
  /** The share button it hangs under, however it was asked for (a menu, a notice, an invite). */
  anchorRef: RefObject<HTMLElement | null>;
  /** A name or email to start the invite with. */
  initialInvite?: string;
  /** The tab it opens at, "웹에 게시" from a published page's banner. */
  initialTab?: ShareTab;
  /** A row page opens over its database container. */
  pageUrl?: string;
  page: SharePage;
  pages: SharePage[];
  session: Session;
  /** Whether someone who may only read or comment here can ask to edit. */
  canRequestEdit?: boolean;
  onClose: () => void;
  /** Where its results are said; without one (a row page's menu) the product's toasts, so every way in says the same. */
  onStatus?: ProductStatusSink;
  /** "게시"'s "복원" for a page in the trash, whether it came out; the window stays and reads it again. */ onRestore?: () => Promise<boolean>;
}) {
  const { t } = useTranslation(["topBar", "common", "siteBuilder"]), toast = useOptionalProductToast();
  const onStatus: ProductStatusSink = givenStatus ?? ((message, tone) => { if (tone && message) toast?.notify(message, tone); });
  const untitled = untitledPageDisplayTitle("page");
  const dialogRef = useRef<HTMLDivElement>(null);
  const inviteInputRef = useRef<HTMLInputElement>(null);
  // No button on its notice: this window is the share window.
  const notifyPageLinkCopied = usePageLinkCopyNotice(session, page.id), held = useFullAccessReason(page.id, "");
  const backdropRef = useRef<HTMLDivElement>(null);
  const operationRef = useRef<AbortController | null>(null);
  // What the last change's one has another way, as much as the share gives or more (the answer's alreadyHas).
  const alreadyHas = useRef<PublicMutationOtherAccess | undefined>(undefined);
  // What was last heard of the page's sharing draws the first frame — its people and how it is open — and the read below brings the server's.
  const [subject] = useState(() => shareSubjectOf(page)); // The page, or its database opened on its own (useShareRules).
  const [state, setStateValue] = useState<PublicMutationState | null>(() => publicMutationService.lastKnown(session, subject));
  // The latest state, so invites sent one after another each carry the
  // revision the one before left.
  const stateRef = useRef<PublicMutationState | null>(state);
  // The site's values go with it: a publish names the state's revision, which says they are the site's of then.
  const setState = (next: PublicMutationState | null) => { stateRef.current = next; setStateValue(next); if (next) site.hear(next); };
  const [activeShareTab, setActiveShareTab] = useState<ShareTab>(initialTab);
  const [advanced, setAdvanced] = useState(false);
  const loadAgents = useCallback((signal: AbortSignal) => publicMutationService.pageAgents(session, page.id, signal), [session, page.id]);
  const PropertyRules = organizationModule()?.PropertyAccessShareRules;
  // A database's rules, its own page's or one opened on its own (useShareRules).
  const rules = useShareRules(session, page, state, stateRef, setState), pageRules = rules.pageRules;
  const site = useShareSiteDraft(page, untitled, onStatus, t);
  // "게시" opens with the last heard site too, before the first paint.
  useLayoutEffect(() => { if (stateRef.current) site.hear(stateRef.current); }, []);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [errorCode, setErrorCode] = useState("");
  // Which control a change that failed came from: its words show under it
  // ("general" — the general access row), else at the window's end.
  const errorAtRef = useRef("");
  const [errorAt, setErrorAt] = useState("");
  const [loadAttempt, setLoadAttempt] = useState(0), [restoring, setRestoring] = useState(false);
  // A change sent without the server's answer, this person's access or the page's sharing changed
  // elsewhere: the window reads what the server holds again, after its own change on its way (useShareReadAgain).
  const readAgain = useShareReadAgain(busy);
  const [copied, setCopied] = useState<"web" | "site" | "page" | null>(null);

  useEffect(() => () => {
    const controller = operationRef.current;
    if (controller) controller.abort();
    operationRef.current = null;
  }, [page.id, session.user.id]);

  // A read following a change made elsewhere (readAgain) keeps what a refused change just said: its words stay
  // until the next change, a retry or another page, as the line under the switch is for (ShareErrorLine). Words
  // that promised this read (a change sent without the answer) are kept once it lands, and go (promisesReadAgain).
  // A window holding all of the page's people keeps them shown while it reads them again, rather than dropping to
  // the first window and filling again; at a notice alone it asks first whether the change was its own
  // (publicMutationService readAgain). A notice of the person's access coming while a read is on its way — the
  // change check asked at a sharing notice finds the workspace's access moved by that same change — doesn't stop
  // that read to start another: it asks once that read lands, and reads its first window alone when nothing of the
  // page's sharing moved (2026-12-15: one change made elsewhere read a page shared with thousands whole twice).
  const readFor = useRef(""), readKept = useRef(readAgain);
  const reading = useRef<{ controller: AbortController; landed: Promise<PublicMutationState | null> } | null>(null);
  useEffect(() => {
    const asked = `${page.id}\n${session.user.id}\n${loadAttempt}`, kept = readKept.current, onWay = reading.current;
    const going = onWay && operationRef.current === onWay.controller && !onWay.controller.signal.aborted ? onWay : null;
    const moved = readFor.current !== asked || kept.uncertain !== readAgain.uncertain ? null
      : kept.sharing !== readAgain.sharing ? "sharing" : kept.access !== readAgain.access ? "access" : "none";
    // Run again with nothing moved (a development build's second run), the read on its way stays, or one starts.
    if (moved === "none" && going) return;
    const notice = moved === "none" ? null : moved;
    if (readFor.current !== asked) { setErrorCode(""); setErrorAt(""); }
    readFor.current = asked;
    readKept.current = readAgain;
    const read = (controller: AbortController, held: PublicMutationState | null) => {
      if (operationRef.current !== controller || controller.signal.aborted) return Promise.resolve(null);
      setLoading(true);
      return (held && notice ? publicMutationService.readAgain(session, subject, held, controller.signal, notice)
        : publicMutationService.state(session, subject, controller.signal, held ? undefined : (next) => {
          if (operationRef.current === controller && !controller.signal.aborted) setState(next);
        })).then(({ state: next }) => {
        if (operationRef.current !== controller || controller.signal.aborted) return null;
        setState(next);
        setErrorCode(said => promisesReadAgain(said) ? "" : said);
        return next;
      }, (error: unknown) => {
        if (operationRef.current === controller && !controller.signal.aborted) setErrorCode(userErrorText(error, t("topBar:shareLoadFailed")));
        return null;
      });
    };
    const whole = (state: PublicMutationState | null) => state?.permissionsNextCursor === null ? state : null;
    const after = notice === "access" ? going : null;
    const controller = after?.controller ?? new AbortController();
    if (!after) {
      operationRef.current?.abort();
      operationRef.current = controller;
    }
    const landed = after ? after.landed.then((state) => read(controller, whole(state ?? stateRef.current)))
      : read(controller, whole(stateRef.current));
    reading.current = { controller, landed };
    void landed.finally(() => {
      if (reading.current?.landed !== landed) return;
      reading.current = null;
      if (operationRef.current === controller) {
        operationRef.current = null;
        setLoading(false);
      }
    });
  }, [page.id, session.user.id, loadAttempt, readAgain.uncertain, readAgain.sharing, readAgain.access]);

  // A refusal the grey note above already explains says so once, by turning
  // that note red.
  const policyRefused = Boolean(state?.canManage !== false && (state?.guestsAllowed === false || state?.externalEmailAllowed === false)
    && errorCode === t("topBar:sharingSecurityBlocked"));

  // A change refused says why in the window (ShareErrorLine); one from the site's address row says so of the address.
  async function runMutation(
    input: Omit<PublicMutationInput, "requestId" | "expectedRevision"> | InheritanceRequest,
    successMessage?: string, change: Pick<ShareChangeKind, "address"> = {},
  ): Promise<MutationOutcome> {
    const current = stateRef.current;
    if (!current || busy) return "failed";
    const controller = new AbortController();
    operationRef.current?.abort();
    operationRef.current = controller;
    const pageID = page.id;
    const userID = session.user.id;
    setLoading(false);
    setBusy(true);
    setErrorCode("");
    site.setFieldErrors({});
    setErrorAt(errorAtRef.current);
    try {
      const onWindow = (next: PublicMutationState) => {
        if (operationRef.current !== controller) return;
        if (!controller.signal.aborted) setState(next);
      };
      const result = "inheritance" in input
        ? await publicMutationService.shareInheritance(session, page.id,
          { ...input.inheritance, expectedRevision: current.revision }, controller.signal, onWindow)
        : "agentGrantScope" in input
          ? await publicMutationService.agentGrantScope(session, page.id,
            { scope: input.agentGrantScope, expectedRevision: current.revision }, controller.signal, onWindow)
        : await publicMutationService.mutate(session, subject,
          { ...input, requestId: newId(), expectedRevision: current.revision }, controller.signal, onWindow);
      if (operationRef.current !== controller) return "failed";
      if (controller.signal.aborted || page.id !== pageID || session.user.id !== userID) return "failed";
      setState(result.state);
      alreadyHas.current = (result as { alreadyHas?: PublicMutationOtherAccess }).alreadyHas;
      window.dispatchEvent(new Event(PUBLIC_CONTENT_CHANGED_EVENT));
      tellShareEditedPage(pageID, input, current, userID);
      if (successMessage) onStatus(successMessage, "default");
      return "succeeded";
    } catch (error: unknown) {
      if (operationRef.current !== controller || controller.signal.aborted) return "failed";
      setErrorCode(shareErrorText(error, t, { ...change, action: "action" in input ? input.action : undefined }));
      site.setFieldErrors(shareFieldErrors(error, t));
      invite.noteRefusal(error, input);
      // A change sent without the server's answer isn't read back now: that
      // read waits on the same network, and the window stayed locked under
      // its words. It is read again once the server answers.
      if (isUncertainWrite(error)) return "failed";
      try {
        const recovered = await publicMutationService.state(session, subject, controller.signal);
        if (operationRef.current !== controller || controller.signal.aborted) return "failed";
        if (page.id !== pageID || session.user.id !== userID) return "failed";
        setState(recovered.state);
        return "recovered";
      } catch {
        return "failed";
      }
    } finally {
      if (operationRef.current === controller) {
        operationRef.current = null;
        setBusy(false);
        keepFocusInDialog();
      }
    }
  }

  // A button the change disabled or replaced took the focus with it; the
  // dialog keeps it, so Escape still closes it. A menu the change opened
  // (choosing "모든 사용자" opens its role menu) keeps it: menus are drawn
  // outside the dialog. A field marked data-focus-leaves that the change put away
  // leaves the keys on the page, as the modal's focus keeper does (TopBarSitePublished).
  function keepFocusInDialog() {
    const held = document.activeElement;
    requestAnimationFrame(() => {
      const dialog = dialogRef.current, active = document.activeElement;
      if (!dialog || dialog.contains(active) || active?.closest("[data-native-menu]")) return;
      if (held && !held.isConnected && held.closest("[data-focus-leaves]")) return;
      dialog.focus({ preventScroll: true });
    });
  }

  function closeNow() {
    const controller = operationRef.current;
    if (controller) controller.abort();
    operationRef.current = null;
    onClose();
  }

  // Closing with an invite not yet sent asks first: "예" drops it; "취소" gives the keys back where they
  // were (confirmAction) — the field after Escape in it, nothing after a press outside or on 공유. Chosen people, a message or a refused address make
  // a draft; words typed in the field alone close at once.
  function close() {
    if (!invite.unsent) {
      closeNow();
      return;
    }
    void askDiscardInvite(t).then(discard => { if (discard) closeNow(); });
  }

  // A phone's link goes to the device's share window (shareThroughDevice.ts); refused there, it is copied.
  async function sendLink(target: "web" | "page", value: string) { if (!sharesThroughDevice() || !(await shareThroughDevice(value))) await copyLink(target, value); }
  async function copyLink(target: "web" | "site" | "page", value: string) {
    if (!value || !(await copyText(value, clipboardBounds))) {
      onStatus(t("topBar:toast.couldntCopyLink"), "error");
      return;
    }
    setCopied(target);
    // The page's own address says who can open it, as the top bar's copy does; a web link only that it was copied.
    if (target === "page") { notifyPageLinkCopied(); return; }
    onStatus(target === "site" ? t("siteBuilder:copied") : t("topBar:copiedLink"), "default");
  }

  async function removePermission(permission: PublicMutationPermission) {
    const other = permission.otherAccess;
    // Taking a share away from someone who still opens the page another way says so first
    // (an untitled database above as "새 데이터베이스", shareParentTitle); else it just goes, its row leaving the list
    // with no notice after it.
    if (other) {
      const source = other.source === "teamspace" ? isClosedName(other.label) ? shareTeamspaceName(other.label) : t("topBar:otherAccessTeamspace", { name: other.label })
        : other.source === "page" ? shareParentTitle({ title: other.label, database: other.database })
        : other.label ? t("topBar:everyoneInWorkspace", { name: other.label }) : untitled;
      const remove = await confirmAction({
        message: [t("topBar:otherAccessWarning"), t("topBar:otherAccessSource", { source }),
          t("topBar:otherAccessRole", { role: sharePermissionLabel(other.role, t) })].join("\n"),
        confirmLabel: t("topBar:removeConfirm"), danger: true,
      });
      if (!remove) return;
    }
    void runMutation({ action: "remove_permission", permissionId: permission.id });
  }

  const { changeInherited, changeTeamspaceRole, changeInheritedWeb, inheritedWebRole, relinkSharing, changeInheritedWorkspace,
    lowersInheritedWorkspace, takeInheritedWorkspaceOff, changePrivateOwner, leaveSiteAbove } = useShareInheritanceActions({ stateRef, runMutation, t });
  // A change's words go under the row it was made on (a person's, or the
  // general access row), not to the window's end.
  async function changeAt<T>(where: string, change: () => Promise<T>) {
    errorAtRef.current = where;
    try {
      return await change();
    } finally {
      errorAtRef.current = "";
    }
  }

  function updatePermission(permission: PublicMutationPermission, role: PublicMutationRole, createPages?: boolean) {
    void changeAt(`permission:${permission.id}`, async () => {
      // Lowered under what a page above gives them, they have that, their row there: said, or the row only went.
      if (await runMutation({ action: "update_permission", permissionId: permission.id, role, ...(createPages === undefined ? {} : { createPages }) }) === "succeeded"
        && alreadyHas.current && !stateRef.current?.permissions.some(({ id }) => id === permission.id)) {
        onStatus(alreadyHasWords([{ label: permission.principalLabel, has: alreadyHas.current }], t), "default");
      }
    });
  }

  // Letting everyone in the workspace make pages in a database is of its own share to them, at the role they have; one
  // made for that alone, over what an open teamspace or a page above gives, goes as it is turned off.
  function updateWorkspacePages(makes: boolean) {
    const current = stateRef.current, own = current?.workspacePermission;
    const above = [current?.teamspace?.openRole, current?.workspaceInheritedRole].reduce((most, role) => Math.max(most, shareRoleRank(role)), 0);
    const role = own && shareRoleRank(own.role) >= above ? own.role
      : [current?.teamspace?.openRole, current?.workspaceInheritedRole].find(given => shareRoleRank(given) === above) as PublicMutationRole | undefined;
    if (!current || !role) return;
    void changeAt<unknown>("general", () => !makes && own && !own.hideFromSearch && shareRoleRank(own.role) <= above
      ? runMutation({ action: "remove_permission", permissionId: own.id })
      : runMutation({ action: "grant_permission", principalType: "workspace", principalId: current.workspaceId, role, createPages: makes }));
  }

  const updateGeneralAccess = (change: GeneralAccessChange) => changeAt("general", () => changeGeneralAccess(change));

  // The workspace's row and the web's are each the page's own: choosing one adds it and leaves the other as set, a
  // row's "제거" takes it alone off and "초대받은 사용자만" takes both off.
  async function changeGeneralAccess(change: GeneralAccessChange) {
    // An expired link turned on again has no end until one is chosen.
    if (change === "web") return await runMutation({ action: "set_web_sharing", enabled: true,
      expiresAt: stateRef.current?.webLinkExpiredAt ? "" : expiryYetToCome(stateRef.current?.shareLink?.expiresAt) }) === "succeeded";
    if (change === "workspace") return await runMutation({ action: "grant_permission", principalType: "workspace",
      principalId: stateRef.current?.workspaceId ?? "", role: stateRef.current?.workspacePermission?.role ?? publicMutationRoles.fullAccess }) === "succeeded";
    // Everyone in the workspace by an open teamspace or a page above goes first, once asked: it unlinks the page.
    if (change !== "noWeb" && !await takeInheritedWorkspaceOff()) return false;
    if (change !== "noWorkspace") {
      if (inheritedWebRole() && !await changeInheritedWeb("none")) return false;
      if (stateRef.current?.webSharingEnabled && await runMutation({ action: "set_web_sharing", enabled: false }) !== "succeeded") return false;
    }
    if (change === "noWeb") return true;
    const permission = stateRef.current?.workspacePermission;
    return !permission || await runMutation({ action: "remove_permission", permissionId: permission.id }) === "succeeded";
  }

  async function updateExpiry(expiresAt: string) {
    const inherited = inheritedWebRole();
    if (inherited && !await changeInheritedWeb(inherited as WebLinkRole)) return;
    await runMutation({
      action: "set_web_sharing",
      enabled: true,
      expiresAt,
    });
  }

  // Drawn from what was last heard, it answers at once; a change the server's newer sharing refuses is read again (runMutation).
  const controlsDisabled = busy || !state;
  const webLink = typeof window === "undefined" ? "" : webLinkHref(state);
  const { phone } = useSidebarLayout(true);
  const fill = publishSheetFill(phone, activeShareTab === "publish");
  const loadInheritedPeople = (pageAboveId: string) => publicMutationService.inheritedPeople(session, subject, pageAboveId);
  const invite = useShareInviteDraft({ session, pageId: page.id, subject, pageTop: page.parentId === "" || page.parentId === null,
    initialInvite, state, stateRef, setBusy, setErrorCode, runMutation, alreadyHas, loadInheritedPeople,
    onStatus, toast, phone, inputRef: inviteInputRef, t });

  const [returnFocusRef] = useState<RefObject<HTMLElement | null>>(() => { const asker = takePageShareOpener(page.id); return asker ? { current: asker } : anchorRef; });
  const [question] = useState(questionOverShare);
  useFocusBackFromQuestion(question, dialogRef);
  const placement = usePopoverPlacement(dialogRef, (size, viewport) => placeAround(
    popoverRectOf(anchorRef.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { align: "end", gap: 8 },
  ), [page.id], undefined, { kind: "dialog", searchKeys: "p-over", ...shareLayerUnder(question, close), modalOwned: () => [backdropRef.current],
    returnFocusRef, restoreFocus: true, onEscape: close });
  const { dialogProps } = useDialog({ "aria-label": t("topBar:shareDialog", { pageTitle: page.shareTitle || pageTitle(page, untitled) }) }, dialogRef);
  const privateTop = topOfPagesAbove(page, pages);

  const headHidden = ((invite.inviting && !phone) || advanced) && activeShareTab === "share";
  const tabs = (
      <Tabs selectedKey={activeShareTab} keyboardActivation="manual" className={fill.tabs}
        onSelectionChange={key => { setActiveShareTab(key as ShareTab); setErrorCode(""); }}>
        <TopBarShareHead phone={phone} hidden={headHidden}><TabList className={styles.shareTabs} data-share-tabs="true" aria-label={t("topBar:share")}
          style={headHidden ? { display: "none" } : undefined}>
          {(["share", "publish"] as ShareTab[]).map(tab => <Tab key={tab} id={tab} className={styles.shareTab}
            data-active={activeShareTab === tab ? "true" : undefined}>{t(tab === "share" ? "topBar:share" : "topBar:publish")}
            {/* A published page's "게시" carries a blue dot. */}
            {tab === "publish" && (state?.site?.published || state?.siteAbove) ? <span className={styles.shareTabDot} aria-hidden="true" /> : null}</Tab>)}
        </TabList></TopBarShareHead>
        <TabPanel id="share">
          <TopBarShareAccessPanel held={held} state={rules.state} currentUser={session.user} disabled={controlsDisabled} busy={busy} pageRowsFixed={subject !== page.id}
            visible={Boolean(placement)} policyRefused={policyRefused} loading={loading}
            inTrash={state?.inTrash === true && !restoring}
            dialogRef={dialogRef} {...invite.panel} onPermission={(permission, role) => updatePermission(permission, role)}
            onPermissionPages={(permission, makes) => updatePermission(permission, permission.role, makes)} onWorkspacePages={updateWorkspacePages}
            onInheritedPages={(person, createPages) => void runMutation({ action: "grant_permission", principalType: person.principalType,
              principalId: person.principalId, role: person.role, createPages })}
            onRemove={permission => void removePermission(permission)}
            onGeneralAccess={updateGeneralAccess} writeNote={{ at: errorAt, text: errorCode }} onWorkspaceRole={role => void changeAt<unknown>("general", () =>
              lowersInheritedWorkspace() && shareRoleRank(role) < shareRoleRank(state?.workspaceInheritedRole) ? changeInheritedWorkspace(role)
              : runMutation({ action: "grant_permission", principalType: "workspace", principalId: state?.workspaceId ?? "", role }))}
            onHideFromSearch={hideFromSearch => void changeAt<unknown>("general", () => lowersInheritedWorkspace()
              ? changeInheritedWorkspace((state?.workspaceInheritedRole || "view") as PublicMutationRole, hideFromSearch) : runMutation({ action: "grant_permission",
              principalType: "workspace", principalId: state?.workspaceId ?? "", role: state?.workspacePermission?.role || state?.teamspace?.openRole || "view", hideFromSearch }))}
            expiresAt={state?.shareLink?.expiresAt ?? ""} onExpiry={next => void changeAt("general", () => updateExpiry(next))}
            onWebRole={role => void changeAt<unknown>("general", () => inheritedWebRole() ? changeInheritedWeb(role) : runMutation({ action: "set_web_sharing",
              enabled: true, expiresAt: stateRef.current?.shareLink?.expiresAt ?? "", role }))}
            advanced={advanced} onAdvanced={setAdvanced} loadAgents={loadAgents} database={rules.database}
            onAgentGrantScope={scope => void runMutation({ agentGrantScope: scope })} pageRules={pageRules}
            propertyRules={PropertyRules && rules.database ? <PropertyRules session={session} workspaceId={page.workspaceId}
              pageId={page.id} databaseId={rules.databaseId} disabled={controlsDisabled} onCountChange={pageRules.countChanged} /> : null}
            onCopy={() => void sendLink(webLink ? "web" : "page", webLink || (pageUrl ?? absolutePageUrl(page.id)))}
            editRequest={canRequestEdit ? <TopBarEditRequest page={page} session={session} onStatus={onStatus} className={access.readStripRequest} /> : null}
            pageTitle={pageTitle(page, untitled)} subjectTitle={subject !== page.id ? page.shareTitle : undefined} privateTop={privateTop ? pageTitle(privateTop, untitled) : undefined}
            onPrivateOwnerRole={role => void changePrivateOwner(role, Boolean(page.parentId) && !stateRef.current?.shareUnlink)}
            onInheritedChange={(person, role, teamspace) => void changeInherited(person, role, teamspace)}
            onTeamspaceRole={(group, role) => void changeTeamspaceRole(group, role)}
            pageIcon={pageId => { const above = pages.find(candidate => candidate.id === pageId);
              return <PageIconGlyph page={{ icon: above?.icon ?? "", iconType: above?.iconType ?? "none", kind: above?.kind,
                hasContent: above?.hasContent, workspaceId: above?.workspaceId }} size={18} emojiBox={20} />; }}
            onParentDefaults={href => { close(); pushRoute(href); }} onRelink={() => void relinkSharing()}
            onLeave={close}
            // Said to whoever hands the link on: a reader can't change it, and has it from someone who could open it.
            addressHint={state?.canManage ? <LocalAddressHint session={session} address={webLink || (pageUrl ?? absolutePageUrl(page.id))} onLeave={close}
              className={phone ? `${styles.shareSecurityNote} ${sharePhoneStyles.note}` : styles.shareSecurityNote} /> : null}
            loadInheritedPeople={loadInheritedPeople} />
          {!invite.guestRequest && !policyRefused && !errorAt ? <ShareErrorLine text={errorCode} className={styles.shareError}>
            {!state && !loading ? <> <button type="button" className={access.readStripRequest} data-share-load-retry
              onClick={() => setLoadAttempt(value => value + 1)}>{t("common:retry")}</button></> : null}</ShareErrorLine> : null}
          {invite.linkedClosed}
        </TabPanel>
        <TabPanel id="publish" className={fill.panel}>
          <TopBarSharePublish held={held} site={site} state={state} session={session} page={page} pages={pages} untitled={untitled} busy={busy}
            onStatus={onStatus} onLeaveSite={() => void leaveSiteAbove()}
            controlsDisabled={controlsDisabled} copied={copied === "site"} errorCode={errorCode} setErrorCode={setErrorCode}
            onCopy={siteLink => void copyLink("site", siteLink)} runMutation={runMutation} inTrash={state?.inTrash === true && !restoring}
            onRestore={onRestore ? () => { setRestoring(true); void onRestore().then(ok => ok ? setLoadAttempt(value => value + 1) : setRestoring(false)); } : undefined}
            close={close} closeNow={closeNow} t={t} />
          {phone ? null : <ShareHelpFoot />}
        </TabPanel>
      </Tabs>
  );
  // A phone's share is the "공유 설정" sheet, "완료" at its right, its help's "?" at its left.
  if (phone) return (
    <PhoneSheet title={t("topBar:shareSettings")} label={t("topBar:shareDialog", { pageTitle: page.shareTitle || pageTitle(page, untitled) })} sheetRef={dialogRef}
      headEven start={<SharePhoneHelp />} onClose={close} action={{ label: t("common:actions.done"), onPress: close }} onKeyDown={routeOverlayKeyDown} bodyClassName={fill.body}
      data={{ "data-share-menu": "true", "data-share-phone-sheet": "", "data-access-loaded": state ? "true" : "false" }}>
      {/* A failure belongs to the tab it happened on; the sharing is read again as the server answers again. */}
      <div className={sharePhoneStyles.sheet}><SharePhoneOffline onBack={() => { if (!busy) setLoadAttempt(value => value + 1); }}>{tabs}</SharePhoneOffline></div>
    </PhoneSheet>
  );
  return createPortal(<>
    <Backdrop under="menu" ref={backdropRef} className={styles.menuBackdrop} style={{ ...popoverBackdropStyle(placement), ...underQuestion(question, 2) }} onClick={close} />
    <div {...dialogProps} id={id} ref={dialogRef} className={styles.shareMenu} aria-modal="true"
      style={{ ...popoverPlacementStyle(placement), ...underQuestion(question, 1), position: "fixed", insetInlineEnd: "auto", visibility: placement ? "visible" : "hidden" }}
      data-share-menu="true" data-access-loaded={state ? "true" : "false"} onKeyDown={routeOverlayKeyDown}>
      {/* A failure belongs to the tab it happened on. */}
      {tabs}
    </div>
  </>, document.body);
}
