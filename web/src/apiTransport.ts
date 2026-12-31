import { createAuthenticatedBinaryResponseRequest } from "./authenticatedBinaryResponse";
import {
  createDiagnosticReference,
  safeDiagnosticReference,
} from "./lib/diagnosticTrace";
import {
  captureErrorFactoryCaller,
  logProductError,
} from "./lib/safeErrorLog";
import { dataEpochFor, learnedDataEpoch, reportServerRestored, serverGoesOn, serverWasRestored } from "./lib/dataEpoch";
import { pageLeaving } from "./lib/pageLeaving";
import { sayAsPageStands } from "./lib/leavingRequests";
import { askServer, noteServerAnswered, noteServerAway } from "./lib/serverAnswers";
import { ADDRESS_NOT_LEAFEN_CODE, answerIsNotLeafen, answerRefusesTheWay, noteAddressNotLeafen, pageInPlaceOfAnswer, statusOfAnothersAnswer } from "./lib/addressNotLeafen";
import { noteAnswerAfterUncertainWrite, noteUncertainWrite } from "./lib/uncertainWrites";
import { isReadRequest } from "./lib/readRequests";
import { readsWhatIsKeptHere } from "./lib/readsKeptHere";
import { refusesChanges } from "./lib/changesElsewhere";
import { isSignInRequest, namesCopiesHistory } from "./lib/signInRequests";
import { reportSignInAnswer } from "./lib/signedOutResponse";
import { noteServerMovedTo, serverChosenForPage, serverPath } from "./lib/serverOrigin";
import { askWhetherServerMoved, forwardedTo, signInMayGoTo } from "./lib/serverMoveCheck";
import { reloadWhenAtRest } from "./lib/reloadAtRest";
import { holdOwnWrite } from "./lib/ownWritesInFlight";
import { noteAdministrationRefused, noteOwnServerSettingsChange } from "./lib/serverSettingsEvents";
import { afterDataSourceMade, afterPageMade } from "./lib/pagesNotYetMade";
import { pagesOfRequest } from "./lib/requestPages";
import { endSharedReads, readSharedInTask } from "./lib/sameTaskReads";
import { readTogether } from "./lib/readBatch";
import { admissionRefusal, fetchAskingAgain, refusalWait, waitUnlessAborted } from "./lib/serverBusy";
import type { Session } from "./types";
import { API_ROOT, keepRenewedSignIn, nameJSONBody, renewedSince, signRequest } from "../../shared-web/src/signedInRequests";
import { inAppWindow } from "../../shared-web/src/appWindow";
import { workspaceMembershipErrorCodes } from "./workspaceMembershipWire.generated";
import { noteServerClock } from "@/lib/serverClock";
import { LeafenApiError, LeafenTransportError, type ErrorEnvelope } from "./apiErrors";
import type { AccountDeletionKeeping } from "./authWire.generated";

export { API_ROOT };
export { LeafenApiError, LeafenTransportError } from "./apiErrors";

export { SERVER_BUSY_CODE } from "./lib/serverBusy";
/** The code of a failed answer that names none: not the server's own, as a proxy's. */
export const REMOTE_ERROR_CODE = "LEAFEN_REMOTE_ERROR";

/**
 * Whether a 502, 503 or 504 says the server is away: a proxy in front of it
 * says so with any of them, and the server's own 503 says it can't serve now
 * (busy). The server's own 502 or 504, which carries its error code
 * (`serverCode`, "" for none), is its answer that something past it didn't
 * answer — a link's site, Notion, an app — and not that it is away
 * (2026-11-14: a picture whose link's site didn't answer read as the server
 * away at each start, and the page reloaded itself a minute later, again and
 * again). Nor is its 503 that it takes no changes (changesElsewhere.ts): a
 * standby that refused one read as out of reach, on a screen it had just
 * answered.
 */
export function statusSaysServerAway(status: number, serverCode: string) {
  if (!serverCode) return status === 502 || status === 503 || status === 504;
  return status === 503 && !refusesChanges(serverCode);
}

