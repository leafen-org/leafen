"use client";

import {
  fileTransferBounds,
  fileUploadPurposes,
  type FileDownloadCapability,
  type FileTransferFile,
  type FileUploadStateResponse,
} from "@/fileTransferWire.generated";
import type { Session } from "@/types";
import { loadSession } from "./authSessionStore";
import { newId } from "./ids";
import { activePersistentGeneratedLabels } from "./persistentGeneratedLabels";
import {
  nativeWorkspaceFileLocator,
  nativeWorkspaceFileTransport,
  type WorkspaceFileTransport,
} from "./workspaceFileTransport";
import { sha256Hex } from "./browserCrypto";
import { uploadLeavesWithTab } from "./uploadsInTab";
import { defaultWait, runResponseLossRetry, runStorageReconciliation, type RetryContext } from "./storageRetries";

const MAX_WORKSPACE_FILE_SCOPE_CHARACTERS = 255;
const MAX_WORKSPACE_FILE_TARGET_CHARACTERS = 255;

export interface UploadedWorkspaceFile {
  fileId: string;
  key: string;
  url: string;
  name: string;
  type?: string;
  size?: number;
  sha256?: string;
}

export interface WorkspaceFileTarget {
  workspaceId?: string;
  pageId?: string;
  /** The room the file goes up for, which lets a guest in it send it. */
  roomId?: string;
  blockId?: string;
  databaseId?: string;
  propertyId?: string;
  /** What keeps the file as its icon until it changes (KeptIconGlyph), sent with the workspace alone. */
  iconHolder?: "workspace" | "teamspace" | "group";
}

export type UploadProgressPhase = "preparing" | "uploading" | "finalizing" | "complete";

export interface UploadProgress {
  phase: UploadProgressPhase;
  /** How far, by the bytes the server confirmed (5 to 95 as they come); 0 until it confirmed any. */
  percent: number;
  loaded?: number;
  total?: number;
  /** The server hasn't answered for a while: the upload waits for it and goes on once it answers. */
  waiting?: boolean;
}

export interface UploadWorkspaceFileOptions {
  onProgress?: (progress: UploadProgress) => void;
  /** Names the upload, one of its own otherwise: sent again under the same one, from here or another tab, the server takes the file once. */
  requestId?: string;
  signal?: AbortSignal;
  /** The caller says itself whether closing the tab would lose the file (uploadsInTab.ts), as one it keeps on this device. */
  toldOfByCaller?: boolean;
}

export type DeleteWorkspaceFileInput = {
  fileId?: string;
  key?: string;
  uploadId?: string;
  requestId?: string;
  signal?: AbortSignal;
};

export type WorkspaceFileDownloadInput = {
  fileId?: string;
  key?: string;
  uploadId?: string;
  expiresIn?: string;
  signal?: AbortSignal;
};

type WorkspaceFileStorageOptions = {
  transport?: WorkspaceFileTransport;
  currentSession?: () => Session | null;
  createRequestId?: () => string;
  digestPart?: (part: Blob) => Promise<string>;
  fileLocator?: (fileId: string) => string;
  now?: () => number;
  wait?: (delayMs: number, signal?: AbortSignal) => Promise<void>;
};

async function partSha256Hex(part: Blob) {
  return sha256Hex(await part.arrayBuffer());
}

function boundedIdentity(value: string | undefined, label: string) {
  const normalized = value?.trim() ?? "";
  if (!normalized || normalized.length > MAX_WORKSPACE_FILE_TARGET_CHARACTERS) {
    throw new RangeError(`${label} is required and must stay within its bound.`);
  }
  return normalized;
}

function validateUploadInput(file: File, scope: string, target: WorkspaceFileTarget) {
  const workspaceId = target.workspaceId?.trim() ?? "";
  if (!workspaceId) throw new RangeError("Workspace id is required for a file upload.");
  if (workspaceId.length > MAX_WORKSPACE_FILE_TARGET_CHARACTERS) {
    throw new RangeError("Workspace id exceeds its configured bound.");
  }
  const normalizedScope = scope.trim();
  if (!normalizedScope || normalizedScope.length > MAX_WORKSPACE_FILE_SCOPE_CHARACTERS) {
    throw new RangeError("Workspace file scope is invalid.");
  }
  for (const [label, value] of Object.entries(target)) {
    if (value !== undefined && (!value.trim() || value.length > MAX_WORKSPACE_FILE_TARGET_CHARACTERS)) {
      throw new RangeError(`Workspace file ${label} is invalid.`);
    }
  }
  if (!Number.isSafeInteger(file.size) || file.size <= 0 || file.size > fileTransferBounds.maxFileBytes) {
    throw new RangeError("Workspace file size is invalid.");
  }
  if (Math.ceil(file.size / fileTransferBounds.partBytes) > fileTransferBounds.maxParts) {
    throw new RangeError("Workspace file requires too many parts.");
  }
  return workspaceId;
}

