import { useCallback, useEffect, useMemo, useRef, useState, type Dispatch, type SetStateAction } from "react";
import type { PublicContentCheckResult, PublicContentSnapshotResult } from "@/publicContentWire.generated";
import { LeafenApiError } from "@/apiTransport";
import { errorStatus } from "./errorReport";
import { isDiagnosticReference } from "./diagnosticTrace";
import { markAppInteractiveForOfflineWarm } from "./appInteractive";
import {
  activePublicContentPage,
  changedPublicContentDocument,
  createPublicContentDocument,
  mergePublicContentDocument,
  nextPublicContentRequest,
  publicContentPageKey,
  type PublicContentDocument,
  type PublicContentWindowRequest,
} from "./publicContentDocument";
import type { PublicContentFollowing } from "./publicContentFollow";
import { followPublicPage, readPublicPageAgain } from "./publicPageFollowing";
import { logProductError } from "./safeErrorLog";
import {
  productErrorReceiptPresentation,
  type ProductErrorContext,
  type ProductErrorPresentation,
} from "./productErrorPresentation";
import { sharedPageErrorKind, type SharedPageErrorKind } from "./sharedPageErrors";
import { errorField } from "@/lib/errorField";
import { i18next } from "@/i18n";
import { retryWhenServerMayAnswer, serverAnswersLater } from "./serverReach";

type RequestOptions = { signal?: AbortSignal };

export type PublicContentSnapshotService = {
  snapshot: (
    input?: PublicContentWindowRequest,
    options?: RequestOptions,
  ) => Promise<PublicContentSnapshotResult>;
  /** Whether the page is still public: refused once the link or site is taken away. */
  check?: (pageId: string, options?: RequestOptions) => Promise<PublicContentCheckResult>;
} & Partial<PublicContentFollowing>;

/** How often a visitor's open tab asks again whether its page is still public, while it is seen and the server doesn't tell it. */
const PUBLIC_CONTENT_CHECK_MS = 30_000;

export type PublicContentFailure = {
  kind: SharedPageErrorKind;
  status: number | null;
  /** The server's error code, as a view link's secret refusal names it. */
  code?: string;
  reference: string;
  phase: "initial" | "page" | "continuation" | "search";
  pageId?: string;
};

export type PublicContentErrorContext = Extract<
  ProductErrorContext,
  `publicContent.${string}`
>;

export function publicContentFailurePresentation(
  failure: PublicContentFailure,
  context: PublicContentErrorContext,
): ProductErrorPresentation {
  if (failure.kind === "offline") {
    // No link or site to check and no reference to quote: a page says what a
    // page in the app says without its body, and opens once the server may
    // answer (usePublicContentDocument reads it again then); a search typed
    // goes again as the visitor searches again.
    const presentation = productErrorReceiptPresentation({ code: "LEAFEN_TRANSPORT_UNAVAILABLE", reference: failure.reference }, context);
    const message = i18next.t(context === "publicContent.search" ? "settingsErrors:serverUnreachable" : "editor:content.pageBodyUnavailable");
    return { ...presentation, message, referenceShown: false };
  }
  const identity = failure.kind === "not-found"
    ? { status: 404 }
    : failure.kind === "rate-limited"
      ? { code: "LEAFEN_RATE_LIMITED", status: 429 }
      : { status: failure.status };
  return productErrorReceiptPresentation({
    ...identity,
    reference: failure.reference,
  }, context);
}

export type PublicContentDocumentState =
  | { status: "loading" }
  | { status: "ready"; document: PublicContentDocument }
  | { status: "error"; failure: PublicContentFailure; document?: PublicContentDocument };

function errorReference(error: unknown) {
  const reference = errorField(error, "reference");
  if (isDiagnosticReference(reference)) return reference;
  return logProductError("warn", "api.request", error, { causeStage: "public-content" });
}

export function publicContentFailure(
  error: unknown,
  phase: PublicContentFailure["phase"],
  pageId?: string,
): PublicContentFailure {
  return {
    // The server not answering is no fault of the link or the site (serverAnswersLater).
    kind: serverAnswersLater(error) ? "offline" : sharedPageErrorKind(error),
    status: errorStatus(error),
    ...(error instanceof LeafenApiError ? { code: error.code } : {}),
    reference: errorReference(error),
    phase,
    pageId,
  };
}

