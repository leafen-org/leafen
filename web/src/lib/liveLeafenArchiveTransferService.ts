import { api } from "@/api";
import {
  API_ROOT,
  createJsonApiTransport,
} from "@/apiTransport";
import { createAuthenticatedBinaryResponseRequest } from "@/authenticatedBinaryResponse";
import type { Session } from "@/types";
import { createWorkspaceExportApi } from "@/workspaceExportApi";
import {
  workspaceExportFormats,
  type WorkspaceExportJob,
} from "@/workspaceExportWire.generated";
import type {
  WorkspaceArchiveImportUpload,
  WorkspaceImportJob,
} from "@/workspaceImportWire.generated";
import { newId } from "./ids";
import {
  resolveLiveLeafenSourceAuthority,
  streamLiveLeafenArchiveParts,
  type LiveLeafenSourceAuthority,
} from "./liveLeafenArchiveTransferCore";
import {
  clearRememberedLiveLeafenArchiveTransfer,
  readRememberedLiveLeafenArchiveTransfer,
  rememberLiveLeafenArchiveTransfer,
  type RememberedLiveLeafenArchiveTransfer,
} from "./liveLeafenArchiveTransferMemory";
import {
  createWorkspaceExportService,
  workspaceExportService,
} from "./workspaceExportService";
import { waitForWorkspaceImport } from "./waitForWorkspaceImport";
import { fetchAskingAgain } from "./serverBusy";
import { isJobCancelTooLate } from "./jobCancelLate";
import { serverOrigin } from "@/lib/serverOrigin";
import { sha256Hex } from "./browserCrypto";

const SHA256 = /^[a-f0-9]{64}$/u;

export type LiveLeafenArchiveTransferProgress = {
  stage: "source-export" | "source-download" | "target-upload" | "target-import";
  sourceJobId?: string;
  targetUploadId?: string;
  targetJob?: WorkspaceImportJob;
  receivedBytes?: number;
  archiveBytes?: number;
};

type LiveLeafenTransferInput = {
  session: Session;
  targetWorkspaceId: string;
  sourceUrl: string;
  sourceWorkspaceId: string;
  sourceToken: string;
  onProgress?: (progress: LiveLeafenArchiveTransferProgress) => void;
  signal?: AbortSignal;
};

type SourceRuntime = {
  authority: LiveLeafenSourceAuthority;
  service: ReturnType<typeof createWorkspaceExportService>;
  session: Session;
};

/**
 * A transfer this window carries, as far as it has come. A cancel stops at once what is known of it, and what an answer still
 * on its way brings is stopped as it comes: a start whose request alone was dropped went on over there to its end, and its
 * answer wrote the transfer cancelled down again as one to go on with (2026-12-31).
 */
type LiveTransfer = {
  source: SourceRuntime;
  state: RememberedLiveLeafenArchiveTransfer;
  /** Its cancel, once pressed. */
  cancelled?: Promise<WorkspaceImportJob | null>;
  /** That server has made its archive: its export has ended. */
  exported?: boolean;
  /** Its export asked for, not yet answered. */
  starting?: Promise<unknown>;
  /** Its export asked to stop over there, not yet answered. */
  stopping?: Promise<unknown>;
  /** Its import here asked for, not yet answered. */
  importing?: Promise<WorkspaceImportJob>;
};

const underWay = new Map<string, LiveTransfer>();

type LiveTransferPlace = Pick<LiveLeafenTransferInput, "session" | "targetWorkspaceId">;

const placeKey = (place: LiveTransferPlace) => JSON.stringify([place.session.user.id, place.targetWorkspaceId]);

type LiveTransferError = Error & {
  code: "LEAFEN_LIVE_TRANSFER_RESPONSE_INVALID";
  stage: string;
  status: 502;
};

function responseError(stage: string, message: string): LiveTransferError {
  return Object.assign(new Error(message), {
    code: "LEAFEN_LIVE_TRANSFER_RESPONSE_INVALID" as const,
    stage,
    status: 502 as const,
  });
}

function rawAuthorityToken(authority: LiveLeafenSourceAuthority) {
  return authority.authorization.slice("Bearer ".length);
}

