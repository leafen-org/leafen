import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import type { FileUsageReportResponse } from "@/fileUsageReportWire.generated";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import {
  loadOrganizationFileUsageReport,
  loadWorkspaceFileUsageReport,
} from "@/lib/workspaceFileUsageReport";
import { createWorkspaceFileManualCleanupDriver } from "@/lib/workspaceFileManualCleanup";
import { loadWorkspaceOrganizationContext } from "@/lib/workspaceOrganizationContext";
import { errorField } from "@/lib/errorField";
import { organizationErrorCodes, type Organization } from "@/organizationWire.generated";
import type { Session, Workspace } from "@/types";
import { createOrganizationStoragePolicyMutationDriver } from "./organizationStoragePolicyMutationDriver";

// How long a screen waits for another of the same report, and how often it asks.
const USAGE_REPORT_WAIT_MS = 3_000;
const USAGE_REPORT_WAIT_ATTEMPTS = 50;
const USAGE_REPORT_WAITED_CODES = new Set(["LEAFEN_FILE_USAGE_REPORT_UNAVAILABLE", "LEAFEN_FILE_USAGE_REPORT_CONTINUATION_INVALID"]);

type UsageState = {
  contextKey: string;
  error: string;
  loading: boolean;
  organization: Organization | null;
  organizationReport: FileUsageReportResponse | null;
  report: FileUsageReportResponse | null;
};

// The organization's usage is the owner's and its billing admins'.
function canReadOrganizationUsage(organization: Organization | null): organization is Organization {
  return organization?.capabilities?.canManageBilling === true;
}

// How many times a limit is sent again over another change of the organization's rules that came first.
const LIMIT_TURNS = 3;

/** The organization as it is now, its usage as last read: the report names the limit too. */
function withOrganization<State extends Pick<UsageState, "organization" | "organizationReport">>(current: State, organization: Organization): State {
  return { ...current, organization,
    organizationReport: current.organizationReport && { ...current.organizationReport, storageLimitBytes: organization.storageLimitBytes } };
}

const storagePolicyMutationDriver = createOrganizationStoragePolicyMutationDriver({
  updateOrganizationStorageLimit: api.updateOrganizationStorageLimit,
});
const fileCleanupDriver = createWorkspaceFileManualCleanupDriver({
  start: api.startWorkspaceFileManualCleanup,
  read: api.readWorkspaceFileManualCleanup,
});

type UsageSnapshot = Pick<UsageState, "organization" | "organizationReport" | "report">;

async function loadUsageSnapshot(
  session: Session,
  workspace: Workspace,
  workspaceOwner: boolean,
  signal: AbortSignal,
): Promise<UsageSnapshot> {
  const workspaceReport = workspaceOwner ? loadWorkspaceFileUsageReport(session, workspace.id, signal) : Promise.resolve(null);
  const organizationContext = loadWorkspaceOrganizationContext(
    session,
    workspace.organizationId,
    signal,
  );
  const [report, organization] = await Promise.all([workspaceReport, organizationContext]);
  const organizationReport = canReadOrganizationUsage(organization)
    ? await loadOrganizationFileUsageReport(session, organization.id, signal)
    : null;
  return { organization, organizationReport, report };
}

function obsoleteUsageMutation() {
  return new DOMException("Workspace Usage context changed.", "AbortError");
}

