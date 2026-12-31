import { SwitchMark } from "@/components/Switch";
import { Fragment, useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { userErrorText, writeUncertainMark } from "@/lib/settingsErrors";

import type {
  EnterpriseOperationContext,
  EnterpriseSettingsService,
} from "@/lib/enterpriseSettingsAdapter";
import { enterpriseOperationContext } from "@/lib/enterpriseSettingsAdapter";
import { useAppPlatformAvailable } from "@/lib/appPlatformAvailability";
import type { OrganizationSharingSecurityPolicy } from "@/organizationWire.generated";
import { organizationModule } from "@/lib/organizationModule";
import { NativeTab, useNativeTabs } from "@/lib/nativeTabs";
import { sentenceGap } from "@/lib/sentenceGap";
import { styles } from "./workspaceSettingsOverviewStyles";
import analyticsStyles from "./WorkspaceAnalytics.module.css";
import tabStyles from "./WorkspaceSharingSecurity.module.css";
import { AppSelect } from "@/components/AppSelect";
import { mayReopenPublicContent } from "./publicReopeningQuestion";
import { saveSharingSecurityChange } from "@/lib/sharingSecurityTurns";
import {
  GUEST_INVITERS, guestInvitersOf, MEMBER_ADDERS, MEMBERSHIP_ASKERS, RESTRICTED_PAGE_ADDERS, RESTRICTED_TEAMSPACE_ADDERS,
} from "./inviteChoices";

// 보안's tabs: 일반 — public sharing, copies to other
// workspaces and exports, each a "비활성화" switch (Leafen's view links and
// user HTML follow); 멤버 및 게스트 — who invites whom; 데이터 보존 — how long
// the trash keeps pages. There is no "워크스페이스 섹션 편집 제한" and no
// support access.
type SecurityTab = "general" | "members" | "retention";
const SECURITY_TABS: readonly SecurityTab[] = ["general", "members", "retention"];
const SECURITY_TAB_LABELS: Record<SecurityTab, string> = {
  general: "securityTabGeneral", members: "membersGuestsTitle", retention: "securityTabRetention",
};
/** The tab 보안 shows again when it opens, as last left. */
let lastSecurityTab: SecurityTab = "general";
/** Has 보안 open next at 멤버 및 게스트, for a screen that leads to who invites whom. */
export function openSecurityAtMembers() {
  lastSecurityTab = "members";
}

type SharingPolicyKey = keyof Pick<OrganizationSharingSecurityPolicy,
  | "publicWebSharing"
  | "externalEmailSharing"
  | "guestAccess"
  | "exports"
  | "crossWorkspaceCopies"
>;

// Who invites whom: who may
// invite guests to pages, who may add members — the workspace's owners, or
// any member with an owner's approval — and whether people outside the
// workspace may ask for its pages. A member's request waits in "요청".
type InvitePolicy = Pick<OrganizationSharingSecurityPolicy, "guestInvites" | "guestInviteRequests" | "memberAdds" | "pageAccessRequests"
  | "membershipRequests" | "restrictedTeamspaceAdds" | "restrictedPageAdds" | "pendingGuestPrivatePages" | "restrictedPrivatePages">;

// User HTML: uploaded HTML files and "HTML" blocks drawn in a frame
// with no origin, which an organization can turn off; only a build with the
// app platform has them.

// View links, which an agent opens a page through to see it:
// whether people make them, how long one lasts at most, whether each opens
// once, and whether one may open without its secret.
type ViewLinkPolicy = Pick<OrganizationSharingSecurityPolicy,
  "viewLinks" | "viewLinkMaxSeconds" | "viewLinkSingleUseOnly" | "viewLinkWithoutSecret">;

const viewLinkLifetimes = [600, 1800, 3600] as const;

// How long after a read of what changed elsewhere failed it is read again.
const FOLLOW_AGAIN_MS = 4_000;

export function WorkspaceSharingSecurity({
  canManageSecurity,
  isCurrent,
  onSaved,
  organizationId,
  organizationName,
  policy,
  versionNow = 0,
  requestGeneration,
  service,
  sessionIdentity,
  signal,
  snapshotIdentity,
  ownerControls,
  deletedPages,
  membersOnly = false,
  onOpenRequests,
}: {
  canManageSecurity: boolean;
  isCurrent: (context: EnterpriseOperationContext) => boolean;
  /** The policy as it is saved now, changed here or elsewhere: what the window opens these rows with again. */
  onSaved: (policy: OrganizationSharingSecurityPolicy) => void;
  organizationId: string;
  /** The organization the policy is of, whose every workspace it rules. */
  organizationName: string;
  policy: OrganizationSharingSecurityPolicy;
  /** The organization's policy version as the window last asked: past the one shown, another changed something. */
  versionNow?: number;
  requestGeneration: number;
  service: EnterpriseSettingsService;
  sessionIdentity: string;
  signal: AbortSignal;
  snapshotIdentity: string;
  /** The organization owner's controls the organization module adds here. */
  ownerControls?: ReactNode;
  /** The workspace owner's list of pages deleted for good, under 데이터 보존. */
  deletedPages?: ReactNode;
  /**
   * Only who invites whom, without the tabs, as 요청's "제어" shows it: the
   * same rows.
   */
  membersOnly?: boolean;
  /** Opens 요청's list of what waits, which the rows about asking lead to. */
  onOpenRequests?: () => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [current, setCurrent] = useState(policy);
  const [busy, setBusy] = useState<SharingPolicyKey | keyof InvitePolicy | keyof ViewLinkPolicy | "userHtml" | "">("");
  const appPlatform = useAppPlatformAvailable();
  // The tab stays through the reload a saved setting asks for (2026-11-05: a
  // switch on 멤버 및 게스트 went back to 일반).
  const [chosenTab, setTabState] = useState<SecurityTab>(() => lastSecurityTab);
  const tab: SecurityTab = membersOnly ? "members" : chosenTab;
  const setTab = (next: SecurityTab) => {
    lastSecurityTab = next;
    setTabState(next);
    setSaid(null);
  };
  const tabListRef = useRef<HTMLDivElement>(null);
  const tabList = useNativeTabs<SecurityTab>({
    tabs: SECURITY_TABS.map((item) => ({ key: item, text: t(SECURITY_TAB_LABELS[item]) })),
    selected: tab, onSelect: setTab, label: t("navSharingSecurity"), listRef: tabListRef,
  });
  const [said, setSaid] = useState<{ text: string; failed: boolean } | null>(null);
  // A change that wasn't saved is told under its own row, not above the
  // tabs: a box put in there moved every row down, and a second press went
  // to the switch below (2026-11-06, on a network that stopped).
  // What is said stays until the next press: the rows read again after it don't take it away.
  const pressedRow = useRef("");
  const [saidRow, setSaidRow] = useState("");
  useEffect(() => {
    setCurrent(policy);
    setBusy("");
  }, [policy, snapshotIdentity]);
  useEffect(() => setSaid(null), [organizationId]);
  const context = useMemo(() => enterpriseOperationContext({
    sessionIdentity,
    organizationId,
    requestGeneration,
    snapshotIdentity,
    signal,
  }), [organizationId, requestGeneration, sessionIdentity, signal, snapshotIdentity]);

  // What another administrator, or another window, changed shows within seconds: a guest rule
  // turned off elsewhere stayed drawn on, and nothing said guests were shut out.
  useEffect(() => {
    if (busy || versionNow <= current.policyVersion) return;
    let ended = false, timer = 0;
    const follow = () => void service.readSharingSecurity(context).then((now) => {
      if (!ended) onSaved(now);
    }, () => { if (!ended) timer = window.setTimeout(follow, FOLLOW_AGAIN_MS); });
    follow();
    return () => { ended = true; window.clearTimeout(timer); };
  }, [busy, context, current.policyVersion, onSaved, service, versionNow]);

  const updateSharingSecurityPolicy = async (change: Partial<OrganizationSharingSecurityPolicy>) => {
    const key = Object.keys(change)[0] as SharingPolicyKey | keyof InvitePolicy | keyof ViewLinkPolicy | "userHtml";
    if (!canManageSecurity || busy || !isCurrent(context)) return;
    setBusy(key);
    setSaid(null);
    const say = (text: string, failed = true) => {
      setSaidRow(pressedRow.current);
      setSaid({ text, failed });
    };
    try {
      if (change.publicWebSharing) {
        const allowed = await mayReopenPublicContent(async () => {
          setBusy(key);
          const { publicContentKept } = await service.readSharingSecurity(context);
          // Free while the person is asked: locked, the switch says the server isn't answering (lib/switchTurns.ts).
          setBusy("");
          return publicContentKept;
        });
        if (!allowed || !isCurrent(context)) return;
        setBusy(key);
      }
      const turn = await saveSharingSecurityChange({
        policy: current,
        change,
        read: () => service.readSharingSecurity(context),
        write: (on, asked) => service.updateSharingSecurity(context, {
          expectedPolicyVersion: on.policyVersion,
          publicWebSharing: on.publicWebSharing,
          externalEmailSharing: on.externalEmailSharing,
          guestAccess: on.guestAccess,
          exports: on.exports,
          crossWorkspaceCopies: on.crossWorkspaceCopies,
          guestInvites: on.guestInvites,
          memberAdds: on.memberAdds,
          pageAccessRequests: on.pageAccessRequests,
          membershipRequests: on.membershipRequests,
          restrictedTeamspaceAdds: on.restrictedTeamspaceAdds,
          restrictedPageAdds: on.restrictedPageAdds,
          pendingGuestPrivatePages: on.pendingGuestPrivatePages,
          guestInviteRequests: on.guestInviteRequests,
          restrictedPrivatePages: on.restrictedPrivatePages,
          ...asked,
        }),
      });
      if (!isCurrent(context)) return;
      setCurrent(turn.policy);
      onSaved(turn.policy);
      if (turn.made === "elsewhere") say(t("settingsErrors:backend.changedElsewhereFirst"), false);
      if (turn.made === "no") say(t("settingsErrors:backend.changedElsewhere"));
    } catch (caught) {
      if (caught instanceof Error && caught.name === "AbortError") return;
      if (isCurrent(context)) say(userErrorText(caught, t("sharingSecuritySaveFailed")));
    } finally {
      if (isCurrent(context)) setBusy("");
    }
  };

  const disabled = !canManageSecurity || Boolean(busy);
  // A row with a switch: its
  // name and what it does on the left, the switch on the right.
  const saidMarks = said?.failed ? { role: "alert", ...writeUncertainMark(said.text) } : { role: "status", "data-tone": "neutral" };
  const rowError = (marker: string) => said?.text && saidRow === marker ? <div className={styles.notice} {...saidMarks}>{said.text}</div> : null;
  // The policy is the organization's: it rules every workspace of it, not the one the settings were opened from alone.
  // With more than one, each tab says so over its rows, and the rows that close something say how many they close it in.
  const workspaces = current.workspaceCount ?? policy.workspaceCount ?? 1;
  const reachId = useId();
  const reach = workspaces > 1
    ? <p id={reachId} className={tabStyles.reach} data-security-reach={workspaces}>{t("securityReach", { count: workspaces, organization: organizationName })}</p>
    : null;
  const closing = (words: string) => (workspaces > 1 ? t(`${words}Everywhere`, { count: workspaces }) : t(`${words}Description`));
  // A row marked "베타" carries the mark after its name.
  const switchRow = (marker: string, title: string, description: ReactNode, on: boolean, toggle: () => void, off = false, badge = "") => (<>
    <div className={styles.securityRow} data-security-row={marker}>
      <div className={styles.securityInstruction}>
        {badge ? <strong className={tabStyles.badged}>{title}<b className={tabStyles.badge}>{badge}</b></strong> : <strong>{title}</strong>}
        {description ? <span>{description}</span> : null}
      </div>
      <button type="button" role="switch" aria-checked={on} aria-label={title} aria-describedby={reach ? reachId : undefined} disabled={disabled || off}
        onClick={() => { pressedRow.current = marker; toggle(); }}>
        <SwitchMark on={on} />
      </button>
    </div>
    {rowError(marker)}
  </>);
  const sharingBlocks = Boolean(organizationModule()?.sharingBlocks);
  const restrictable = organizationModule()?.restrictMember !== undefined;
  // A row with a list of who may: its name and what it does on the left, the one chosen on the right.
  const pickRow = <Value extends string>(marker: string, title: string, description: ReactNode, value: Value,
    choices: Readonly<Record<Value, string>>, pick: (next: Value) => void, menuWidth?: number) => (<>
    <div className={styles.securityRow} data-security-row={marker}>
      <div className={styles.securityInstruction}><strong>{title}</strong><span>{description}</span></div>
      <AppSelect look="setting" menuWidth={menuWidth} aria-label={title} aria-describedby={reach ? reachId : undefined} value={value} disabled={disabled}
        onChange={(event) => { pressedRow.current = marker; pick(event.target.value as Value); }}>
        {Object.entries<string>(choices).map(([choice, words]) => <option key={choice} value={choice}>{t(words)}</option>)}
      </AppSelect>
    </div>
    {rowError(marker)}
  </>);
  // What a row lets people ask for waits in 요청, which the end of its words opens.
  const withRequests = (words: string) => <>
    {words}{onOpenRequests ? <>{sentenceGap(words)}<Trans t={t} i18nKey="requestControlSeeRequests" components={{
      requests: <button type="button" className={tabStyles.requestsLink} onClick={onOpenRequests} data-request-controls-open-requests />,
    }} /></> : null}
  </>;
  // Who invites whom: who may invite guests, add members and restricted members and ask to
  // become a member, each a list, then what people may ask for or make as switches. The restricted
  // members' rows and the waiting guests' show where the organization module offers those people. Its "업그레이드"
  // rows have no Leafen plan (WorkspaceRequestsSection).
  const requestControls = <div data-members-guests data-request-controls>
    {reach}
    {pickRow("guest-invites", t("whoInvitesGuestsLabel"), t("whoInvitesGuestsDescription"),
      guestInvitersOf(current.guestInvites, current.guestInviteRequests), GUEST_INVITERS,
      (next) => void updateSharingSecurityPolicy(next === "members" ? { guestInvites: "members" }
        : { guestInvites: "owners", guestInviteRequests: next === "approval" }), 300)}
    {pickRow("member-adds", t("whoAddsMembersLabel"), t("whoAddsMembersDescription"), current.memberAdds, MEMBER_ADDERS,
      (memberAdds) => void updateSharingSecurityPolicy({ memberAdds }), 300)}
    {restrictable ? <>
      {pickRow("restricted-teamspace-adds", t("restrictedTeamspaceAddsLabel"), t("restrictedAddsDescription"), current.restrictedTeamspaceAdds,
        RESTRICTED_TEAMSPACE_ADDERS, (restrictedTeamspaceAdds) => void updateSharingSecurityPolicy({ restrictedTeamspaceAdds }), 300)}
      {pickRow("restricted-page-adds", t("restrictedPageAddsLabel"), t("restrictedAddsDescription"), current.restrictedPageAdds,
        RESTRICTED_PAGE_ADDERS, (restrictedPageAdds) => void updateSharingSecurityPolicy({ restrictedPageAdds }), 300)}
    </> : null}
    {pickRow("membership-requests", t("whoAsksMembershipLabel"), withRequests(t("whoAsksMembershipDescription")), current.membershipRequests,
      MEMBERSHIP_ASKERS, (membershipRequests) => void updateSharingSecurityPolicy({ membershipRequests }))}
    {switchRow("page-access-requests", t("requestControlPageAccess"), withRequests(t("requestControlPageAccessDescription")), current.pageAccessRequests,
      () => void updateSharingSecurityPolicy({ pageAccessRequests: !current.pageAccessRequests }))}
    {restrictable ? <>
      {switchRow("pending-guest-private-pages", t("pendingGuestPrivatePagesLabel"), t("pendingGuestPrivatePagesDescription"),
        current.pendingGuestPrivatePages, () => void updateSharingSecurityPolicy({ pendingGuestPrivatePages: !current.pendingGuestPrivatePages }))}
      {switchRow("restricted-private-pages", t("restrictedPrivatePagesLabel"), t("restrictedPrivatePagesDescription"),
        current.restrictedPrivatePages, () => void updateSharingSecurityPolicy({ restrictedPrivatePages: !current.restrictedPrivatePages }), false, t("betaMark"))}
    </> : null}
  </div>;

  return (
    <section id={membersOnly ? undefined : "sharing-security"} className={styles.section}
      aria-label={membersOnly ? t("requestsControlsTitle") : t("navSharingSecurity")}>
      {membersOnly ? null : <div {...tabList.tabListProps} ref={tabListRef} className={analyticsStyles.tabs}>
        {SECURITY_TABS.map((item) => (
          <NativeTab key={item} state={tabList.state} tabKey={item} data-security-tab={item} className={analyticsStyles.tab}>
            {t(SECURITY_TAB_LABELS[item])}
          </NativeTab>
        ))}
      </div>}
      {said?.text && !saidRow ? <div className={styles.notice} {...saidMarks}>{said.text}</div> : null}
      <div className={membersOnly ? undefined : tabStyles.panel} data-security-panel={membersOnly ? undefined : tab} aria-busy={Boolean(busy)}>
        {tab === "general" ? <>
          {reach}
          {/* Blocking sharing outside the organization is the organization module's. */}
          {sharingBlocks ? <>
            {switchRow("public-web", t("disablePublicSharing"), closing("disablePublicSharing"), !current.publicWebSharing,
              () => void updateSharingSecurityPolicy({ publicWebSharing: !current.publicWebSharing }))}
            {switchRow("cross-workspace", t("disableCrossWorkspaceCopies"), closing("disableCrossWorkspaceCopies"), !current.crossWorkspaceCopies,
              () => void updateSharingSecurityPolicy({ crossWorkspaceCopies: !current.crossWorkspaceCopies }))}
            {switchRow("exports", t("disableExports"), closing("disableExports"), !current.exports,
              () => void updateSharingSecurityPolicy({ exports: !current.exports }))}
          </> : null}
          <div className={styles.organizationPolicyBlock} data-view-link-policy>
            <div className={styles.organizationSubhead}><span>{t("viewLinksTitle")}</span></div>
            {([["viewLinks", "viewLinksLabel"], ["viewLinkSingleUseOnly", "viewLinkSingleUseOnlyLabel"],
              ["viewLinkWithoutSecret", "viewLinkWithoutSecretLabel"]] as const).map(([key, label]) => (
              <Fragment key={key}>{switchRow(key, t(label), null, current[key],
                () => void updateSharingSecurityPolicy({ [key]: !current[key] }), key !== "viewLinks" && !current.viewLinks)}</Fragment>
            ))}
            <div className={styles.securityRow}>
              <div className={styles.securityInstruction}><strong>{t("viewLinkMaxSecondsLabel")}</strong></div>
              <AppSelect look="setting" aria-label={t("viewLinkMaxSecondsLabel")} value={current.viewLinkMaxSeconds} data-view-link-max-seconds
                disabled={disabled || !current.viewLinks}
                onChange={(event) => {
                  pressedRow.current = "view-link-max-seconds";
                  void updateSharingSecurityPolicy({ viewLinkMaxSeconds: Number(event.target.value) });
                }}>
                {viewLinkLifetimes.includes(current.viewLinkMaxSeconds as typeof viewLinkLifetimes[number]) ? null
                  : <option value={current.viewLinkMaxSeconds}>{t("viewLinkMinutes", { count: Math.round(current.viewLinkMaxSeconds / 60) })}</option>}
                {viewLinkLifetimes.map((seconds) => (
                  <option key={seconds} value={seconds}>{t("viewLinkMinutes", { count: seconds / 60 })}</option>
                ))}
              </AppSelect>
            </div>
            {rowError("view-link-max-seconds")}
          </div>
          {appPlatform ? (
            <div className={styles.organizationPolicyBlock} data-user-html-policy>
              <div className={styles.organizationSubhead}><span>{t("userHtmlTitle")}</span></div>
              {switchRow("user-html", t("userHtmlLabel"), t("userHtmlNote"), current.userHtml,
                () => void updateSharingSecurityPolicy({ userHtml: !current.userHtml }))}
            </div>
          ) : null}
        </> : tab === "members" ? (<>
          {requestControls}
          {/* Leafen's own rows after it: whether anyone outside comes in at all, and how members sign in. */}
          {membersOnly ? null : <div data-members-guests data-security-members>
            {sharingBlocks ? <>
              {switchRow("guests", t("guestAccessRow"), closing("guestAccessRow"), current.guestAccess,
                () => void updateSharingSecurityPolicy({ guestAccess: !current.guestAccess }))}
              {switchRow("external-email", t("externalEmailSharingRow"), closing("externalEmailSharingRow"), current.externalEmailSharing,
                () => void updateSharingSecurityPolicy({ externalEmailSharing: !current.externalEmailSharing }))}
            </> : null}
            {ownerControls ? <div className={tabStyles.ownerControls}>{ownerControls}</div> : null}
          </div>}
        </>) : (<>
          <div className={styles.securityRow} data-security-row="trash-retention">
            <div className={styles.securityInstruction}>
              <strong>{t("trashRetentionLabel")}</strong><span>{t("trashRetentionDescription")}</span>
            </div>
            <span className={tabStyles.fixedValue} data-row-end>{t("trashRetentionDays", { count: 30 })}</span>
          </div>
          <div className={styles.securityRow} data-security-row="deleted-page-retention">
            <div className={styles.securityInstruction}>
              <strong>{t("deletedPagesRetentionLabel")}</strong><span>{t("deletedPagesRetentionDescription")}</span>
            </div>
            <span className={tabStyles.fixedValue} data-row-end>{t("trashRetentionDays", { count: 30 })}</span>
          </div>
          {deletedPages}
        </>)}
      </div>
      {!canManageSecurity ? (
        <div className={styles.notice} data-tone="neutral">{t("orgSecurityAdminRequired")}</div>
      ) : null}
    </section>
  );
}