function sourceRuntime(input: LiveLeafenTransferInput): SourceRuntime {
  const appOrigin = serverOrigin();
  const authority = resolveLiveLeafenSourceAuthority({
    appOrigin,
    sourceUrl: input.sourceUrl,
    currentToken: input.session.token,
    sourceToken: input.sourceToken,
  });
  if (authority.baseUrl === appOrigin) {
    return { authority, service: workspaceExportService, session: input.session };
  }
  const json = createJsonApiTransport({ apiRoot: `${authority.baseUrl}${API_ROOT}` });
  const binary = createAuthenticatedBinaryResponseRequest({
    apiRoot: `${authority.baseUrl}${API_ROOT}`,
    // Asked again while that server refuses it for now, as its JSON requests are (lib/serverBusy.ts).
    fetch: (input, init) => fetchAskingAgain(() => globalThis.fetch(input, init), init?.signal),
    throwResponseError: json.throwResponseError,
  });
  const remoteRequest: typeof json.request = (path, init = {}, session) => json.request(
    path,
    { ...init, credentials: authority.credentials },
    session,
  );
  const remoteBinary: typeof binary = (path, session, init = {}) => binary(
    path,
    { ...session, token: rawAuthorityToken(authority) },
    { ...init, credentials: authority.credentials },
  );
  const transport = createWorkspaceExportApi(remoteRequest, remoteBinary);
  return {
    authority,
    service: createWorkspaceExportService(transport),
    session: {
      ...input.session,
      token: rawAuthorityToken(authority),
      user: {
        ...input.session.user,
        id: `${input.session.user.id}@${authority.baseUrl}`,
      },
    },
  };
}

function remember(
  input: LiveTransferPlace,
  state: RememberedLiveLeafenArchiveTransfer,
) {
  rememberLiveLeafenArchiveTransfer(
    input.session.user.id,
    input.targetWorkspaceId,
    state,
  );
  return state;
}

/** What an answer brought, written down to go on with; a cancelled transfer stops it instead, and goes no further. */
async function goOn(
  input: LiveLeafenTransferInput,
  transfer: LiveTransfer,
  brought: Partial<RememberedLiveLeafenArchiveTransfer>,
) {
  transfer.state = { ...transfer.state, ...brought };
  if (!transfer.cancelled) return remember(input, transfer.state);
  if (brought.sourceJobId) stopExport(transfer);
  if (brought.targetUploadId) await stopHere(input, transfer.state).catch(() => undefined);
  throw new DOMException("Aborted", "AbortError");
}

/** The export where the workspace comes from has no one left to read it. One ended there, or on a server that doesn't answer, is left. */
function stopExport(transfer: LiveTransfer) {
  const { source, state, exported } = transfer;
  if (exported || !state.sourceJobId) return;
  transfer.stopping = source.service.cancel(source.session, state.sourceWorkspaceId, state.sourceJobId).catch(() => undefined);
}

/**
 * Stops what the transfer has begun on this server: the import, or the place its archive was sent to. An import too late to
 * stop, in its last step or ended, is given back as it stands: its card says why, how long and what then (jobCancelLate.ts).
 */
async function stopHere(place: LiveTransferPlace, state: RememberedLiveLeafenArchiveTransfer) {
  const { targetJobId } = state;
  if (targetJobId) {
    try {
      await api.cancelWorkspaceImport(place.session, place.targetWorkspaceId, targetJobId);
    } catch (error) {
      if (!isJobCancelTooLate(error)) throw error;
      return api.workspaceImportJob(place.session, place.targetWorkspaceId, targetJobId);
    }
  } else if (state.targetUploadId) {
    await api.archiveUploadCancel(place.session, place.targetWorkspaceId, state.targetUploadId, { requestId: state.targetRequestId });
  }
  return null;
}

function initialState(
  input: LiveLeafenTransferInput,
  authority: LiveLeafenSourceAuthority,
) {
  const remembered = readRememberedLiveLeafenArchiveTransfer(
    input.session.user.id,
    input.targetWorkspaceId,
  );
  if (
    remembered?.sourceUrl === authority.baseUrl
    && remembered.sourceWorkspaceId === input.sourceWorkspaceId
  ) return remembered;
  return remember(input, {
    sourceUrl: authority.baseUrl,
    sourceWorkspaceId: input.sourceWorkspaceId,
    targetRequestId: newId(),
  });
}