function isAbort(error: unknown) {
  return errorField(error, "name") === "AbortError";
}

/** Whether a refusal says the source shows the page to this visitor no more. */
function publicContentTakenAway(error: unknown) {
  const status = errorStatus(error);
  return status === 401 || status === 403 || status === 404;
}

/** Has one page of a published document follow its changes once all of it is read; "" is none. */
function useFollowedPublicPage(
  service: PublicContentSnapshotService,
  state: PublicContentDocumentState,
  setState: Dispatch<SetStateAction<PublicContentDocumentState>>,
  pageId: string,
) {
  const page = pageId && state.status === "ready" ? state.document.documents[pageId] : undefined;
  const read = Boolean(page?.marks && !page.graphHasMore);
  const marks = useRef(page?.marks);
  useEffect(() => {
    marks.current = page?.marks;
  });
  useEffect(() => {
    const { check, follow } = service;
    if (!read || !follow || !marks.current) return undefined;
    return followPublicPage({
      following: { follow },
      pageId,
      marks: marks.current,
      change: (change) => setState((current) => current.status === "ready"
        ? { status: "ready", document: changedPublicContentDocument(current.document, change) }
        : current),
      read: (signal) => readPublicPageAgain(service.snapshot, pageId, signal),
      ended: () => check ? check(pageId).then(() => true, (error: unknown) => {
        if (!publicContentTakenAway(error)) return true;
        setState({ status: "error", failure: publicContentFailure(error, "initial") });
        return false;
      }) : Promise.resolve(false),
    });
  }, [pageId, read, service, setState]);
}

