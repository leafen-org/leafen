import { useCallback, useEffect, useRef, useState } from "react";
import i18next from "i18next";
import { errorField } from "@/lib/errorField";
import { changesMember, changeSubject, goesAgain, memberInHand } from "@/lib/organizationSettingsTurns";
import { useProductToast } from "@/lib/productToast";

import { settingsErrorMessage, userErrorToast } from "@/lib/settingsErrors";
import {
  loadOrganizationSettingsSnapshot,
  mutateOrganizationSettings,
  type OrganizationSettingsMutation,
} from "@/lib/workspaceOrganizationSettings";
import { loadWorkspaceOrganizationContext } from "@/lib/workspaceOrganizationContext";
import { readOrganizationSettingsMembers } from "@/organizationSettingsApi";
import { organizationErrorCodes } from "@/organizationWire.generated";
import type { Organization, OrganizationSettingsMember, OrganizationSettingsMutationResponse, OrganizationSettingsSnapshot } from "@/organizationWire.generated";
import type { Session, Workspace } from "@/types";
import { membersChanged } from "./useOrganizationMembers";

// How often the open 조직 settings ask whether the organization changed elsewhere.
const ORGANIZATION_CHANGE_CHECK_MS = 4_000;
// How many times a change goes again over another's that came first.
const CHANGE_TURNS = 3;

type OrganizationSettingsState = {
  continuing: boolean;
  contextKey: string;
  error: string;
  loading: boolean;
  mutating: boolean;
  organization: Organization | null;
  /** Reading again after a change, with the last snapshot still shown. */
  refreshing: boolean;
  requestGeneration: number;
  signal: AbortSignal | null;
  snapshot: OrganizationSettingsSnapshot | null;
  /** The read the snapshot came from: another one each time the settings are read again, not as a change made here shows in it. */
  snapshotRead: number;
};

/** Where the person stands in the organization — their role, admin roles and what they may do in it —, "" in none: the same while none of it changes. */
export function organizationStanding(organization: Organization | null) {
  return organization ? JSON.stringify([organization.id, organization.role, [...organization.adminRoles].sort(), organization.capabilities]) : "";
}

/** Whether what was last asked about says no more than what is held: its version moves with every rule and limit. */
const sameSeen = (held: { contextKey: string; organization: Organization } | null, contextKey: string, organization: Organization) => (
  held?.contextKey === contextKey && held.organization.policyVersion === organization.policyVersion
);

/** Whether the owner gave the member an admin role themselves: one they hold by a company group alone is listed as the group's. */
const givenAdminRole = (member: OrganizationSettingsMember) => member.adminRoles.some((role) => !member.groupAdminRoles.includes(role));

/** The member as the server has them now: from the settings read again, else found by the email or name their row showed. */
async function memberNow(session: Session, organizationId: string, snapshot: OrganizationSettingsSnapshot, id: string, seen: OrganizationSettingsMember | undefined, signal: AbortSignal) {
  const inHand = memberInHand(snapshot, id);
  if (inHand || !seen) return inHand;
  const { members } = await readOrganizationSettingsMembers(session, organizationId,
    { sort: "user", descending: false, query: seen.email || seen.displayName, locale: i18next.language }, signal);
  return members.find((member) => member.id === id) ?? null;
}

/**
 * The settings as a change leaves them, by what the server answered it,
 * until they are read again: the members it changed, those holding admin
 * roles, and a group that came whole. What was read past a first window is
 * the list's own to change (useOrganizationMembers, useOrganizationGroupMembers).
 */
function withAnswer(snapshot: OrganizationSettingsSnapshot, answer: OrganizationSettingsMutationResponse): OrganizationSettingsSnapshot {
  const holders = membersChanged(snapshot.adminRoleMembers, answer).filter(givenAdminRole);
  const gained = answer.members.filter((member) => givenAdminRole(member) && !holders.some((holder) => holder.id === member.id));
  const { group } = answer;
  return {
    ...snapshot,
    members: membersChanged(snapshot.members, answer),
    adminRoleMembers: gained.length ? [...holders, ...gained] : holders,
    adminGroups: answer.adminGroups ?? snapshot.adminGroups,
    groups: !group || group.membersNextCursor !== null ? snapshot.groups
      : snapshot.groups.map((held) => held.id === group.id && held.managedBy === group.managedBy && held.membersNextCursor === null ? group : held),
  };
}