async function completedSourceExport(
  input: LiveLeafenTransferInput,
  transfer: LiveTransfer,
) {
  const { source } = transfer;
  let { state } = transfer;
  let job: WorkspaceExportJob;
  if (state.sourceJobId) {
    job = (await source.service.exact(
      source.session,
      state.sourceWorkspaceId,
      state.sourceJobId,
    )).job;
  } else {
    const started = source.service.start(source.session, {
      workspaceId: state.sourceWorkspaceId,
      format: workspaceExportFormats.nativeArchive,
      scope: { kind: "workspace", targetId: "" },
      options: { includeFiles: true },
    });
    transfer.starting = started;
    job = (await started).job;
  }
  state = await goOn(input, transfer, { sourceJobId: job.id, sourceRequestId: job.requestId });
  input.onProgress?.({ stage: "source-export", sourceJobId: job.id });
  if (job.status !== "completed") {
    job = await source.service.wait(source.session, state.sourceWorkspaceId, job, {
      signal: input.signal,
      onProgress: (next) => input.onProgress?.({
        stage: "source-export",
        sourceJobId: next.id,
      }),
    });
  }
  if (
    job.status !== "completed"
    || job.workspaceId !== state.sourceWorkspaceId
    || job.requestId !== state.sourceRequestId
    || job.format !== workspaceExportFormats.nativeArchive
    || job.options.includeFiles !== true
    || !Number.isSafeInteger(job.artifactBytes)
    || job.artifactBytes <= 0
    || !SHA256.test(job.artifactSha256)
  ) {
    throw responseError("source-export", "The source Leafen export does not match the requested archive.");
  }
  transfer.exported = true;
  state = await goOn(input, transfer, { artifactBytes: job.artifactBytes, artifactSha256: job.artifactSha256 });
  return { job, state };
}

function validateTargetUpload(
  upload: WorkspaceArchiveImportUpload,
  state: RememberedLiveLeafenArchiveTransfer,
  targetWorkspaceId: string,
) {
  if (
    upload.workspaceId !== targetWorkspaceId
    || upload.requestId !== state.targetRequestId
    || upload.archiveBytes !== state.artifactBytes
    || upload.archiveSha256 !== state.artifactSha256
    || !Number.isSafeInteger(upload.receivedBytes)
    || upload.receivedBytes < 0
    || upload.receivedBytes > upload.archiveBytes
    || !Number.isSafeInteger(upload.nextPart)
    || upload.nextPart < 0
    || !Number.isSafeInteger(upload.partBytes)
    || upload.partBytes <= 0
    || upload.receivedBytes !== Math.min(upload.nextPart * upload.partBytes, upload.archiveBytes)
  ) {
    throw responseError("target-prepare", "The target Leafen resume state does not match the source archive.");
  }
  return upload;
}

function validateDownload(
  response: Response,
  receivedBytes: number,
  archiveBytes: number,
) {
  if (receivedBytes === 0) {
    if (response.status !== 200) {
      throw responseError("source-download", "The source Leafen server did not return the whole archive.");
    }
  } else {
    const expectedRange = `bytes ${receivedBytes}-${archiveBytes - 1}/${archiveBytes}`;
    if (response.status !== 206 || response.headers.get("content-range") !== expectedRange) {
      throw responseError("source-download", "The source Leafen server did not return the exact resume range.");
    }
  }
  const expectedBytes = archiveBytes - receivedBytes;
  const contentLength = Number(response.headers.get("content-length"));
  if (!Number.isSafeInteger(contentLength) || contentLength !== expectedBytes) {
    throw responseError("source-download", "The source Leafen archive length does not match its export.");
  }
  return response;
}

async function waitForTargetImport(
  input: LiveLeafenTransferInput,
  initial: WorkspaceImportJob,
) {
  const signal = input.signal ?? new AbortController().signal;
  return waitForWorkspaceImport({
    initial,
    workspaceId: input.targetWorkspaceId,
    signal,
    read: () => api.workspaceImportJob(
      input.session,
      input.targetWorkspaceId,
      initial.id,
      { signal },
    ),
    onProgress: (targetJob) => input.onProgress?.({
      stage: "target-import",
      targetJob,
    }),
  });
}

async function run(input: LiveLeafenTransferInput) {
  const source = sourceRuntime(input);
  const key = placeKey(input);
  // Asked for again while the export of the one cancelled still runs over there, that server takes the two for one, and stops it.
  const before = underWay.get(key);
  if (before?.cancelled && before.source.authority.baseUrl === source.authority.baseUrl) {
    await before.starting?.catch(() => undefined);
    await before.stopping;
  }
  // Cancelled before it began.
  if (input.signal?.aborted) throw new DOMException("Aborted", "AbortError");
  const transfer: LiveTransfer = { source, state: initialState(input, source.authority) };
  underWay.set(key, transfer);
  try {
    return await carry(input, transfer);
  } finally {
    await transfer.stopping;
    if (underWay.get(key) === transfer) underWay.delete(key);
  }
}

