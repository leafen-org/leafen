import {
  request,
  requestBinaryResponse,
  throwLeafenApiError,
} from "@/apiTransport";
import type { Session } from "@/types";
import {
  organizationDiscoveryBounds,
  organizationDiscoveryErrorCodes,
  organizationDiscoveryExportFormats,
  organizationDiscoveryExportPhases,
  organizationDiscoveryExportStatuses,
  organizationDiscoveryOperations,
  type OrganizationDiscoveryExport,
  type OrganizationDiscoveryExportContent,
  type OrganizationDiscoveryExportCreateInput,
  type OrganizationDiscoveryExportList,
} from "@/organizationDiscoveryWire.generated";
import { sha256Hex } from "@/lib/browserCrypto";

const organizationDiscoveryMaximumItems = organizationDiscoveryBounds.maximumItems;
const organizationDiscoveryMaximumBytes = organizationDiscoveryBounds.maximumBytes;
const organizationDiscoveryPollMilliseconds = 250;
const organizationDiscoveryFormats = new Set<string>(Object.values(organizationDiscoveryExportFormats));
const organizationDiscoveryPhases = new Set<string>(Object.values(organizationDiscoveryExportPhases));
const organizationDiscoveryStatuses = new Set<string>(Object.values(organizationDiscoveryExportStatuses));
const organizationDiscoveryRuns = new WeakMap<
  Session,
  Map<string, Promise<Awaited<ReturnType<typeof downloadOrganizationDiscoveryBundle>>>>
>();
const organizationDiscoverySignalIdentities = new WeakMap<AbortSignal, number>();
let organizationDiscoveryNextSignalIdentity = 1;

type OrganizationDiscoverySessionFence = {
  token: string;
  sessionId?: string;
  userId: string;
};

function captureOrganizationDiscoverySession(session: Session): OrganizationDiscoverySessionFence {
  return { token: session.token, sessionId: session.sessionId, userId: session.user.id };
}

function assertOrganizationDiscoverySession(
  session: Session,
  fence: OrganizationDiscoverySessionFence,
  signal?: AbortSignal,
) {
  if (signal?.aborted) throw signal.reason;
  if (
    session.token !== fence.token
    || session.sessionId !== fence.sessionId
    || session.user.id !== fence.userId
  ) {
    throwLeafenApiError(
      organizationDiscoveryErrorCodes.unavailable,
      409,
      "Discovery export session changed while work was in flight.",
      { stage: "organization-discovery-session" },
    );
  }
}

function organizationDiscoveryRunKey(
  organizationId: string,
  input: OrganizationDiscoveryExportCreateInput,
  signalIdentity: number,
) {
  const identifiers = (values: string[] | undefined) => Array.from(new Set(
    (values ?? []).map((value) => value.trim()),
  )).sort();
  return JSON.stringify({
    organizationId,
    mutationId: input.mutationId.trim(),
    query: (input.query ?? "").normalize("NFKC").trim(),
    userIds: identifiers(input.userIds),
    workspaceIds: identifiers(input.workspaceIds),
    legalHoldId: input.legalHoldId?.trim() ?? "",
    since: input.since?.trim() ?? "",
    until: input.until?.trim() ?? "",
    includeTrashed: input.includeTrashed ?? true,
    extent: input.extent ?? "",
    format: input.format?.trim().toLowerCase() ?? "jsonl",
    signalIdentity,
  });
}

const discoveryCollectionPath = (organizationId: string) =>
  organizationDiscoveryOperations.listExports.path.replace(
    "{organizationId}",
    encodeURIComponent(organizationId),
  );

const discoveryExportPath = (organizationId: string, exportId: string) =>
  organizationDiscoveryOperations.getExport.path
    .replace("{organizationId}", encodeURIComponent(organizationId))
    .replace("{exportId}", encodeURIComponent(exportId));

const discoveryBundlePath = (organizationId: string, exportId: string) =>
  organizationDiscoveryOperations.downloadBundle.path
    .replace("{organizationId}", encodeURIComponent(organizationId))
    .replace("{exportId}", encodeURIComponent(exportId));

function assertOrganizationDiscoveryIdentity(
  value: OrganizationDiscoveryExport,
  organizationId: string,
  exportId?: string,
): OrganizationDiscoveryExport {
  if (
    !value.id
    || value.organizationId !== organizationId
    || (exportId !== undefined && value.id !== exportId)
    || !organizationDiscoveryFormats.has(value.format)
    || !organizationDiscoveryPhases.has(value.phase)
    || !organizationDiscoveryStatuses.has(value.status)
    || !Number.isSafeInteger(value.revision)
    || value.revision < 1
    || !Number.isSafeInteger(value.itemCount)
    || value.itemCount < 0
    || value.itemCount > organizationDiscoveryMaximumItems
    || !Number.isSafeInteger(value.byteCount)
    || value.byteCount < 0
    || value.byteCount > organizationDiscoveryMaximumBytes
    || !Number.isSafeInteger(value.chunkCount)
    || value.chunkCount < 0
    || typeof value.contentSha256 !== "string"
  ) {
    throwLeafenApiError(
      organizationDiscoveryErrorCodes.unavailable,
      500,
      "Discovery export identity is invalid.",
      { stage: "organization-discovery-identity" },
    );
  }
  return value;
}

