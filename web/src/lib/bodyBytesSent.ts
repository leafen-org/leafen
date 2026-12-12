// How far a request's body went out is told only through XMLHttpRequest:
// fetch tells nothing until the answer starts. Guessed instead from a link
// speed, an upload on a slower link was taken for one the server didn't
// answer while its bytes still went (2026-12-10: a 360 KB picture on a
// 30 KB/s link said the server wasn't answering at 10.4 s, done at 12 s; a
// 5 MB one would have been given up past its wait and sent again, over and
// over). A body someone hears goes so through the page's fetch
// (requestDeadline.ts), its bytes told as they go out.

type Heard = (sent: number) => void;
/** A request body whose bytes can be heard going out. */
export type HeardBody = Blob | FormData | ArrayBuffer | ArrayBufferView<ArrayBuffer>;

const hearing = new WeakMap<object, Set<Heard>>();

/** Hears the bytes of a request body go out as the page's fetch sends it; returns what stops it. */
export function hearBodySent(body: HeardBody, heard: Heard): () => void {
  let all = hearing.get(body);
  if (!all) hearing.set(body, all = new Set());
  const listeners = all;
  listeners.add(heard);
  return () => { listeners.delete(heard); };
}

/** Whether a request body is one whose bytes can be heard going out. */
export function bodyMayBeHeard(body: BodyInit | null | undefined): body is HeardBody {
  return body instanceof Blob || body instanceof ArrayBuffer || ArrayBuffer.isView(body)
    || (typeof FormData !== "undefined" && body instanceof FormData);
}

/** Whether anyone hears the bytes of a request's body go out. */
export function bodySentHeard(body: BodyInit | null | undefined): body is HeardBody {
  return bodyMayBeHeard(body) && (hearing.get(body)?.size ?? 0) > 0;
}

function tellSent(body: object, sent: number) {
  for (const heard of [...(hearing.get(body) ?? [])]) heard(sent);
}

// Statuses whose answer carries no body: a Response made with one throws.
const NO_BODY_STATUSES = new Set([101, 103, 204, 205, 304]);

function responseHeaders(xhr: XMLHttpRequest) {
  const headers = new Headers();
  for (const line of xhr.getAllResponseHeaders().split(/\r?\n/u)) {
    const at = line.indexOf(":");
    if (at > 0) headers.append(line.slice(0, at).trim(), line.slice(at + 1).trim());
  }
  return headers;
}

/**
 * Sends a request as fetch does — its method, headers, body and signal, and
 * its answer as a Response with the address it came from — telling its
 * body's bytes to those who hear them as they go out. A request given as a
 * Request object goes by `fetcher`, telling nothing.
 */
export function fetchTellingBodySent(fetcher: typeof globalThis.fetch, input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  if (typeof XMLHttpRequest === "undefined" || !(typeof input === "string" || input instanceof URL)) return fetcher(input, init);
  const address = new URL(input, typeof location === "undefined" ? undefined : location.href).href;
  const body = init.body as XMLHttpRequestBodyInit | null | undefined;
  const signal = init.signal;
  return new Promise<Response>((resolve, reject) => {
    const aborted = () => signal?.reason ?? new DOMException("The request was aborted.", "AbortError");
    if (signal?.aborted) {
      reject(aborted());
      return;
    }
    const xhr = new XMLHttpRequest();
    const abort = () => xhr.abort();
    const settle = () => signal?.removeEventListener("abort", abort);
    xhr.open((init.method ?? "GET").toUpperCase(), address, true);
    xhr.responseType = "arraybuffer";
    xhr.withCredentials = init.credentials === "include";
    new Headers(init.headers).forEach((value, name) => xhr.setRequestHeader(name, value));
    if (body && typeof body === "object") {
      xhr.upload.addEventListener("progress", (event) => tellSent(body, event.loaded));
      xhr.upload.addEventListener("load", (event) => tellSent(body, event.loaded));
    }
    xhr.addEventListener("load", () => {
      settle();
      try {
        const response = new Response(NO_BODY_STATUSES.has(xhr.status) ? null : xhr.response as ArrayBuffer, {
          status: xhr.status, statusText: xhr.statusText, headers: responseHeaders(xhr),
        });
        const url = xhr.responseURL || address;
        Object.defineProperties(response, { url: { value: url }, redirected: { value: url !== address } });
        resolve(response);
      } catch (cause) {
        reject(new TypeError("Failed to fetch", { cause }));
      }
    });
    xhr.addEventListener("error", () => { settle(); reject(new TypeError("Failed to fetch")); });
    xhr.addEventListener("timeout", () => { settle(); reject(new TypeError("Failed to fetch")); });
    xhr.addEventListener("abort", () => { settle(); reject(aborted()); });
    signal?.addEventListener("abort", abort, { once: true });
    xhr.send(body ?? null);
  });
}