async function carry(input: LiveLeafenTransferInput, transfer: LiveTransfer) {
  const { source } = transfer;
  let { state } = transfer;
  if (state.targetJobId) {
    const targetJob = await api.workspaceImportJob(
      input.session,
      input.targetWorkspaceId,
      state.targetJobId,
      { signal: input.signal },
    );
    return waitForTargetImport(input, targetJob);
  }

  const exported = await completedSourceExport(input, transfer);
  state = exported.state;
  const archiveBytes = state.artifactBytes as number;
  const archiveSha256 = state.artifactSha256 as string;
  let upload = validateTargetUpload(await api.archiveUploadPrepare(
    input.session,
    input.targetWorkspaceId,
    {
      requestId: state.targetRequestId,
      filename: `${exported.job.id}.leafen.zip`,
      bytes: archiveBytes,
      sha256: archiveSha256,
    },
  ), state, input.targetWorkspaceId);
  state = await goOn(input, transfer, { targetUploadId: upload.uploadId, ...(upload.job ? { targetJobId: upload.job.id } : {}) });
  if (upload.job) return waitForTargetImport(input, upload.job);

  input.onProgress?.({
    stage: "source-download",
    sourceJobId: exported.job.id,
    targetUploadId: upload.uploadId,
    receivedBytes: upload.receivedBytes,
    archiveBytes,
  });
  if (upload.receivedBytes < archiveBytes) {
    const response = validateDownload(await source.service.download(
      source.session,
      state.sourceWorkspaceId,
      exported.job.id,
      {
        rangeStart: upload.receivedBytes === 0 ? undefined : upload.receivedBytes,
        signal: input.signal,
      },
    ), upload.receivedBytes, archiveBytes);
    await streamLiveLeafenArchiveParts({
      archiveBytes,
      body: response.body,
      nextPart: upload.nextPart,
      partBytes: upload.partBytes,
      receivedBytes: upload.receivedBytes,
      digestPart: sha256Hex,
      signal: input.signal,
      putPart: async (partNumber, bytes, digest) => {
        upload = validateTargetUpload(await api.archiveUploadPart(
          input.session,
          input.targetWorkspaceId,
          upload.uploadId,
          partNumber,
          bytes,
          digest,
        ), state, input.targetWorkspaceId);
      },
      onProgress: (receivedBytes, totalBytes) => input.onProgress?.({
        stage: "target-upload",
        sourceJobId: exported.job.id,
        targetUploadId: upload.uploadId,
        receivedBytes,
        archiveBytes: totalBytes,
      }),
    });
  }

  if (transfer.cancelled) throw new DOMException("Aborted", "AbortError");
  transfer.importing = api.archiveUploadComplete(
    input.session,
    input.targetWorkspaceId,
    upload.uploadId,
    { requestId: state.targetRequestId },
  );
  const targetJob = await transfer.importing;
  // Cancelled meanwhile, the import is the cancel's to stop: it waits for this answer.
  if (transfer.cancelled) throw new DOMException("Aborted", "AbortError");
  await goOn(input, transfer, { targetJobId: targetJob.id });
  input.onProgress?.({ stage: "target-import", targetJob });
  return waitForTargetImport(input, targetJob);
}

function cancel(place: LiveTransferPlace) {
  const transfer = underWay.get(placeKey(place));
  if (!transfer) return stopRemembered(place);
  transfer.cancelled ??= stopRemembered(place, transfer);
  return transfer.cancelled;
}

async function stopRemembered(place: LiveTransferPlace, transfer?: LiveTransfer) {
  let state = transfer?.state ?? readRememberedLiveLeafenArchiveTransfer(
    place.session.user.id,
    place.targetWorkspaceId,
  );
  if (!state) return null;
  if (transfer) stopExport(transfer);
  // Its archive all here, the import is stopped as one: taken from under it, the archive had it end as failed.
  const importing = await transfer?.importing?.catch(() => null);
  if (importing) state = remember(place, { ...state, targetJobId: importing.id });
  const kept = await stopHere(place, state);
  // Stopped, nothing of it is gone on with: begun again, the workspace is brought anew.
  if (!kept) clearRememberedLiveLeafenArchiveTransfer(place.session.user.id, place.targetWorkspaceId);
  return kept;
}

export const liveLeafenArchiveTransferService = {
  cancel,
  clear(actorId: string, targetWorkspaceId: string) {
    return clearRememberedLiveLeafenArchiveTransfer(actorId, targetWorkspaceId);
  },
  read(actorId: string, targetWorkspaceId: string) {
    return readRememberedLiveLeafenArchiveTransfer(actorId, targetWorkspaceId);
  },
  run,
};
