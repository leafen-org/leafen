import { PersonAvatar } from "@/components/people/PersonAvatar";
import { ChevronRight, EnvelopeIcon } from "@/icons/leafen";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { api, LeafenApiError } from "@/api";
import { accessRequestErrorCodes, type AccessRequest } from "@/accessRequestWire.generated";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session, Workspace } from "@/types";
import { readEveryWindow } from "@/lib/listWindows";
import { NativeTab, useNativeTabs } from "@/lib/nativeTabs";
import { listAppRequests } from "@/components/admin/administratorAppsApi";
import styles from "./SettingsItemRows.module.css";
import tabStyles from "./WorkspaceAnalytics.module.css";
import requestStyles from "./WorkspaceRequests.module.css";
import { ListNotice } from "./SettingsRowNotice";
import { displayDateTime } from "@/lib/displayDate";
import { activeDateLocale, shortTimeFields } from "@/lib/i18n";
import { onNoticeArrival } from "@/lib/noticeArrivals";
import { useListHoldUnderPointer } from "@/lib/listHoldUnderPointer";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";
import { listedPageNameKind } from "../../lib/pageTitle";
import { usePageNames } from "@/lib/pageNames";
import { useProductPages } from "@/components/product/productPagesContext";
import { TopBarSharePermissionPicker } from "@/components/page/TopBarSharePermissionPicker";
import { accessRequestApprovalRole } from "@/lib/accessRequestApproval";
import type { PublicMutationRole } from "@/publicMutationWire.generated";
import { useApprovedRequestToast } from "./useInvitationToast";
import { useProductToast } from "@/lib/productToast";
import { WorkspaceRequestReviewDialog } from "./WorkspaceRequestReviewDialog";

type RequestsTab = "all" | "controls";

// Stands in a request's sentence where the one who asks is named, to find
// their name there in any language (a private-use letter no name holds).
const ASKER_MARK = "\uE000";

/** When a request came: "오늘, 오후 3:05", "어제, …", else the day and time. */
function requestTime(at: number, t: (key: string, options?: Record<string, unknown>) => string) {
  const date = new Date(at);
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  const time = date.toLocaleTimeString(activeDateLocale(), shortTimeFields());
  if (date.toDateString() === today.toDateString()) return t("requestTimeToday", { time });
  if (date.toDateString() === yesterday.toDateString()) return t("requestTimeYesterday", { time });
  return displayDateTime(at);
}

/**
 * "요청": the tabs
 * "모든 요청" and "제어". 모든 요청 lists by kind — Leafen has only members'
 * requests — with
 * how many wait at the right: a guest's for membership, a member's to add
 * someone or a guest, and a page's from people the page may be shared with,
 * each approved or declined, and the person's own still waiting. 제어 holds
 * who may invite whom ("게스트와 멤버 초대하기"), the security settings'
 * own rows (controls). A guest's page request is listed here too, for
 * those who may decide it, beside the inbox.
 */