export function usePublicContentDocument(
  service: PublicContentSnapshotService,
  requestedPageId?: string,
  supplementalPageId?: string,
) {
  const [state, setState] = useState<PublicContentDocumentState>({ status: "loading" });
  const [reloadKey, setReloadKey] = useState(0);
  const pendingRequest = useRef("");
  // The window read last, answered: the same read is never asked again of the same document.
  const answeredRequest = useRef("");
  const automaticRevisionReloads = useRef(0);

  useEffect(() => {
    automaticRevisionReloads.current = 0;
  }, [service]);

  useEffect(() => {
    const controller = new AbortController();
    pendingRequest.current = "";
    answeredRequest.current = "";
    setState({ status: "loading" });
    service.snapshot({}, { signal: controller.signal }).then((snapshot) => {
      if (controller.signal.aborted) return;
      setState({ status: "ready", document: createPublicContentDocument(snapshot) });
      markAppInteractiveForOfflineWarm(true);
    }).catch((error) => {
      if (controller.signal.aborted || isAbort(error)) return;
      setState({ status: "error", failure: publicContentFailure(error, "initial") });
    });
    return () => controller.abort();
  }, [reloadKey, service]);

  useEffect(() => {
    if (state.status !== "ready") return;
    const request = nextPublicContentRequest(
      state.document,
      requestedPageId,
      supplementalPageId ? [supplementalPageId] : [],
    );
    if (!request) return;
    const requestKey = JSON.stringify(request);
    if (pendingRequest.current === requestKey) return;
    const phase = state.document.documents[request.pageId ?? ""] ? "continuation" : "page";
    // The read just answered, wanted again unchanged: its answer didn't
    // take, and no answer to the same read will. Asked again, it went as
    // fast as the server answered, till the server refused the visitor's
    // address for too many requests (publicContentPageKey); the page says
    // instead that it can't be shown, to try again.
    if (answeredRequest.current === requestKey) {
      setState({ status: "error", document: state.document,
        failure: publicContentFailure(new Error("public content read answered without what it asked for"), phase, request.pageId) });
      return;
    }
    pendingRequest.current = requestKey;
    const controller = new AbortController();
    service.snapshot(request, { signal: controller.signal }).then((snapshot) => {
      if (controller.signal.aborted) return;
      pendingRequest.current = "";
      answeredRequest.current = requestKey;
      setState((current) => current.status === "ready"
        ? {
            status: "ready",
            document: mergePublicContentDocument(current.document, snapshot, request),
          }
        : current);
    }).catch((error) => {
      if (controller.signal.aborted || isAbort(error)) return;
      pendingRequest.current = "";
      if (errorStatus(error) === 409 && automaticRevisionReloads.current < 1) {
        automaticRevisionReloads.current += 1;
        setReloadKey((key) => key + 1);
        return;
      }
      setState({
        status: "error",
        document: state.document,
        failure: publicContentFailure(error, phase, request.pageId),
      });
    });
    return () => controller.abort();
  }, [requestedPageId, service, state, supplementalPageId]);

  // A read the server didn't answer goes again by itself once the server may
  // answer (retryWhenServerMayAnswer), what it said staying meanwhile: a
  // visitor who opened the link with the connection lost was told to check
  // the link, and the page never came once the server was back (2026-12-03).
  // Read, the page shows; any other answer goes the way of a read made anew.
  useEffect(() => {
    if (state.status !== "error" || state.failure.kind !== "offline") return undefined;
    const kept = state.document;
    const controller = new AbortController();
    let reading = false;
    const stop = retryWhenServerMayAnswer(() => {
      if (reading) return;
      const request = kept ? nextPublicContentRequest(kept, requestedPageId, supplementalPageId ? [supplementalPageId] : []) : null;
      if (kept && !request) {
        setState({ status: "ready", document: kept });
        return;
      }
      reading = true;
      service.snapshot(request ?? {}, { signal: controller.signal }).then((snapshot) => {
        if (controller.signal.aborted) return;
        if (kept && request) {
          setState({ status: "ready", document: mergePublicContentDocument(kept, snapshot, request) });
          return;
        }
        setState({ status: "ready", document: createPublicContentDocument(snapshot) });
        markAppInteractiveForOfflineWarm(true);
      }, (error: unknown) => {
        reading = false;
        if (controller.signal.aborted || isAbort(error)) return;
        if (serverAnswersLater(error) || sharedPageErrorKind(error) === "offline") return;
        if (kept) setState({ status: "ready", document: kept });
        else setReloadKey((key) => key + 1);
      });
    });
    return () => {
      controller.abort();
      stop();
    };
  }, [requestedPageId, service, state, supplementalPageId]);

  // What the tab shows follows what is made of it meanwhile (publicPageFollowing.ts):
  // the page itself, and one open in a peek over it.
  const shownPageKey = state.status === "ready" ? publicContentPageKey(state.document, requestedPageId) || state.document.rootPageId : "";
  const peekPageKey = state.status === "ready" ? publicContentPageKey(state.document, supplementalPageId) ?? "" : "";
  useFollowedPublicPage(service, state, setState, shownPageKey);
  useFollowedPublicPage(service, state, setState, peekPageKey === shownPageKey ? "" : peekPageKey);

  // A visitor's open tab asks again whether what it shows is still public —
  // every PUBLIC_CONTENT_CHECK_MS while it is seen and the server doesn't tell
  // it of changes (which says so too), and as it comes back into
  // view — so a link removed or expired, or a site unpublished, takes the page
  // away instead of showing it on (2026-11-06). The tab
  // then shows what opening the address again would.
  useEffect(() => {
    const check = service.check;
    if (!shownPageKey || !check) return undefined;
    let asking: AbortController | null = null;
    const ask = () => {
      if (document.visibilityState !== "visible" || asking) return;
      const current = new AbortController();
      asking = current;
      check(shownPageKey, { signal: current.signal }).catch((error) => {
        if (current.signal.aborted || isAbort(error)) return;
        if (publicContentTakenAway(error)) setState({ status: "error", failure: publicContentFailure(error, "initial") });
      }).finally(() => {
        if (asking === current) asking = null;
      });
    };
    const onSeen = () => {
      if (document.visibilityState === "visible") ask();
    };
    const timer = window.setInterval(() => {
      if (!service.live?.()) ask();
    }, PUBLIC_CONTENT_CHECK_MS);
    document.addEventListener("visibilitychange", onSeen);
    window.addEventListener("focus", onSeen);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onSeen);
      window.removeEventListener("focus", onSeen);
      asking?.abort();
    };
  }, [service, shownPageKey]);

  const reload = useCallback(() => {
    automaticRevisionReloads.current = 0;
    setReloadKey((key) => key + 1);
  }, []);
  const page = useMemo(
    () => state.status === "ready"
      ? activePublicContentPage(state.document, requestedPageId)
      : undefined,
    [requestedPageId, state],
  );
  return { state, page, reload };
}