export function useWorkspaceUsageReport({
  session,
  workspace,
  workspaceOwner,
  seen,
  errorFallback,
}: {
  session: Session;
  workspace: Workspace;
  /** Whether the person reads the workspace's own usage. */
  workspaceOwner: boolean;
  /** The organization as the settings window last asked about it: a limit changed elsewhere shows from it. */
  seen: Organization | null;
  errorFallback: string;
}) {
  const sessionIdentity = session.user.id;
  const contextKey = `${session.user.id}\u0000${workspace.id}\u0000${workspace.organizationId}\u0000${workspaceOwner}`;
  const generation = useRef(0);
  const contextKeyRef = useRef(contextKey);
  if (contextKeyRef.current !== contextKey) {
    contextKeyRef.current = contextKey;
    generation.current += 1;
  }
  const controllerRef = useRef<AbortController | null>(null);
  const [refreshGeneration, setRefreshGeneration] = useState(0);
  const [cleanupBusy, setCleanupBusy] = useState(false);
  const [storageLimitBusy, setStorageLimitBusy] = useState(false);
  const [state, setState] = useState<UsageState>({
    contextKey,
    error: "",
    loading: true,
    organization: null,
    organizationReport: null,
    report: null,
  });

  useEffect(() => {
    const controller = new AbortController();
    controllerRef.current?.abort();
    controllerRef.current = controller;
    const currentGeneration = ++generation.current;
    setCleanupBusy(false);
    setStorageLimitBusy(false);
    setState((current) => current.contextKey === contextKey
      ? { ...current, error: "", loading: true }
      : {
          contextKey,
          error: "",
          loading: true,
          organization: null,
          organizationReport: null,
          report: null,
        });
    // Another of the same report being made — another person's screen, or
    // one abandoned, which the server lets go after two minutes — is waited
    // for, and asked again; a report of this screen's that the server let go
    // so is made anew (2026-10-16: an abandoned report kept the screen at
    // "couldn't load" for good).
    const loadWaiting = async () => {
      for (let attempt = 0; ; attempt += 1) {
        try {
          return await loadUsageSnapshot(session, workspace, workspaceOwner, controller.signal);
        } catch (error) {
          if (attempt >= USAGE_REPORT_WAIT_ATTEMPTS || controller.signal.aborted
            || !(error instanceof LeafenApiError && USAGE_REPORT_WAITED_CODES.has(error.code))) throw error;
          await new Promise((resolve) => {
            const timer = window.setTimeout(resolve, USAGE_REPORT_WAIT_MS);
            controller.signal.addEventListener("abort", () => { window.clearTimeout(timer); resolve(undefined); }, { once: true });
          });
        }
      }
    };
    void loadWaiting()
      .then((snapshot) => {
        if (
          controller.signal.aborted
          || generation.current !== currentGeneration
          || contextKeyRef.current !== contextKey
        ) return;
        if (snapshot.organization) {
          storagePolicyMutationDriver.seed(sessionIdentity, snapshot.organization);
        }
        setState({
          contextKey,
          error: "",
          loading: false,
          ...snapshot,
        });
      })
      .catch((error) => {
        if (
          controller.signal.aborted
          || generation.current !== currentGeneration
          || contextKeyRef.current !== contextKey
        ) return;
        setState((current) => ({
          contextKey,
          error: settingsErrorMessage(error, errorFallback),
          loading: false,
          organization: current.contextKey === contextKey ? current.organization : null,
          organizationReport: current.contextKey === contextKey ? current.organizationReport : null,
          report: current.contextKey === contextKey ? current.report : null,
        }));
      });
    return () => {
      controller.abort();
      if (controllerRef.current === controller) controllerRef.current = null;
    };
  }, [
    contextKey,
    errorFallback,
    refreshGeneration,
    session,
    sessionIdentity,
    workspace.id,
    workspace.organizationId,
    workspaceOwner,
  ]);

  // A limit set elsewhere shows within seconds.
  useEffect(() => {
    if (!seen || storageLimitBusy) return;
    setState((current) => current.contextKey === contextKey && current.organization?.id === seen.id
      && seen.policyVersion > current.organization.policyVersion ? withOrganization(current, seen) : current);
  }, [contextKey, seen, storageLimitBusy]);

  const updateStorageLimit = useCallback(async (storageLimitBytes: number | null, taken?: () => void) => {
    const organization = state.contextKey === contextKey ? state.organization : null;
    if (!canReadOrganizationUsage(organization)) return null;
    const controller = new AbortController();
    controllerRef.current?.abort();
    controllerRef.current = controller;
    const currentGeneration = ++generation.current;
    const isCurrent = () => (
      contextKeyRef.current === contextKey
      && generation.current === currentGeneration
      && !controller.signal.aborted
    );
    setStorageLimitBusy(true);
    try {
      // The organization's rules go by one version: a security switch turned meanwhile refuses a limit made on the old one
      // too. The limit goes again on the version now; one another person set meanwhile is shown, and said, instead.
      for (let on = organization, turn = 1; ; turn += 1) {
        storagePolicyMutationDriver.seed(sessionIdentity, on);
        try {
          await storagePolicyMutationDriver.mutate({
            session,
            sessionIdentity,
            organizationId: on.id,
            policyVersion: on.policyVersion,
            storageLimitBytes,
            signal: controller.signal,
            isCurrent,
          });
          taken?.();
          break;
        } catch (error) {
          if (errorField(error, "code") !== organizationErrorCodes.storagePolicyConflict) throw error;
          const now = await loadWorkspaceOrganizationContext(session, workspace.organizationId, controller.signal);
          if (!isCurrent()) throw obsoleteUsageMutation();
          if (!canReadOrganizationUsage(now)) throw error;
          if (now.storageLimitBytes !== organization.storageLimitBytes || turn === LIMIT_TURNS) {
            storagePolicyMutationDriver.seed(sessionIdentity, now);
            setState((current) => withOrganization(current, now));
            throw error;
          }
          on = now;
        }
      }
      const snapshot = await loadUsageSnapshot(session, workspace, workspaceOwner, controller.signal);
      if (!isCurrent()) throw obsoleteUsageMutation();
      if (snapshot.organization) {
        storagePolicyMutationDriver.seed(sessionIdentity, snapshot.organization);
      }
      setState({ contextKey, error: "", loading: false, ...snapshot });
      return snapshot.organization;
    } finally {
      if (isCurrent()) setStorageLimitBusy(false);
    }
  }, [contextKey, session, sessionIdentity, state, workspace, workspaceOwner]);

  const runCleanup = useCallback(async () => {
    const controller = new AbortController();
    controllerRef.current?.abort();
    controllerRef.current = controller;
    const currentGeneration = ++generation.current;
    const isCurrent = () => (
      contextKeyRef.current === contextKey
      && generation.current === currentGeneration
      && !controller.signal.aborted
    );
    setCleanupBusy(true);
    try {
      const response = await fileCleanupDriver.run(session, workspace.id, controller.signal);
      if (!isCurrent()) throw obsoleteUsageMutation();
      const snapshot = await loadUsageSnapshot(session, workspace, workspaceOwner, controller.signal);
      if (!isCurrent()) throw obsoleteUsageMutation();
      if (snapshot.organization) {
        storagePolicyMutationDriver.seed(sessionIdentity, snapshot.organization);
      }
      setState({ contextKey, error: "", loading: false, ...snapshot });
      return response.job;
    } finally {
      if (isCurrent()) setCleanupBusy(false);
    }
  }, [contextKey, session, sessionIdentity, workspace, workspaceOwner]);

  const refresh = useCallback(() => setRefreshGeneration((value) => value + 1), []);
  return state.contextKey === contextKey
    ? { ...state, cleanupBusy, refresh, runCleanup, storageLimitBusy, updateStorageLimit }
    : {
        contextKey,
        error: "",
        loading: true,
        organization: null,
        organizationReport: null,
        report: null,
        cleanupBusy: false,
        refresh,
        runCleanup,
        storageLimitBusy: false,
        updateStorageLimit,
      };
}