// The data source a request is about, as the routes name it in their path:
// its own (its ID property, a property's access), a page's database's
// (settings, deleted properties, moves, sprints, layouts) or an
// automation's target; an ID there that is no data source changed here is
// a block's, and goes at once.
const DATA_SOURCE_IN_PATH = /\/(?:data-sources|databases|automation-targets)\/([^/?#]+)/u;

function dataSourceOfRequest(path: string): string | null {
  const named = DATA_SOURCE_IN_PATH.exec(path)?.[1];
  if (!named) return null;
  try {
    return decodeURIComponent(named);
  } catch {
    return null;
  }
}

// A read over the request limit goes again after a wait, a few times, rather
// than leave a part of the screen without it.
const LIMITED_READ_RETRIES = 3;

/** A response body as JSON: none when it is empty or isn't JSON. */
function responseBodyJSON(text: string): unknown {
  if (!text) return null;
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

// A write that gets no answer goes unanswered for good on a network that
// stopped without failing (2026-11-06: a database automation's "활성화"
// stayed locked for minutes with nothing said; settings writes ended only
// when the server dropped the silent connection). After this long it is
// given up as one whose outcome isn't known: its screen says so, and reads
// again once the server answers (lib/uncertainWrites.ts). A long body gets
// the time to send it besides; an upload or a page leaving has its own way.
const WRITE_ANSWER_LIMIT_MS = 30_000;
const WRITE_BODY_BYTES_PER_SECOND = 10_000;
// The first setup's claim is waited for longer: its answer is the only copy
// of the sign-in it makes, its first administrator having no password yet,
// and a server's first start on a slow computer may answer it past the
// limit — its several writes each wait their turn for the database behind
// the start's own work, up to the server's own wait for each (a Windows
// computer's first start answered it after 34 s, set up, while its screen
// had said no answer came and the claim's sign-in was gone).
const SETUP_CLAIM_ANSWER_LIMIT_MS = 120_000;

function writeDeadline(method: string, init: RequestInit, path: string) {
  if (method === "GET" || method === "HEAD" || method === "OPTIONS") return null;
  if (init.body != null && typeof init.body !== "string") return null;
  const answerLimit = path === "/setup/claim" ? SETUP_CLAIM_ANSWER_LIMIT_MS : WRITE_ANSWER_LIMIT_MS;
  const limit = answerLimit + ((init.body as string | undefined)?.length ?? 0) / WRITE_BODY_BYTES_PER_SECOND * 1000;
  const controller = new AbortController();
  const outer = init.signal;
  const follow = () => controller.abort(outer?.reason);
  if (outer?.aborted) follow();
  else outer?.addEventListener("abort", follow, { once: true });
  const timer = setTimeout(() => controller.abort(new DOMException("The server didn't answer in time.", "TimeoutError")), limit);
  return {
    signal: controller.signal,
    clear: () => {
      clearTimeout(timer);
      outer?.removeEventListener("abort", follow);
    },
  };
}

type JsonApiTransportOptions = {
  apiRoot?: string;
  createReference?: typeof createDiagnosticReference;
  fetch?: typeof globalThis.fetch;
  log?: typeof logProductError;
  /** Reads asked in one task go as one request (lib/readBatch.ts); by default with the page's own fetch. */
  batchReads?: boolean;
};

export function createJsonApiTransport(options: JsonApiTransportOptions = {}) {
  const apiRoot = options.apiRoot ?? API_ROOT;
  const createReference = options.createReference ?? createDiagnosticReference;
  // The page's fetch is read when a request goes, so the bounds main.tsx
  // installs on it (lib/requestDeadline.ts) hold for every request.
  const fetchResponse = options.fetch ?? ((input: RequestInfo | URL, init?: RequestInit) => globalThis.fetch(input, init));
  const log = options.log ?? logProductError;
  const batchReads = options.batchReads ?? options.fetch === undefined;
  // An import from another Leafen asks that server through this too
  // (lib/liveLeafenArchiveTransferService.ts). What it answers, or doesn't, is no word of the server
  // this page is on, and its data has a history of its own: naming this one's had it refuse
  // every change it was asked for, told here as this server restored from a backup (2026-12-30).
  const ours = options.apiRoot === undefined || serverPath(options.apiRoot) === serverPath(API_ROOT);
  const noteAway = (sends = false) => { if (ours) noteServerAway(sends); };

  function throwLeafenApiError(
    code: string,
    status: number,
    message: string,
    errorOptions: {
      cause?: unknown;
      causeCode?: string;
      reference?: unknown;
      stage: string;
      retryAfter?: number;
      reason?: unknown;
      causeKey?: unknown;
      targetId?: unknown;
      fields?: unknown;
      keeping?: unknown;
      movedTo?: unknown;
    },
  ): never {
    const reference = errorOptions.reference === undefined
      ? createReference()
      : safeDiagnosticReference(errorOptions.reference);
    const error = new LeafenApiError(
      code,
      status,
      reference,
      message,
      errorOptions.cause,
    );
    if (errorOptions.retryAfter !== undefined) error.retryAfter = errorOptions.retryAfter;
    if (typeof errorOptions.reason === "string") error.reason = errorOptions.reason;
    if (typeof errorOptions.causeKey === "string") error.causeKey = errorOptions.causeKey;
    if (typeof errorOptions.targetId === "string") error.targetId = errorOptions.targetId;
    if (typeof errorOptions.keeping === "object" && errorOptions.keeping !== null) error.keeping = errorOptions.keeping as AccountDeletionKeeping;
    if (typeof errorOptions.movedTo === "string") error.movedTo = errorOptions.movedTo;
    if (Array.isArray(errorOptions.fields)) {
      error.fields = errorOptions.fields.flatMap((field: { name?: unknown } | null) => typeof field?.name === "string" ? [field.name] : []);
    }
    captureErrorFactoryCaller(error, throwLeafenApiError);
    log(status >= 500 ? "error" : "warn", "api.request", error, {
      diagnosticReference: reference,
      status,
      errorCode: code,
      causeCode: errorOptions.causeCode ?? code,
      causeStage: errorOptions.stage,
    });
    throw error;
  }

  // An answer that isn't Leafen's: no word of the server's about what was
  // asked (statusOfAnothersAnswer). A plain read's says the address doesn't
  // reach Leafen. One that sends something (`sends`) may have met a network
  // that lets pages load and blocks the rest, so the server is asked at once,
  // and what that meets says whether the address still reaches it
  // (serverAnswers.ts askServer).
  function throwAnothersAnswer(status: number, sends = false): never {
    noteAway(sends);
    if (ours && sends) void askServer();
    else if (ours) noteAddressNotLeafen();
    return throwLeafenApiError(ADDRESS_NOT_LEAFEN_CODE, statusOfAnothersAnswer(status),
      `Something other than Leafen answered at this address (${status}).`, { stage: "response" });
  }

  // A failed answer's error; with its text, one another than Leafen gave at
  // this address says the address doesn't reach Leafen now, which is neither
  // the page missing nor the service failing (answerIsNotLeafen).
  function throwResponseError(body: ErrorEnvelope | null, status: number, retryAfter?: number, text?: string): never {
    if (text !== undefined && answerIsNotLeafen(status, text)) return throwAnothersAnswer(status);
    const code = typeof body?.error?.code === "string" ? body.error.code : REMOTE_ERROR_CODE;
    if (ours) noteAdministrationRefused(code);
    const read = answerRefusesTheWay(status, code !== REMOTE_ERROR_CODE) ? statusOfAnothersAnswer(status) : status;
    return throwLeafenApiError(code, read, `Leafen request failed (${status}).`, {
      causeCode: code,
      reference: body?.error?.reference,
      stage: "response",
      reason: body?.error?.reason,
      causeKey: body?.error?.cause,
      targetId: body?.error?.target?.id,
      fields: body?.error?.fields,
      keeping: body?.error?.keeping,
      movedTo: body?.error?.movedTo,
      ...(retryAfter !== undefined ? { retryAfter } : {}),
    });
  }

  // A read of what this device keeps copies of, from a server whose data is in
  // another history than they are (lib/readsKeptHere.ts): not taken, it fails as
  // one the server didn't answer, and the screen shows its copy.
  function throwCopiesStand(): never {
    const error = new LeafenTransportError(createReference(), new Error("The server's data is in another history than this device's copies."));
    captureErrorFactoryCaller(error, throwCopiesStand);
    throw error;
  }

  type SharedReadAsks = { shareWhileOut?: boolean; answerServesMs?: number; askedAt?: (at: number) => void; asksOnly?: boolean };
  // The answer as JSON. The same plain read asked again within this task takes the first one's answer as its own
  // (lib/sameTaskReads.ts), and with `shareWhileOut` while it is out too, for a read its callers follow together —
  // and with `answerServesMs` that long once answered; a write ends that, but one that only asks (`asksOnly`).
  // `askedAt` learns when the answer taken was asked for.
  async function request<T>(
    path: string,
    init: RequestInit = {},
    session?: Session | null,
    { shareWhileOut = false, answerServesMs = 0, askedAt, asksOnly = false }: SharedReadAsks = {},
  ): Promise<T> {
    const method = (init.method ?? "GET").toUpperCase();
    if (method !== "GET" && method !== "HEAD" && method !== "OPTIONS" && !asksOnly) endSharedReads();
    const plain = method === "GET" && Object.keys(init).every((field) => field === "method" || field === "signal");
    if (!plain) askedAt?.(Date.now());
    const text = plain
      ? await readSharedInTask(`${apiRoot}${path}\n${session?.token ?? ""}`, (signal) => requestText(path, { ...init, signal }, session),
        init.signal, { whileOut: shareWhileOut, servesMs: answerServesMs, askedAt })
      : await requestText(path, init, session);
    return responseBodyJSON(text) as T;
  }

  // A write is held while it goes, so a read asked for meanwhile from
  // outside waits for it (lib/ownWritesInFlight.ts). A request about a page
  // made on this device goes once the server has made it, and not before,
  // when the server would refuse it, and one about a data source once the
  // changes made here making or changing it are answered
  // (lib/pagesNotYetMade.ts).
  async function requestText(
    path: string,
    init: RequestInit,
    session?: Session | null,
  ): Promise<string> {
    const method = (init.method ?? "GET").toUpperCase();
    const read = method === "GET" || method === "HEAD" || method === "OPTIONS";
    const release = read ? null : holdOwnWrite(() => noteOwnServerSettingsChange(path));
    try {
      const pages = pagesOfRequest(path, init.body);
      const dataSource = dataSourceOfRequest(path);
      if (pages.length || dataSource) {
        await Promise.all([...pages.map((pageId) => afterPageMade(pageId, init.signal)),
          ...dataSource ? [afterDataSourceMade(dataSource, init.signal)] : []]);
        if (init.signal?.aborted) throw init.signal.reason ?? new DOMException("Aborted", "AbortError");
      }
      return await send(path, init, session);
    } finally {
      release?.();
    }
  }

  // The answer's text: a request that failed throws, as its answer says.
  async function send(
    path: string,
    init: RequestInit,
    session?: Session | null,
  ): Promise<string> {
    let requestToken = session?.token;
    const headers = new Headers(init.headers);
    // A body of text is named JSON, as every app's request names it; a form,
    // a file or bytes go as their caller, or else the browser, names them.
    nameJSONBody(headers, init.body);
    // The sign-in goes as every app's does (shared-web signedInRequests.ts).
    signRequest(headers, session, init.method);
    // A sign-in from a page in Leafen's app's window says so, which its user agent
    // can't (internal/app/sign_in_app_window.go); it only names where it came from.
    if (isSignInRequest(path) && inAppWindow()) headers.set("x-leafen-app-window", "1");
    // Writes name the history the account's copies here are from; a restored
    // server refuses them (lib/dataEpoch.ts). One about who is signed in where
    // says nothing of the copies and names none, nor does one that looks after the server (lib/signInRequests.ts).
    const userId = session?.user?.id ?? "";
    const method = (init.method ?? "GET").toUpperCase();
    const namesEpoch = ours && Boolean(userId) && namesCopiesHistory(path);
    // A tab that hasn't learned it learns it before its first write.
    let epoch = !namesEpoch ? null : dataEpochFor(userId) ?? (isReadRequest(method, path) ? null : await learnedDataEpoch(userId));
    if (epoch && !headers.has("x-leafen-data-epoch")) headers.set("x-leafen-data-epoch", epoch);
    // Once the server is known to be restored for the account, a write naming
    // that epoch is refused here as the server would refuse it, without going out
    // (2026-10-29: a tab left on "나중에" asked the server every ten seconds,
    // each refusal a line of the server's log); taking the server's anew names the new
    // epoch. A read goes, a POST's too, as the server answers it whatever the epoch
    // (lib/readRequests.ts): an invite opens, the page left to copy from shows its images —
    // but one of what this device keeps copies of, which stand until then (lib/readsKeptHere.ts).
    const reads = isReadRequest(method, path);
    if (epoch && serverWasRestored(userId)) {
      if (!reads) throwResponseError({ error: { code: workspaceMembershipErrorCodes.dataEpochChanged } }, 409);
      if (readsWhatIsKeptHere(path)) throwCopiesStand();
    }

    // A write made as the page goes asks to outlive it, as the browser has room (lib/leavingRequests.ts).
    const outlives = pageLeaving() && method !== "GET" && method !== "HEAD" ? { keepalive: true } : {};
    // A read goes past the browser's own cache, which never answers one of
    // these: Chrome holds a read of an address while another read of it is
    // out, until that one is answered (its cache lock), so a read asked
    // while the same one was out came one whole read after it (2026-11-13,
    // NAS-class server: a database page's sharing summary and sidebar, the
    // settings' profile).
    const uncached = (method === "GET" || method === "HEAD") && init.cache === undefined ? { cache: "no-store" as const } : {};
    // A plain read goes with the others asked in this task, as one request.
    const together = batchReads && method === "GET" && Object.keys(init).every((field) => field === "method" || field === "signal");
    let response: Response;
    let followedForward = false;
    const started = Date.now();
    // A busy server answers before doing any of a request, so the request
    // goes again after the wait it names (lib/serverBusy.ts).
    for (let attempt = 0; ; attempt += 1) {
      // Where this try went: another request may learn of a move meanwhile
      // (2026-11-05: the second of two then took the forward's answer, its
      // sign-in left behind on the way, for being signed out).
      const asked = serverPath(`${apiRoot}${path}`);
      const deadline = "keepalive" in outlives ? null : writeDeadline(method, init, path);
      const sentAt = Date.now();
      try {
        const sent = { ...init, ...uncached, ...outlives, headers, ...(deadline ? { signal: deadline.signal } : {}) };
        response = together
          ? await readTogether({ asked, apiRoot, headers, signal: init.signal, send: fetchResponse, alone: () => fetchResponse(asked, sent) })
          : await fetchResponse(asked, sent);
      } catch (cause) {
        // A write may have reached the server though no answer came back,
        // given up on or failed: it is told as not known, and the screen
        // reads again once the server answers. A read, a POST's too, is not.
        const uncertain = !isReadRequest(method, path);
        if (ours && uncertain) noteUncertainWrite();
        if (init.signal?.aborted) {
          if (uncertain && cause && typeof cause === "object") Object.assign(cause, { writeUncertain: true });
          throw cause;
        }
        noteAway(method !== "GET" && method !== "HEAD");
        if (ours && serverChosenForPage()) askWhetherServerMoved();
        const reference = createReference();
        const error = new LeafenTransportError(reference, cause);
        if (uncertain) Object.assign(error, { writeUncertain: true });
        captureErrorFactoryCaller(error, request);
        sayAsPageStands(() => log("warn", "api.request", error, {
          diagnosticReference: reference, errorCode: error.code, causeCode: error.code, causeStage: "transport",
        }));
        throw error;
      } finally {
        deadline?.clear();
      }
      // The server's clock, which its deadlines are on (lib/serverClock.ts).
      if (ours) noteServerClock(response.headers.get("date"), sentAt, Date.now());
      // The server's address changed under this page: the old one forwards a
      // request to the same place at the new one, and a browser leaves its
      // sign-in behind on the way, which would read as signed out (2026-11-05:
      // an open tab lost its sign-in and the one its old address hands over).
      // It goes again where the server now answers, and the page moves there
      // when that takes nothing. Only such a forward takes the sign-in along,
      // and never down to a plain address: the page's move hands it over then.
      const moved = ours && response.redirected && !followedForward ? forwardedTo(asked, response.url) : null;
      if (moved) {
        reloadWhenAtRest({ shown: true, why: "server-moved" });
        // An app window is pointed at its server by its profile: starting
        // again moves the profile there once the server there vouches for it
        // (addressChangeFollow.ts), and this answer, made there, stands
        // (2026-11-05: asked the old address again, some 2,000 times a minute)
        // — but a refusal of a request with a sign-in, left behind on the way,
        // fails as unanswered and the window keeps it (2026-11-16: a read just
        // after the owner changed the address came back signed out, and the
        // app forgot its sign-in for good).
        const app = serverChosenForPage();
        if (app && (!requestToken || response.ok)) break;
        if (!app && signInMayGoTo(moved)) {
          noteServerMovedTo(moved.origin);
          followedForward = true;
          continue;
        }
        const reference = createReference();
        const error = new LeafenTransportError(reference, new Error(app
          ? "The login was left behind at the server's earlier address." : "The server's new address is a plain one."));
        captureErrorFactoryCaller(error, request);
        throw error;
      }
      // Refused with a token from before its renewal, it goes again with the one held by now.
      const renewed = await renewedSince(response.status, session, requestToken);
      if (renewed) { signRequest(headers, renewed); requestToken = renewed.token; continue; }
      // A standby that took over goes on from the history these copies are from: what it may lack goes again, and then
      // this does, but for an answer that stands as it is (lib/dataEpoch.ts serverGoesOn).
      const goesOn = epoch ? response.headers.get("x-leafen-data-goes-on") : null, goesOnAs = response.headers.get("x-leafen-data-epoch");
      if (goesOn !== null && goesOnAs && goesOnAs !== epoch) {
        await serverGoesOn(userId, goesOnAs, Number(goesOn) || 0);
        epoch = goesOnAs;
        headers.set("x-leafen-data-epoch", epoch);
        if (!reads || readsWhatIsKeptHere(path)) continue;
      }
      const wait = await refusalWait(response, attempt, started);
      if (wait === null && response.status === 429 && method === "GET" && attempt < LIMITED_READ_RETRIES && !await admissionRefusal(response)) {
        const seconds = Math.min(5, Number(response.headers.get("retry-after")) || 2);
        await waitUnlessAborted(seconds * 1000 * (0.75 + Math.random() / 2), init.signal);
        continue;
      }
      if (wait === null) break;
      await waitUnlessAborted(wait, init.signal);
    }
    // The server tells a read naming another history than its data is in which one that is.
    const history = response.headers.get("x-leafen-data-epoch");
    if (history && epoch && epoch === dataEpochFor(userId) && history !== epoch) {
      reportServerRestored(userId, history);
      if (reads && readsWhatIsKeptHere(path)) throwCopiesStand();
    }
    // A 502, 503 or 504 is told once its body says whose it is (statusSaysServerAway),
    // as is a failed answer not in JSON, which may be another's than Leafen's (answerIsNotLeafen),
    // one that may refuse the way there (answerRefusesTheWay), and a web page in place of an answer.
    const status = response.status, sends = method !== "GET" && method !== "HEAD";
    const toldByBody = status === 502 || status === 503 || status === 504 || answerRefusesTheWay(status, false)
      || (!response.ok && !/json/iu.test(response.headers.get("content-type") ?? "")) || pageInPlaceOfAnswer(response);
    const noteAnswer = (serverCode: string) => {
      if (!ours) return;
      if (status === 429 || statusSaysServerAway(status, serverCode)) noteServerAway();
      else {
        noteServerAnswered();
        noteAnswerAfterUncertainWrite();
      }
    };
    if (!toldByBody) noteAnswer("");

    const renewing = keepRenewedSignIn(response, session);
    if (renewing) await renewing;
    // A body that stopped arriving (lib/requestDeadline.ts; Chrome reports it
    // as a failed fetch) fails as an unanswered request does; one that isn't
    // JSON, or is empty, reads as none. The text is read and parsed here, so
    // no engine's way of refusing an empty body reads as a failure (WebKit
    // rejects `json()` of a 204 with a DOMException, not a SyntaxError —
    // 2026-10-26: a phone's sign-out said the session it ended stayed open).
    // One given up while its body comes fails as given up, as before its
    // answer came: never as an answer of none (2026-11-12: Home's recent
    // edits, read again just after a phone's code sign-in, read null).
    const text = await response.text().catch((cause: unknown) => {
      if (init.signal?.aborted) throw cause;
      if (toldByBody) noteAway();
      const reference = createReference();
      const error = new LeafenTransportError(reference, cause);
      captureErrorFactoryCaller(error, request);
      log("warn", "api.request", error, {
        diagnosticReference: reference, errorCode: error.code, causeCode: error.code, causeStage: "body-stall",
      });
      throw error;
    });
    if (!response.ok) {
      const body = responseBodyJSON(text) as ErrorEnvelope | null, code = typeof body?.error?.code === "string" ? body.error.code : "";
      if (answerIsNotLeafen(status, text)) throwAnothersAnswer(status, sends);
      if (answerRefusesTheWay(status, code !== "")) {
        noteAway(sends);
        if (ours) void askServer();
      } else if (toldByBody) noteAnswer(code);
      // A refusal of the history the account let go meanwhile (its question answered, the page opening afresh) is past; it tells of that account alone.
      const pastHistory = !epoch || epoch !== dataEpochFor(userId);
      if (response.status === 409 && body?.error?.code === workspaceMembershipErrorCodes.dataEpochChanged && !pastHistory) reportServerRestored(userId, null);
      reportSignInAnswer(requestToken, response.status, body?.error?.code);
      const retryAfter = Number(response.headers.get("retry-after"));
      throwResponseError(body, response.status, Number.isFinite(retryAfter) && retryAfter > 0 ? retryAfter : undefined, text);
    }
    // A network's own page where the answer should be — its sign-in, a notice — did nothing that was asked: read as an
    // answer of none, a change it took the place of left this device as if the server had it.
    if (toldByBody) {
      if (text.trim() !== "" && responseBodyJSON(text) === null) throwAnothersAnswer(status, sends);
      noteAnswer("");
    }
    return text;
  }

  return { request, throwLeafenApiError, throwResponseError };
}

const jsonApiTransport = createJsonApiTransport();

export const request = jsonApiTransport.request;
export const throwLeafenApiError: (
  code: string,
  status: number,
  message: string,
  options: {
    cause?: unknown;
    causeCode?: string;
    reference?: unknown;
    stage: string;
  },
) => never = jsonApiTransport.throwLeafenApiError;
export const throwResponseError: (
  body: ErrorEnvelope | null,
  status: number,
  retryAfter?: number,
  text?: string,
) => never = jsonApiTransport.throwResponseError;

export const requestBinaryResponse = createAuthenticatedBinaryResponseRequest({
  apiRoot: API_ROOT,
  // Asked again while the server refuses it for now, as JSON requests are (lib/serverBusy.ts).
  fetch: (input, init) => fetchAskingAgain(() => globalThis.fetch(input, init), init?.signal),
  resolveUrl: serverPath,
  throwResponseError,
});