export function WorkspaceRequestsSection({ session, workspace, controls, onOpenApps, touchTab = false, onOpenSecurity }: {
  session: Session;
  workspace: Workspace;
  /**
   * The 멤버 page's "요청" tab of a wider touch screen: no tabs of its own, a
   * grey note sending who-may-ask to the security settings, "요청" over the
   * list, and an empty list's words in a ringed box.
   */
  touchTab?: boolean;
  /** Opens the security settings, from the touch tab's note. */
  onOpenSecurity?: () => void;
  /** Who may invite whom, for those who may see the security settings. */
  controls?: ReactNode;
  /**
   * Opens the server's apps, where a server administrator handles the
   * requests to install an app; the waiting ones are counted here so this
   * list doesn't read as empty while they wait.
   */
  onOpenApps?: () => void;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation("workspaceSettingsDialog");
  // A page the reader's list holds is named as it is there, by its kind when untitled.
  const pages = useProductPages()?.pages;
  const [requests, setRequests] = useState<AccessRequest[] | null>(null);
  const [appRequests, setAppRequests] = useState({ count: 0, more: false });
  const [error, setError] = useState("");
  // A failed read of the list, said in its loading line's place with a way to
  // read it again; an approval or decline that failed is `error`.
  const [readFailed, setReadFailed] = useState("");
  const [busy, setBusy] = useState("");
  const [tab, setTab] = useState<RequestsTab>("all");
  const tabsRef = useRef<HTMLDivElement>(null);
  const typesRef = useRef<HTMLDivElement>(null);
  const tabs = useNativeTabs<RequestsTab>({
    tabs: [{ key: "all", text: t("requestsTabAll") }, ...(controls ? [{ key: "controls" as const, text: t("requestsTabControls") }] : [])],
    selected: tab, onSelect: setTab, label: t("navRequests"), listRef: tabsRef,
  });
  const types = useNativeTabs<"members">({
    tabs: [{ key: "members", text: t("requestsTypeMembers") }],
    selected: "members", onSelect: () => undefined, label: t("requestsTypesLabel"), listRef: typesRef,
  });
  const appsShown = Boolean(onOpenApps);

  useEffect(() => {
    if (!appsShown) return undefined;
    const controller = new AbortController();
    listAppRequests(session, "", controller.signal).then(
      (list) => { if (!controller.signal.aborted) setAppRequests({ count: list.requests.length, more: Boolean(list.nextCursor) }); },
      () => undefined,
    );
    return () => controller.abort();
  }, [appsShown, session]);

  // A read asked for from outside (`again`, which asks it once more) waits
  // while a pointer rests on the list, as the inbox's (lib/listHoldUnderPointer.ts).
  const { bind: listHold, settle } = useListHoldUnderPointer();
  const load = useCallback(async (signal?: AbortSignal, again?: () => void) => {
    try {
      const list = await readEveryWindow(async (cursor) => {
        const page = await api.listAccessRequests(session, workspace.id, signal, cursor);
        return { items: page.requests, nextCursor: page.nextCursor };
      }, signal);
      if (signal?.aborted) return;
      const show = () => { setRequests(list); setReadFailed(""); };
      if (again) settle(show, again);
      else show();
    } catch (failure) {
      if (!signal?.aborted) setReadFailed(settingsErrorMessage(failure, t("requestsLoadFailed")));
    }
  }, [session, settle, t, workspace.id]);
  const readFromOutside = useCallback(function again() { void load(undefined, again); }, [load]);
  const readAgain = () => { setReadFailed(""); void load(); };

  useEffect(() => {
    setRequests(null);
    setError("");
    setReadFailed("");
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [load]);

  // The list follows while it is open, as the members' does (2026-10-27: the
  // people settings' waiting lists stayed as first read): a request decided
  // elsewhere changes who is here, which the change check says, and one that
  // comes reaches the person as a notice.
  const accessRevision = useAccessRevision();
  const seenAccessRevision = useRef(accessRevision);
  useEffect(() => {
    if (seenAccessRevision.current === accessRevision) return undefined;
    seenAccessRevision.current = accessRevision;
    const controller = new AbortController();
    void load(controller.signal, readFromOutside);
    return () => controller.abort();
  }, [accessRevision, load, readFromOutside]);
  useEffect(() => onNoticeArrival((workspaceId) => {
    if (workspaceId === workspace.id) readFromOutside();
  }), [readFromOutside, workspace.id]);

  // A page's request approves with the role its row shows, as its inbox row does (accessRequestApprovalRole).
  const [roles, setRoles] = useState<Record<string, PublicMutationRole>>({});
  const approvalRole = (request: AccessRequest) => roles[request.id] ?? accessRequestApprovalRole(request);

  // The request a row's "검토" opened, answered in its window (WorkspaceRequestReviewDialog).
  const [reviewing, setReviewing] = useState("");
  const reviewed = requests?.find(({ id }) => id === reviewing) ?? null;
  const approvedToast = useApprovedRequestToast(session);
  const { notify } = useProductToast();
  async function decide(request: AccessRequest, approve: boolean) {
    if (busy) return;
    setBusy(request.id);
    setError("");
    try {
      const decided = await api.decideAccessRequest(session, request.id, approve,
        approve && request.kind === "page" ? approvalRole(request) as Exclude<PublicMutationRole, "content_edit"> : undefined);
      setReviewing("");
      // An address a member asked to add, approved, says what adding it directly says: on a server without mail, the
      // link to hand on; any other answer says what was done, the row having left the list.
      if (approve && decided?.kind === "member" && decided.invited) void approvedToast(decided);
      else notify(t(approve ? "requestApprovedNotice" : "requestDeclinedNotice"));
    } catch (failure) {
      if (failure instanceof LeafenApiError && failure.code === accessRequestErrorCodes.decided) setReviewing("");
      else setError(settingsErrorMessage(failure, t("requestDecideFailed")));
    }
    await load();
    setBusy("");
  }

  // In each kind's own words, naming who asks as `name`.
  function describe(request: AccessRequest, name = request.requesterName) {
    const page = pageNames.listed(pages?.find(({ id }) => id === request.pageId), request.pageTitle, undefined,
      listedPageNameKind(request));
    if (request.kind === "membership") return t("requestMembershipText", { name });
    if (request.kind === "member") return t("requestMemberText", { name, email: request.principalLabel });
    if (request.kind === "guest") {
      return t("requestGuestText", { name, guest: request.principalLabel, page, role: t(`requestRole_${request.role}`) });
    }
    return t(`requestPage_${request.role}`, { name, page });
  }
  // A row's sentence is grey with the one who asks in the default ink at
  // 500, wherever the language puts their name; its review window's is grey
  // throughout under their name as its title.
  function rowSentence(request: AccessRequest) {
    const [before, ...after] = describe(request, ASKER_MARK).split(ASKER_MARK);
    return <span className={requestStyles.sentence}>
      {before}{after.length ? <span className={requestStyles.requester}>{request.requesterName}</span> : null}{after.join(request.requesterName)}
    </span>;
  }

  // Every request listed waits, one's own too.
  const waiting = requests?.length ?? 0;
  // A row opens its review (WorkspaceRequestReviewDialog), by a press or Enter; one's own waits as words.
  const rows = requests?.map((request) => {
    const body = <>
      <PersonAvatar userId={request.requesterId} name={request.requesterName} size={36} />
      <span className={`${styles.text} ${requestStyles.rowText}`}>
        {rowSentence(request)}
        {/* Why they ask, when they said (a membership request's "메시지 추가"). */}
        {request.message ? <q className={requestStyles.message} data-access-request-message>{request.message}</q> : null}
        <span>{requestTime(request.createdAt, t)}</span>
      </span>
    </>;
    return request.mine ? (
      <div key={request.id} className={requestStyles.row} data-access-request={request.kind}>
        {body}
        <span className={styles.badge}>{t("requestMine")}</span>
      </div>
    ) : (
      <button key={request.id} type="button" className={requestStyles.row} data-access-request={request.kind} data-request-review
        aria-haspopup="dialog" aria-expanded={reviewing === request.id} onClick={() => { setError(""); setReviewing(request.id); }}>
        {body}
        <span className={requestStyles.reviewChip} aria-hidden="true">{t("requestReview")}</span>
      </button>
    );
  });
  const reviewWindow = reviewed && !reviewed.mine ? (
    <WorkspaceRequestReviewDialog title={reviewed.requesterName} sentence={describe(reviewed)} message={reviewed.message || undefined}
      received={requestTime(reviewed.createdAt, t)} busy={Boolean(busy)} error={error || undefined}
      role={reviewed.kind === "page" ? (
        <span data-access-request-role={approvalRole(reviewed)}>
          <TopBarSharePermissionPicker value={approvalRole(reviewed)} disabled={Boolean(busy)}
            onChange={(next) => { if (next !== "none") setRoles((current) => ({ ...current, [reviewed.id]: next })); }} />
        </span>
      ) : undefined}
      onDecide={(approve) => void decide(reviewed, approve)} onClose={() => { setReviewing(""); setError(""); }} />
  ) : null;
  const appRow = onOpenApps && appRequests.count ? (
    <button type="button" className={`${styles.row} ${styles.linkRow}`} data-requests-apps onClick={onOpenApps}>
      <span className={styles.text}>
        {t(appRequests.more ? "requestsAppRowMore" : "requestsAppRow", { count: appRequests.count })}
        <span>{t("requestsAppRowDescription")}</span>
      </span>
      <ChevronRight size="small" aria-hidden="true" />
    </button>
  ) : null;
  if (touchTab) return (
    <div className={requestStyles.touchTab} data-workspace-requests="touch" {...listHold}>
      {onOpenSecurity ? <div className={requestStyles.securityNote} data-requests-security-note>
        <EnvelopeIcon size="regular" aria-hidden="true" />
        <span><Trans t={t} i18nKey="requestsTouchSecurityNote" components={{ b: <b /> }} /></span>
        <button type="button" onClick={onOpenSecurity} data-requests-security-open>
          <Trans t={t} i18nKey="requestsTouchSecurityOpen" components={{ b: <b /> }} />
        </button>
      </div> : null}
      <div className={requestStyles.touchHeading}>{t("navRequests")}</div>
      {error && !reviewWindow ? <ListNotice role="alert">{error}</ListNotice> : null}
      {readFailed ? <ListNotice role="alert" onRetry={readAgain} data-requests-read-failed>{readFailed}</ListNotice> : null}
      {requests === null ? (readFailed ? null : <div className={requestStyles.touchEmpty} role="status">{t("requestsLoading")}</div>)
        : requests.length === 0 && !appRequests.count ? <div className={requestStyles.touchEmpty} data-requests-empty>
          <EnvelopeIcon size="regular" aria-hidden="true" />{t("requestsTouchEmpty")}
        </div> : <>{rows}{appRow}</>}
      {reviewWindow}
    </div>
  );
  return (
    <div data-workspace-requests>
      <div {...tabs.tabListProps} ref={tabsRef} className={tabStyles.tabs}>
        <NativeTab state={tabs.state} tabKey="all" className={tabStyles.tab} data-requests-tab="all">{t("requestsTabAll")}</NativeTab>
        {controls ? <NativeTab state={tabs.state} tabKey="controls" className={tabStyles.tab} data-requests-tab="controls">
          {t("requestsTabControls")}
        </NativeTab> : null}
      </div>
      {tab === "controls" && controls ? (
        <div role="tabpanel" className={requestStyles.panel} data-requests-controls>
          <div className={requestStyles.heading}>{t("requestsControlsTitle")}</div>
          {controls}
        </div>
      ) : (
        <div role="tabpanel" className={requestStyles.panel} {...listHold}>
          <div className={requestStyles.typeBar}>
            <div {...types.tabListProps} ref={typesRef} className={tabStyles.tabs}>
              <NativeTab state={types.state} tabKey="members" className={tabStyles.tab}>{t("requestsTypeMembers")}</NativeTab>
            </div>
            {requests ? <span className={requestStyles.count} data-requests-count>
              {waiting ? t("requestsPendingCount", { count: waiting }) : t("requestsNothingPending")}
            </span> : null}
          </div>
          {error && !reviewWindow ? <ListNotice role="alert">{error}</ListNotice> : null}
          {readFailed ? <ListNotice role="alert" onRetry={readAgain} data-requests-read-failed>{readFailed}</ListNotice> : null}
          {requests === null ? (readFailed ? null : (
            <div className={requestStyles.empty} role="status">{t("requestsLoading")}</div>
          )) : requests.length === 0 && !appRequests.count ? (
            <div className={requestStyles.empty} data-requests-empty>{t("requestsEmpty")}</div>
          ) : rows}
          {appRow}
        </div>
      )}
      {reviewWindow}
    </div>
  );
}
