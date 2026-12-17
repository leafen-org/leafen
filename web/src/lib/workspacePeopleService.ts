import i18next from "i18next";
import { api } from "@/api";
import { waitForDurableJob } from "@/lib/durableJobPolling";
import { newId } from "@/lib/ids";
import {
  invitationWaits,
  readFirstWorkspaceMembers,
  readWorkspaceMemberWindow,
  type WorkspaceMemberDirectoryContext,
  type WorkspaceMemberDirectorySnapshot,
} from "@/lib/workspaceMemberDirectoryTransport";
import {
  workspaceMemberRoles,
  type WorkspaceMemberDirectoryItem,
  type WorkspaceOwnerTransferResponse,
} from "@/workspaceMembershipWire.generated";

export type WorkspacePeopleContext = WorkspaceMemberDirectoryContext & {
  isCurrent: () => boolean;
  memberRole?: () => "owner" | "member";
};

/** Someone to add: by an email, or an account of the organization by its id (one with no address to add by, a name invitation's). */
export type WorkspaceMemberAdd = { email: string } | { userId: string };

/** What adding someone did: a waiting invitation, and whether it's mailed, or an owner asked. */
export type WorkspaceMemberAddOutcome = { invited: boolean; inviteEmail: boolean; requested: boolean;
  /** The invitation's link to hand on, and when its mail goes where it waits its turn past the limits on invitation mail. */
  signupToken?: string; mailWaitsUntil?: number };

/**
 * What adding several did: what each did, in their order, up to the one that
 * failed, with why (`failure`), and the people as they stand after; null
 * when the adds went through and the list then couldn't be read.
 */
export type WorkspaceMembersAddResult = {
  snapshot: WorkspaceMemberDirectorySnapshot | null;
  outcomes: WorkspaceMemberAddOutcome[];
  failure?: { error: unknown };
};

type Dependencies = {
  addWorkspaceMemberByEmail: typeof api.addWorkspaceMemberByEmail;
  grantWorkspaceMember: typeof api.grantWorkspaceMember;
  requestMemberAdd: typeof api.requestMemberAdd;
  cancelWorkspaceMemberInvitation: typeof api.cancelWorkspaceMemberInvitation;
  createRequestId: () => string;
  /** The people as 설정 › 사람 shows them: their first window (readFirstWorkspaceMembers). */
  listMembers: (context: WorkspaceMemberDirectoryContext) => Promise<WorkspaceMemberDirectorySnapshot>;
  readWorkspaceOwnerTransfer: typeof api.readWorkspaceOwnerTransfer;
  revokeWorkspaceMember: typeof api.revokeWorkspaceMember;
  startWorkspaceOwnerTransfer: typeof api.startWorkspaceOwnerTransfer;
  waitForDurableJob: typeof waitForDurableJob;
};

const defaults: Dependencies = {
  addWorkspaceMemberByEmail: api.addWorkspaceMemberByEmail,
  grantWorkspaceMember: api.grantWorkspaceMember,
  requestMemberAdd: api.requestMemberAdd,
  cancelWorkspaceMemberInvitation: api.cancelWorkspaceMemberInvitation,
  createRequestId: newId,
  listMembers: (context) => readFirstWorkspaceMembers(context, i18next.language),
  readWorkspaceOwnerTransfer: api.readWorkspaceOwnerTransfer,
  revokeWorkspaceMember: api.revokeWorkspaceMember,
  startWorkspaceOwnerTransfer: api.startWorkspaceOwnerTransfer,
  waitForDurableJob,
};

function abortContext(): never {
  throw new DOMException("Workspace People context changed.", "AbortError");
}

function assertCurrent(context: WorkspacePeopleContext) {
  if (!context.isCurrent() || context.signal.aborted) abortContext();
}

function contextKey(context: WorkspacePeopleContext) {
  return `${context.sessionIdentity}\u0000${context.workspaceId}`;
}

function memberActionKey(context: WorkspacePeopleContext, value: string) {
  return `${contextKey(context)}\u0000${value}`;
}

function validateOwnerTransfer(
  response: WorkspaceOwnerTransferResponse,
  context: WorkspacePeopleContext,
  requestId: string,
  targetUserId: string,
) {
  if (
    !response || typeof response !== "object"
    || typeof response.jobId !== "string" || !response.jobId
    || response.requestId !== requestId
    || response.workspaceId !== context.workspaceId
    || response.previousOwnerId !== context.session.user.id
    || response.ownerId !== targetUserId
    || !Number.isSafeInteger(response.permissionCursor) || response.permissionCursor < 0
    || (response.status !== "pending" && response.status !== "completed")
    || typeof response.duplicate !== "boolean"
  ) throw new Error("Invalid workspace owner-transfer response.");
  return response;
}