function validateRequestId(requestId: string) {
  const normalized = requestId.trim();
  if (!normalized || Array.from(normalized).length > fileTransferBounds.requestIdChars) {
    throw new RangeError("Workspace file request id is invalid.");
  }
  return normalized;
}

function validatePreparedUpload(
  value: FileUploadStateResponse,
  file: File,
) {
  const expectedOffset = value.nextPart * value.partBytes;
  if (
    !value.uploadId
    || value.status !== "pending"
    || value.partBytes !== fileTransferBounds.partBytes
    || !Number.isSafeInteger(value.nextPart)
    || value.nextPart < 0
    || value.nextPart > fileTransferBounds.maxParts
    || value.receivedBytes !== Math.min(file.size, expectedOffset)
  ) throw new Error("Native workspace file upload state is invalid.");
  return value;
}

function validateFileResult(value: FileTransferFile, workspaceId: string, file: File) {
  if (
    !value.id
    || value.workspaceId !== workspaceId
    || value.size !== file.size
    || !value.name
    || !/^[a-f0-9]{64}$/u.test(value.sha256)
  ) throw new Error("Native workspace file result is invalid.");
  return value;
}

function reportProgress(
  options: UploadWorkspaceFileOptions,
  assertCurrentSession: () => void,
  progress: UploadProgress,
) {
  assertCurrentSession();
  options.onProgress?.({
    ...progress,
    percent: Math.max(0, Math.min(100, Math.round(progress.percent))),
  });
}

function uploadedWorkspaceFile(
  value: FileTransferFile,
  fileLocator: (fileId: string) => string,
): UploadedWorkspaceFile {
  return {
    fileId: value.id,
    key: value.id,
    url: fileLocator(value.id),
    name: value.name,
    type: value.contentType || undefined,
    size: value.size,
    sha256: value.sha256,
  };
}