export async function listOrganizationDiscoveryExports(
  session: Session,
  organizationId: string,
  options: { cursor?: string; signal?: AbortSignal } = {},
): Promise<OrganizationDiscoveryExportList> {
  const fence = captureOrganizationDiscoverySession(session);
  const query = new URLSearchParams();
  if (options.cursor) query.set("cursor", options.cursor);
  const suffix = query.size > 0 ? `?${query.toString()}` : "";
  const result = await request<OrganizationDiscoveryExportList>(
    `${discoveryCollectionPath(organizationId)}${suffix}`,
    { signal: options.signal },
    session,
  );
  assertOrganizationDiscoverySession(session, fence, options.signal);
  if (!Array.isArray(result.discoveryExports)) {
    throwLeafenApiError(
      organizationDiscoveryErrorCodes.unavailable,
      500,
      "Discovery export list is invalid.",
      { stage: "organization-discovery-list" },
    );
  }
  const identities = new Set<string>();
  result.discoveryExports.forEach((item) => {
    const value = assertOrganizationDiscoveryIdentity(item, organizationId);
    if (identities.has(value.id)) {
      throwLeafenApiError(
        organizationDiscoveryErrorCodes.unavailable,
        500,
        "Discovery export list repeated an identity.",
        { stage: "organization-discovery-list" },
      );
    }
    identities.add(value.id);
  });
  return result;
}

export async function createOrganizationDiscoveryExport(
  session: Session,
  organizationId: string,
  input: OrganizationDiscoveryExportCreateInput,
  signal?: AbortSignal,
): Promise<OrganizationDiscoveryExport> {
  const fence = captureOrganizationDiscoverySession(session);
  if (!input.mutationId) {
    throwLeafenApiError(
      organizationDiscoveryErrorCodes.invalid,
      400,
      "Discovery export mutationId is required.",
      { stage: "organization-discovery-create" },
    );
  }
  const result = await request<OrganizationDiscoveryExportContent>(
    discoveryCollectionPath(organizationId),
    { method: organizationDiscoveryOperations.createExport.method, body: JSON.stringify(input), signal },
    session,
  );
  assertOrganizationDiscoverySession(session, fence, signal);
  return assertOrganizationDiscoveryIdentity(result.discoveryExport, organizationId);
}

async function getOrganizationDiscoveryExport(
  session: Session,
  organizationId: string,
  exportId: string,
  signal?: AbortSignal,
): Promise<OrganizationDiscoveryExport> {
  const fence = captureOrganizationDiscoverySession(session);
  const result = await request<OrganizationDiscoveryExportContent>(
    discoveryExportPath(organizationId, exportId),
    { signal },
    session,
  );
  assertOrganizationDiscoverySession(session, fence, signal);
  return assertOrganizationDiscoveryIdentity(result.discoveryExport, organizationId, exportId);
}

function waitForDiscoveryPoll(signal?: AbortSignal): Promise<void> {
  if (signal && signal.aborted) return Promise.reject(signal.reason);
  const pollSignal = signal;
  return new Promise((resolve, reject) => {
    const onAbort = () => {
      globalThis.clearTimeout(timeout);
      reject(pollSignal?.reason);
    };
    const timeout = globalThis.setTimeout(() => {
      pollSignal?.removeEventListener("abort", onAbort);
      resolve();
    }, organizationDiscoveryPollMilliseconds);
    pollSignal?.addEventListener("abort", onAbort, { once: true });
  });
}

async function waitForOrganizationDiscoveryExport(
  session: Session,
  organizationId: string,
  exportId: string,
  initialRevision: number,
  signal?: AbortSignal,
): Promise<OrganizationDiscoveryExport> {
  const fence = captureOrganizationDiscoverySession(session);
  let revision = initialRevision;
  for (;;) {
    if (signal?.aborted) throw signal.reason;
    await waitForDiscoveryPoll(signal);
    assertOrganizationDiscoverySession(session, fence, signal);
    const current = await getOrganizationDiscoveryExport(session, organizationId, exportId, signal);
    assertOrganizationDiscoverySession(session, fence, signal);
    if (current.revision < revision) {
      throwLeafenApiError(
        organizationDiscoveryErrorCodes.unavailable,
        500,
        "Discovery export revision moved backwards.",
        { stage: "organization-discovery-poll" },
      );
    }
    revision = current.revision;
    if (current.status === organizationDiscoveryExportStatuses.completed) return current;
    if (current.status === organizationDiscoveryExportStatuses.failed) {
      throwLeafenApiError(
        current.errorCode ?? organizationDiscoveryErrorCodes.unavailable,
        409,
        "Discovery export failed.",
        { reference: current.diagnosticReference, stage: "organization-discovery-poll" },
      );
    }
  }
}