export function createWorkspacePeopleService(
  dependencies: Partial<Dependencies> = {},
) {
  const resolved = { ...defaults, ...dependencies };
  const refreshInflight = new Map<string, {
    epoch: number;
    promise: Promise<WorkspaceMemberDirectorySnapshot>;
  }>();
  const mutationEpoch = new Map<string, number>();
  const addInflight = new Map<string, Promise<WorkspaceMembersAddResult>>();
  const removeInflight = new Map<string, Promise<WorkspaceMemberDirectorySnapshot>>();
  const transferInflight = new Map<string, Promise<WorkspaceOwnerTransferResponse>>();
  const pendingTransferRequestIds = new Map<string, string>();

  function startRefresh(context: WorkspacePeopleContext, epoch: number) {
    const key = contextKey(context);
    const promise = (async () => {
      assertCurrent(context);
      const result = await resolved.listMembers(context);
      assertCurrent(context);
      return result;
    })();
    const entry = { epoch, promise };
    refreshInflight.set(key, entry);
    const clear = () => {
      if (refreshInflight.get(key) === entry) refreshInflight.delete(key);
    };
    promise.then(clear, clear);
    return promise;
  }

  function refreshAtLeast(
    context: WorkspacePeopleContext,
    epoch: number,
  ): Promise<WorkspaceMemberDirectorySnapshot> {
    const key = contextKey(context);
    const current = refreshInflight.get(key);
    if (!current) return startRefresh(context, epoch);
    if (current.epoch >= epoch) return current.promise;
    return current.promise.then(() => {
      assertCurrent(context);
      return refreshAtLeast(context, epoch);
    });
  }

  // The list read after a change that failed: if the list can't be read
  // either, the change's own failure is the one said (a change the server
  // didn't answer, 2026-11-07, read as "can't reach the server", the list's).
  async function refreshAfterFailed(context: WorkspacePeopleContext, mutationError: unknown) {
    try {
      return await refreshAtLeast(context, advanceMutation(context));
    } catch (error) {
      throw mutationError ?? error;
    }
  }

  // Whether someone a failed change named is listed as `match` says, after
  // it: in the list read again when it holds everyone, else asked of the
  // server by the words that find them (its first window may not reach
  // them). A list that can't be asked counts as `unknown`, which keeps the
  // change's own failure said.
  async function listed(
    context: WorkspacePeopleContext, snapshot: WorkspaceMemberDirectorySnapshot, words: string,
    match: (member: WorkspaceMemberDirectoryItem) => boolean, unknown: boolean,
  ) {
    if (snapshot.members.some(match)) return true;
    if (!snapshot.membersNext) return false;
    try {
      const found = await readWorkspaceMemberWindow(context.session, context.workspaceId,
        { sort: "user", descending: false, locale: snapshot.locale ?? i18next.language, query: words }, "", context.signal);
      return found.members.some(match);
    } catch {
      return unknown;
    }
  }

  // One add, by email or by account; a member's asks an owner instead.
  async function sendAdd(
    context: WorkspacePeopleContext, add: WorkspaceMemberAdd, message: string | undefined, restricted: boolean,
  ): Promise<WorkspaceMemberAddOutcome> {
    if ("userId" in add) {
      await resolved.grantWorkspaceMember(context.session, context.workspaceId, add.userId, restricted);
      return { invited: false, inviteEmail: false, requested: false };
    }
    if (context.memberRole?.() === "member") {
      await resolved.requestMemberAdd(context.session, context.workspaceId, add.email, context.signal, message);
      return { invited: false, inviteEmail: false, requested: true };
    }
    const response = await resolved.addWorkspaceMemberByEmail(
      context.session,
      context.workspaceId,
      { email: add.email, role: workspaceMemberRoles.member, ...(message ? { message } : {}), ...(restricted ? { restricted } : {}) },
      context.signal,
    );
    if (
      !response || response.workspaceId !== context.workspaceId
      || typeof response.accepted !== "boolean"
    ) throw new Error("Invalid workspace member-add response.");
    const invited = response.invited === true;
    return { invited, inviteEmail: invited && response.inviteEmail === true, requested: false,
      ...(invited && response.signupToken ? { signupToken: response.signupToken } : {}),
      ...(invited && response.mailWaitsUntil ? { mailWaitsUntil: response.mailWaitsUntil } : {}) };
  }

  // Whether the list read after an add that failed shows them added: a member, or an invitation waiting.
  async function added(context: WorkspacePeopleContext, snapshot: WorkspaceMemberDirectorySnapshot, add: WorkspaceMemberAdd) {
    if ("userId" in add) return listed(context, snapshot, add.userId, (member) => member.userId === add.userId, false);
    return await invitationWaits(context, snapshot, (invitation) => invitation.email === add.email, false)
      || listed(context, snapshot, add.email, (member) => member.email.toLowerCase() === add.email, false);
  }

  function advanceMutation(context: WorkspacePeopleContext) {
    const key = contextKey(context);
    const next = (mutationEpoch.get(key) ?? 0) + 1;
    mutationEpoch.set(key, next);
    return next;
  }

  return {
    refresh(context: WorkspacePeopleContext) {
      return refreshAtLeast(context, mutationEpoch.get(contextKey(context)) ?? 0);
    },

    /**
     * Adds each in turn, one request each — every one their own invitation,
     * mail and answer — and reads the people once after them all, rather than
     * after each. It stops at the first the server didn't add; a failed one
     * the list shows was added after all (its answer was lost), and the rest
     * go on. Restricted brings them as restricted members.
     */
    addMembers(context: WorkspacePeopleContext, adds: readonly WorkspaceMemberAdd[], message?: string, restricted = false) {
      const people = adds.map((add) => "email" in add ? { email: add.email.trim().toLowerCase() } : add);
      const key = memberActionKey(context, `add:${JSON.stringify(people)}`);
      const current = addInflight.get(key);
      if (current) return current;
      const request = (async (): Promise<WorkspaceMembersAddResult> => {
        const outcomes: WorkspaceMemberAddOutcome[] = [];
        // A member's are asks to an owner: one that failed asked no one, whoever the list shows.
        const asks = context.memberRole?.() === "member";
        for (;;) {
          let failure: WorkspaceMembersAddResult["failure"];
          assertCurrent(context);
          while (!failure && outcomes.length < people.length) {
            try {
              outcomes.push(await sendAdd(context, people[outcomes.length], message, restricted));
            } catch (error) {
              failure = { error };
            }
            assertCurrent(context);
          }
          if (failure && asks && outcomes.length === 0) throw failure.error;
          let snapshot: WorkspaceMemberDirectorySnapshot;
          try {
            snapshot = await refreshAfterFailed(context, failure?.error);
          } catch (error) {
            if (outcomes.length === 0) throw error;
            return { snapshot: null, outcomes, failure: { error } };
          }
          assertCurrent(context);
          if (!failure) return { snapshot, outcomes };
          if (asks || !await added(context, snapshot, people[outcomes.length])) return { snapshot, outcomes, failure };
          assertCurrent(context);
          outcomes.push({ invited: false, inviteEmail: false, requested: false });
          if (outcomes.length === people.length) return { snapshot, outcomes };
        }
      })();
      addInflight.set(key, request);
      const clear = () => {
        if (addInflight.get(key) === request) addInflight.delete(key);
      };
      request.then(clear, clear);
      return request;
    },

    cancelInvitation(context: WorkspacePeopleContext, invitationId: string) {
      const key = memberActionKey(context, `cancel:${invitationId}`);
      const current = removeInflight.get(key);
      if (current) return current;
      const request = (async () => {
        assertCurrent(context);
        let mutationError: unknown;
        try {
          const response = await resolved.cancelWorkspaceMemberInvitation(
            context.session,
            context.workspaceId,
            invitationId,
            context.signal,
          );
          if (
            !response || response.workspaceId !== context.workspaceId
            || response.invitationId !== invitationId || response.cancelled !== true
          ) throw new Error("Invalid workspace invitation-cancel response.");
        } catch (error) {
          mutationError = error;
        }
        assertCurrent(context);
        const snapshot = await refreshAfterFailed(context, mutationError);
        assertCurrent(context);
        if (mutationError && await invitationWaits(context, snapshot, (invitation) => invitation.id === invitationId, true)) {
          throw mutationError;
        }
        return snapshot;
      })();
      removeInflight.set(key, request);
      const clear = () => {
        if (removeInflight.get(key) === request) removeInflight.delete(key);
      };
      request.then(clear, clear);
      return request;
    },

    removeMember(context: WorkspacePeopleContext, userId: string) {
      const key = memberActionKey(context, `remove:${userId}`);
      const current = removeInflight.get(key);
      if (current) return current;
      const request = (async () => {
        assertCurrent(context);
        let mutationError: unknown;
        try {
          const response = await resolved.revokeWorkspaceMember(
            context.session,
            context.workspaceId,
            userId,
            context.signal,
          );
          if (
            !response || response.workspaceId !== context.workspaceId
            || response.userId !== userId || response.revoked !== true
          ) throw new Error("Invalid workspace member-removal response.");
        } catch (error) {
          mutationError = error;
        }
        assertCurrent(context);
        const snapshot = await refreshAfterFailed(context, mutationError);
        assertCurrent(context);
        if (mutationError && await listed(context, snapshot, userId, (member) => member.userId === userId, true)) {
          throw mutationError;
        }
        return snapshot;
      })();
      removeInflight.set(key, request);
      const clear = () => {
        if (removeInflight.get(key) === request) removeInflight.delete(key);
      };
      request.then(clear, clear);
      return request;
    },

    /** Makes a member restricted, or a member again, through the organization module's call. */
    restrictMember(
      context: WorkspacePeopleContext,
      userId: string,
      restricted: boolean,
      run: (signal: AbortSignal) => Promise<void>,
    ) {
      const key = memberActionKey(context, `role:${userId}`);
      const current = removeInflight.get(key);
      if (current) return current;
      const request = (async () => {
        assertCurrent(context);
        let mutationError: unknown;
        try {
          await run(context.signal);
        } catch (error) {
          mutationError = error;
        }
        assertCurrent(context);
        const snapshot = await refreshAfterFailed(context, mutationError);
        assertCurrent(context);
        if (mutationError && await listed(context, snapshot, userId,
          (member) => member.userId === userId && (member.restricted ?? false) !== restricted, true)) {
          throw mutationError;
        }
        return snapshot;
      })();
      removeInflight.set(key, request);
      const clear = () => {
        if (removeInflight.get(key) === request) removeInflight.delete(key);
      };
      request.then(clear, clear);
      return request;
    },

    /** Makes a member an owner, or an owner a member, through a call the caller makes (setWorkspaceMemberOwner). */
    setMemberOwner(
      context: WorkspacePeopleContext,
      userId: string,
      owner: boolean,
      run: (signal: AbortSignal) => Promise<void>,
    ) {
      const key = memberActionKey(context, `owner:${userId}`);
      const current = removeInflight.get(key);
      if (current) return current;
      const request = (async () => {
        assertCurrent(context);
        let mutationError: unknown;
        try {
          await run(context.signal);
        } catch (error) {
          mutationError = error;
        }
        assertCurrent(context);
        const snapshot = await refreshAfterFailed(context, mutationError);
        assertCurrent(context);
        if (mutationError && await listed(context, snapshot, userId,
          (member) => member.userId === userId && (member.role === "owner") !== owner, true)) {
          throw mutationError;
        }
        return snapshot;
      })();
      removeInflight.set(key, request);
      const clear = () => {
        if (removeInflight.get(key) === request) removeInflight.delete(key);
      };
      request.then(clear, clear);
      return request;
    },

    transferOwner(
      context: WorkspacePeopleContext,
      targetUserId: string,
      basePermissionCursor: number,
      refreshWorkspace: () => Promise<void>,
    ) {
      const key = memberActionKey(context, `owner:${targetUserId}`);
      const current = transferInflight.get(key);
      if (current) return current;
      const requestId = pendingTransferRequestIds.get(key) ?? resolved.createRequestId();
      pendingTransferRequestIds.set(key, requestId);
      const request = (async () => {
        assertCurrent(context);
        const initial = validateOwnerTransfer(
          await resolved.startWorkspaceOwnerTransfer(
            context.session,
            context.workspaceId,
            { basePermissionCursor, requestId, targetUserId },
            context.signal,
          ),
          context,
          requestId,
          targetUserId,
        );
        assertCurrent(context);
        const terminal = await resolved.waitForDurableJob({
          initial,
          isSameJob: (next) => (
            next.jobId === initial.jobId
            && next.requestId === requestId
            && next.workspaceId === context.workspaceId
            && next.previousOwnerId === context.session.user.id
            && next.ownerId === targetUserId
          ),
          isTerminal: (next) => next.status === "completed",
          onProgress: () => {},
          read: async () => validateOwnerTransfer(
            await resolved.readWorkspaceOwnerTransfer(
              context.session,
              context.workspaceId,
              initial.jobId,
              context.signal,
            ),
            context,
            requestId,
            targetUserId,
          ),
          signal: context.signal,
        });
        assertCurrent(context);
        await refreshWorkspace();
        pendingTransferRequestIds.delete(key);
        return terminal;
      })();
      transferInflight.set(key, request);
      const clear = () => {
        if (transferInflight.get(key) === request) transferInflight.delete(key);
      };
      request.then(clear, clear);
      return request;
    },
  };
}