export function createWorkspaceFileStorage(options: WorkspaceFileStorageOptions = {}) {
  const transport = options.transport ?? nativeWorkspaceFileTransport;
  const currentSession = options.currentSession ?? loadSession;
  const createRequestId = options.createRequestId ?? newId;
  const digestPart = options.digestPart ?? partSha256Hex;
  const fileLocator = options.fileLocator ?? nativeWorkspaceFileLocator;
  const now = options.now ?? Date.now;
  const wait = options.wait ?? defaultWait;

  function captureSession() {
    const session = currentSession();
    if (!session?.token || !session.user?.id) throw new Error("A logged-in session is required.");
    const principalId = session.user.id;
    const token = session.token;
    return {
      assertCurrentSession() {
        const current = currentSession();
        if (current?.user.id !== principalId || current.token !== token) {
          throw new Error("The session changed during workspace file operation.");
        }
      },
      session,
    };
  }

  async function upload(
    file: File,
    scope = "uploads",
    target: WorkspaceFileTarget = {},
    uploadOptions: UploadWorkspaceFileOptions = {},
  ): Promise<UploadedWorkspaceFile> {
    const workspaceId = validateUploadInput(file, scope, target);
    const requestId = validateRequestId(uploadOptions.requestId ?? createRequestId());
    const captured = captureSession();
    const retry = {
      assertCurrentSession: captured.assertCurrentSession,
      signal: uploadOptions.signal,
      wait,
    };
    let last: UploadProgress = { phase: "preparing", percent: 0 };
    const report = (progress: UploadProgress) => {
      last = progress;
      reportProgress(uploadOptions, captured.assertCurrentSession, progress);
    };
    // Each request of the upload waits for the server, saying so (runResponseLossRetry).
    const answered = (bytes: number): RetryContext => ({
      ...retry,
      untilAnswered: {
        bytes,
        onWaiting: (waiting) => {
          try {
            report({ ...last, waiting });
          } catch {
            // The session changed: the upload ends at its next step.
          }
        },
      },
    });
    const labels = activePersistentGeneratedLabels();
    const name = file.name.trim() || labels.untitled;
    const contentType = file.type.trim() || "application/octet-stream";
    // The page lets someone it is shared with, not a workspace member, send
    // the file: one who may edit it for its content, one who may comment for
    // a comment's file; a room lets a guest in it.
    const pageScope = target.roomId?.trim()
      ? { roomId: target.roomId.trim() }
      : target.pageId?.trim()
        ? { pageId: target.pageId.trim(), purpose: scope === "comments" ? fileUploadPurposes.comment : fileUploadPurposes.page }
        : {};
    report({ phase: "preparing", percent: 0 });
    // A request under way tells nothing of how far it got: no share is said until the server confirms bytes.
    report({ phase: "uploading", percent: 0, loaded: 0, total: file.size });

    let completedFile: FileTransferFile;
    if (file.size <= fileTransferBounds.directBytes) {
      completedFile = await runResponseLossRetry(
        (bytesWent) => transport.direct(captured.session, {
          contentType, file, name, requestId, workspaceId, ...pageScope, signal: uploadOptions.signal, bytesWent,
        }),
        answered(file.size),
      );
    } else {
      const prepared = validatePreparedUpload(await runStorageReconciliation(
        () => runResponseLossRetry(
          () => transport.prepare(captured.session, {
            requestId, workspaceId, name, size: file.size, contentType, ...pageScope, signal: uploadOptions.signal,
          }),
          answered(0),
        ),
        { now, signal: uploadOptions.signal, wait },
      ), file);
      report({
        phase: "uploading",
        percent: prepared.receivedBytes > 0 ? 5 + (prepared.receivedBytes / file.size) * 90 : 0,
        loaded: prepared.receivedBytes,
        total: file.size,
      });
      for (let partNumber = prepared.nextPart; partNumber < Math.ceil(file.size / prepared.partBytes); partNumber += 1) {
        const start = partNumber * prepared.partBytes;
        const end = Math.min(file.size, start + prepared.partBytes);
        const part = file.slice(start, end);
        const sha256 = await digestPart(part);
        captured.assertCurrentSession();
        const state = await runResponseLossRetry(
          (bytesWent) => transport.uploadPart(captured.session, {
            part, partNumber, sha256, uploadId: prepared.uploadId, signal: uploadOptions.signal, bytesWent,
          }),
          answered(part.size),
        );
        if (
          state.uploadId !== prepared.uploadId
          || state.status !== "pending"
          || state.receivedBytes !== end
          || state.nextPart !== partNumber + 1
        ) throw new Error("Native workspace file part state is invalid.");
        report({
          phase: "uploading",
          percent: 5 + (end / file.size) * 90,
          loaded: end,
          total: file.size,
        });
      }
      report({ phase: "finalizing", percent: 96, loaded: file.size, total: file.size });
      const completed = await runResponseLossRetry(
        () => transport.complete(captured.session, {
          requestId, uploadId: prepared.uploadId, signal: uploadOptions.signal,
        }),
        answered(0),
      );
      if (completed.uploadId !== prepared.uploadId || completed.status !== "completed") {
        throw new Error("Native workspace file completion state is invalid.");
      }
      completedFile = completed.file;
    }

    const validated = validateFileResult(completedFile, workspaceId, file);
    if (file.size <= fileTransferBounds.directBytes) {
      report({
        phase: "finalizing", percent: 96, loaded: file.size, total: file.size,
      });
    }
    report({
      phase: "complete", percent: 100, loaded: file.size, total: file.size,
    });
    return uploadedWorkspaceFile(validated, fileLocator);
  }

  async function deleteFile(input: DeleteWorkspaceFileInput) {
    const fileId = boundedIdentity(input.fileId ?? input.uploadId ?? input.key, "Workspace file id");
    const requestId = validateRequestId(input.requestId ?? createRequestId());
    const captured = captureSession();
    const result = await runResponseLossRetry(
      () => transport.deleteFile(captured.session, { fileId, requestId, signal: input.signal }),
      { assertCurrentSession: captured.assertCurrentSession, signal: input.signal, wait },
    );
    if (result.fileId !== fileId || result.status !== "completed") {
      throw new Error("Native workspace file deletion state is invalid.");
    }
    return result;
  }

  async function download(input: WorkspaceFileDownloadInput): Promise<FileDownloadCapability> {
    const fileId = boundedIdentity(input.fileId ?? input.uploadId ?? input.key, "Workspace file id");
    const captured = captureSession();
    const result = await transport.issueDownloadCapability(captured.session, {
      fileId,
      signal: input.signal,
    });
    captured.assertCurrentSession();
    return result;
  }

  return { delete: deleteFile, download, upload };
}

const workspaceFileStorage = createWorkspaceFileStorage();

export function uploadWorkspaceFile(
  file: File,
  scope = "uploads",
  target: WorkspaceFileTarget = {},
  options: UploadWorkspaceFileOptions = {},
) {
  const sent = workspaceFileStorage.upload(file, scope, target, options);
  if (!options.toldOfByCaller) {
    const upload = {}, over = () => uploadLeavesWithTab(upload, false);
    uploadLeavesWithTab(upload, true);
    sent.then(over, over);
  }
  return sent;
}

export function createWorkspaceFileDownloadUrl(input: WorkspaceFileDownloadInput) {
  return workspaceFileStorage.download(input);
}