type OrganizationDiscoveryDownload = {
  export: OrganizationDiscoveryExport;
  file: Blob | null;
  filename: string;
  items: number;
  unreadBlocks: number;
};

/**
 * Takes a made file as a person reads it: an archive of a document, the
 * people's names and the items, in this screen's language and time zone. One
 * that nothing matched isn't taken at all, so the audit log doesn't say it was.
 * A file starts with when it was of and what was searched for, and one that
 * hasn't some blocks' words ends by saying so: notes on the file, which the
 * server counts with its items.
 */
async function downloadOrganizationDiscoveryBundle(
  session: Session,
  value: OrganizationDiscoveryExport,
  signal?: AbortSignal,
): Promise<OrganizationDiscoveryDownload> {
  const fence = captureOrganizationDiscoverySession(session);
  const completed = assertOrganizationDiscoveryIdentity(value, value.organizationId, value.id);
  if (
    completed.status !== organizationDiscoveryExportStatuses.completed
    || completed.contentSha256.length !== 64
  ) {
    throwLeafenApiError(
      organizationDiscoveryErrorCodes.unavailable,
      409,
      "Discovery export is not ready for download.",
      { stage: "organization-discovery-download" },
    );
  }
  const unreadBlocks = completed.unreadBlocks ?? 0;
  const notes = (unreadBlocks > 0 ? 1 : 0) + (completed.itemCount > 0 ? 1 : 0);
  const items = completed.itemCount - notes;
  if (completed.itemCount === 0) return { export: completed, file: null, filename: "", items, unreadBlocks };
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  const response = await requestBinaryResponse(
    `${discoveryBundlePath(completed.organizationId, completed.id)}?${new URLSearchParams({ timeZone }).toString()}`,
    session,
    { signal },
  );
  assertOrganizationDiscoverySession(session, fence, signal);
  const bytes = new Uint8Array(await response.arrayBuffer());
  assertOrganizationDiscoverySession(session, fence, signal);
  const digest = await sha256Hex(bytes);
  assertOrganizationDiscoverySession(session, fence, signal);
  // A proxy in between may mark the tag weak (W/"…") or take it off, the bytes being the same.
  const expected = /"sha256:([0-9a-f]{64})"$/u.exec(response.headers.get("etag") ?? "")?.[1];
  if (expected && digest !== expected) {
    throwLeafenApiError(
      organizationDiscoveryErrorCodes.unavailable,
      500,
      "Discovery export content does not match its receipt.",
      { stage: "organization-discovery-download" },
    );
  }
  const named = /filename\*=UTF-8''([^;]+)/u.exec(response.headers.get("content-disposition") ?? "")?.[1];
  return {
    export: completed,
    file: new Blob([bytes], { type: "application/zip" }),
    filename: named ? decodeURIComponent(named) : `evidence-${completed.id}.zip`,
    items,
    unreadBlocks,
  };
}

export async function runOrganizationDiscoveryExport(
  session: Session,
  organizationId: string,
  input: OrganizationDiscoveryExportCreateInput,
  signal?: AbortSignal,
) {
  let signalIdentity = 0;
  if (signal) {
    signalIdentity = organizationDiscoverySignalIdentities.get(signal) ?? organizationDiscoveryNextSignalIdentity++;
    organizationDiscoverySignalIdentities.set(signal, signalIdentity);
  }
  const key = organizationDiscoveryRunKey(organizationId, input, signalIdentity);
  let sessionRuns = organizationDiscoveryRuns.get(session);
  if (!sessionRuns) {
    sessionRuns = new Map();
    organizationDiscoveryRuns.set(session, sessionRuns);
  }
  const existing = sessionRuns.get(key);
  if (existing) return existing;
  const operation = (async () => {
    const fence = captureOrganizationDiscoverySession(session);
    const admitted = await createOrganizationDiscoveryExport(session, organizationId, input, signal);
    assertOrganizationDiscoverySession(session, fence, signal);
    const completed = admitted.status === organizationDiscoveryExportStatuses.completed
      ? admitted
      : await waitForOrganizationDiscoveryExport(
        session, organizationId, admitted.id, admitted.revision, signal,
      );
    assertOrganizationDiscoverySession(session, fence, signal);
    const downloaded = await downloadOrganizationDiscoveryBundle(session, completed, signal);
    assertOrganizationDiscoverySession(session, fence, signal);
    return downloaded;
  })();
  sessionRuns.set(key, operation);
  try {
    return await operation;
  } finally {
    if (sessionRuns.get(key) === operation) sessionRuns.delete(key);
  }
}