export function useWorkspaceOrganizationSettings({
  active,
  view,
  errorFallback,
  changeFallback,
  session,
  workspace,
}: {
  active: boolean;
  /**
   * The settings item showing: each one reads again as it opens, as the
   * enterprise items do (2026-11-05: people SCIM added while 신원 was open
   * were missing from 조직 until the window opened again).
   */
  view: string;
  errorFallback: string;
  /** What a change that failed without words of its own says. */
  changeFallback: string;
  session: Session;
  workspace: Workspace;
}) {
  const sessionIdentity = JSON.stringify([session.user.id]);
  const contextKey = JSON.stringify([sessionIdentity, workspace.id, workspace.organizationId]);
  const openView = active ? view : "";
  const contextKeyRef = useRef(contextKey);
  const requestGeneration = useRef(0);
  const controllerRef = useRef<AbortController | null>(null);
  const snapshotIdentity = useRef("");
  if (contextKeyRef.current !== contextKey) {
    contextKeyRef.current = contextKey;
    requestGeneration.current += 1;
    snapshotIdentity.current = "";
  }
  const [refreshGeneration, setRefreshGeneration] = useState(0);
  // A change the server refused or couldn't make is said as a failure, with
  // its reason, over the settings, which stay shown; only a failed read
  // replaces them (error) — a failed owner passing read "Could not load
  // organization" over the whole page.
  const { notify } = useProductToast();
  const [state, setState] = useState<OrganizationSettingsState>({
    continuing: false,
    contextKey,
    error: "",
    loading: true,
    mutating: false,
    organization: null,
    refreshing: false,
    requestGeneration: requestGeneration.current,
    signal: null,
    snapshot: null,
    snapshotRead: 0,
  });

  useEffect(() => {
    const controller = new AbortController();
    controllerRef.current?.abort();
    controllerRef.current = controller;
    const generation = ++requestGeneration.current;
    snapshotIdentity.current = "";
    // Reading again in the same place keeps what's shown, its controls held,
    // so the settings stay where the person was (a change doesn't throw the
    // window back to its top); a new place starts empty.
    setState((current) => {
      const keep = current.contextKey === contextKey && current.snapshot !== null;
      return {
        continuing: false,
        contextKey,
        error: "",
        loading: !keep,
        mutating: false,
        organization: current.contextKey === contextKey ? current.organization : null,
        refreshing: keep,
        requestGeneration: generation,
        signal: controller.signal,
        snapshot: keep ? current.snapshot : null,
        snapshotRead: current.snapshotRead,
      };
    });
    const current = () => ({
      sessionIdentity,
      organizationId: workspace.organizationId,
      workspaceId: workspace.id,
      requestGeneration: generation,
    });
    const isCurrent = () => (
      !controller.signal.aborted
      && contextKeyRef.current === contextKey
      && requestGeneration.current === generation
    );
    void loadWorkspaceOrganizationContext(session, workspace.organizationId, controller.signal)
      .then(async (organization) => {
        if (!isCurrent()) return;
        if (!active || !organization?.capabilities?.canReadSettings) {
          setState({
            continuing: false,
            contextKey,
            error: "",
            loading: false,
            mutating: false,
            organization,
            refreshing: false,
            requestGeneration: generation,
            signal: controller.signal,
            snapshot: null,
            snapshotRead: generation,
          });
          return;
        }
        const snapshot = await loadOrganizationSettingsSnapshot(session, {
          sessionIdentity,
          organizationId: workspace.organizationId,
          workspaceId: workspace.id,
          requestGeneration: generation,
          signal: controller.signal,
          current,
          publish: (snapshot) => {
            if (!isCurrent()) return;
            snapshotIdentity.current = snapshot.snapshotIdentity;
            setState({
              continuing: snapshot.hasMore,
              contextKey,
              error: "",
              loading: false,
              mutating: false,
              organization,
              refreshing: false,
              requestGeneration: generation,
              signal: controller.signal,
              snapshot,
              snapshotRead: generation,
            });
          },
        });
        if (!isCurrent()) return;
        snapshotIdentity.current = snapshot.snapshotIdentity;
        setState({
          continuing: false,
          contextKey,
          error: "",
          loading: false,
          mutating: false,
          organization,
          refreshing: false,
          requestGeneration: generation,
          signal: controller.signal,
          snapshot,
          snapshotRead: generation,
        });
      })
      .catch((error: unknown) => {
        if (!isCurrent()) return;
        setState((currentState) => ({
          ...currentState,
          continuing: false,
          contextKey,
          error: settingsErrorMessage(error, errorFallback),
          loading: false,
          mutating: false,
          refreshing: false,
          requestGeneration: generation,
          signal: controller.signal,
          snapshot: null,
        }));
      });
    return () => {
      controller.abort();
      if (controllerRef.current === controller) controllerRef.current = null;
    };
  }, [
    active,
    openView,
    contextKey,
    errorFallback,
    refreshGeneration,
    session,
    sessionIdentity,
    workspace.id,
    workspace.organizationId,
  ]);

  const visible = state.contextKey === contextKey ? state : {
    ...state,
    contextKey,
    loading: true,
    organization: null,
    refreshing: false,
    snapshot: null,
  };
  const isCurrent = useCallback((identity = snapshotIdentity.current) => (
    !controllerRef.current?.signal.aborted
    && contextKeyRef.current === contextKey
    && snapshotIdentity.current === identity
  ), [contextKey]);
  const refresh = useCallback(() => setRefreshGeneration((value) => value + 1), []);
  // What changes elsewhere shows in the open members list within seconds,
  // as the page list follows others' changes (2026-11-07: a person SCIM
  // turned off or on stayed as they were until 조직 opened again). While the
  // window shows the organization or its identity and is in view, it asks every few seconds
  // for the organization's policy version — which SCIM's changes to people
  // and groups move — and its settings revision, which every change to its
  // members, roles, groups, domains and policies moves, another admin's in
  // another window too, and reads again when either moved past what's shown,
  // keeping what's shown.
  // On any other item it asks as often where the person stands in the
  // organization, and reads again when that changed: an admin role given
  // while the window was open showed none of what it opens until the window
  // was opened again.
  // What it answered is kept for the items that follow a part of it themselves: 보안 its rules, 사용량 the storage limit.
  const [seen, setSeen] = useState<{ contextKey: string; organization: Organization } | null>(null);
  const policyVersion = visible.organization?.policyVersion;
  const standing = organizationStanding(visible.organization);
  const settingsRevision = visible.snapshot?.organization.revision;
  const failed = Boolean(visible.error);
  const busy = visible.loading || visible.mutating || visible.continuing || visible.refreshing;
  useEffect(() => {
    if (busy || failed) return;
    const controller = new AbortController();
    let asking = false;
    const timer = window.setInterval(() => {
      if (asking || document.visibilityState !== "visible") return;
      asking = true;
      void loadWorkspaceOrganizationContext(session, workspace.organizationId, controller.signal)
        .then((organization) => {
          if (controller.signal.aborted) return;
          if (organization) setSeen((held) => sameSeen(held, contextKey, organization) ? held : { contextKey, organization });
          const moved = (openView === "organization" || openView === "identity") && organization !== null && policyVersion !== undefined
            && (organization.policyVersion !== policyVersion
              || (settingsRevision !== undefined && organization.settingsRevision !== settingsRevision));
          if (moved || organizationStanding(organization) !== standing) refresh();
        }, () => undefined)
        .finally(() => { asking = false; });
    }, ORGANIZATION_CHANGE_CHECK_MS);
    return () => {
      controller.abort();
      window.clearInterval(timer);
    };
  }, [busy, openView, policyVersion, refresh, session, settingsRevision, workspace.organizationId]);
  // A change goes by the settings as they are when it is sent, not as they
  // were when its control was drawn: a confirm window ("소유자로 변경",
  // "제거") stays open while another change read in the background replaces
  // what's shown, and the change pressed there did nothing and said nothing.
  // A read under way is waited for, and the change is sent
  // against what it brought; the server refuses one that no longer holds,
  // and its reason is said.
  const latest = useRef(visible);
  latest.current = visible;
  const readSettled = useRef<Array<() => void>>([]);
  const reading = visible.loading || visible.refreshing || visible.continuing;
  useEffect(() => {
    if (reading) return;
    for (const resolve of readSettled.current.splice(0)) resolve();
  }, [reading, visible.snapshot]);
  // One refused because the settings moved meanwhile — another administrator's change, or a company directory's — is
  // made again on the settings read again, where what it is about is still as the person saw it (changeSubject): two
  // groups added on two devices at once are both made. Otherwise the settings show what is saved now and it is said so.
  // A failure is said in a notice, or to `onRefused` where the change was
  // asked in a window that says it under its field (OrganizationSettingsMutate).
  // What the server answered shows at once, the settings read again after it.
  const mutate = useCallback(async (
    mutation: OrganizationSettingsMutation,
    options?: { onRefused?: (reason: string) => void; member?: OrganizationSettingsMember },
  ): Promise<OrganizationSettingsMutationResponse | null> => {
    const refused = (message: string | null) => {
      if (options?.onRefused) options.onRefused(message ?? "");
      else if (message) notify(message, "error");
      return null;
    };
    const place = contextKeyRef.current;
    const readAgain = () => new Promise<void>((resolve) => readSettled.current.push(resolve));
    const shown = latest.current;
    if (shown.loading || shown.refreshing || shown.continuing) await readAgain();
    let about: string | null = null;
    for (let turn = 1; ; turn += 1) {
      // The window moved on to another organization meanwhile.
      if (contextKeyRef.current !== place) return null;
      const snapshot = latest.current.snapshot;
      const controller = controllerRef.current;
      if (!snapshot || !controller || !isCurrent(snapshot.snapshotIdentity)) {
        return refused(changeFallback);
      }
      if (about !== null) {
        const member = changesMember(mutation)
          ? await memberNow(session, workspace.organizationId, snapshot, mutation.targetId ?? "", options?.member, controller.signal).catch(() => null) : null;
        if (contextKeyRef.current !== place) return null;
        if (changeSubject(snapshot, mutation, member) !== about) return refused(i18next.t("settingsErrors:backend.changedElsewhere"));
      }
      setState((current) => ({ ...current, error: "", mutating: true }));
      try {
        const answer = await mutateOrganizationSettings(
          session,
          workspace.organizationId,
          snapshot.organization.revision,
          mutation,
          controller.signal,
        );
        if (isCurrent(snapshot.snapshotIdentity)) {
          setState((current) => current.snapshot ? { ...current, snapshot: withAnswer(current.snapshot, answer) } : current);
          refresh();
        }
        return answer;
      } catch (error) {
        if (!isCurrent(snapshot.snapshotIdentity)) return null;
        setState((current) => ({ ...current, mutating: false }));
        if (errorField(error, "code") !== organizationErrorCodes.settingsConflict) return refused(userErrorToast(error, changeFallback));
        const reread = readAgain();
        refresh();
        if (turn === CHANGE_TURNS || !goesAgain(mutation)) return refused(userErrorToast(error, changeFallback));
        about ??= changeSubject(snapshot, mutation, options?.member ?? memberInHand(snapshot, mutation.targetId ?? ""));
        await reread;
      }
    }
  }, [changeFallback, isCurrent, notify, refresh, session, workspace.organizationId]);

  return {
    ...visible,
    canReadSettings: Boolean(visible.organization?.capabilities?.canReadSettings),
    isCurrent,
    mutate,
    mutating: visible.mutating || visible.continuing || visible.refreshing,
    refresh,
    requestGeneration: visible.requestGeneration,
    /** The organization as it was last asked about while an item stayed open; null before the first time. */
    seen: seen?.contextKey === contextKey ? seen.organization : null,
    sessionIdentity,
  };
}
