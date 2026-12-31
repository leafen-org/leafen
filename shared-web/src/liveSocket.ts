// Every live connection of a screen's — a page's room, the messenger's line,
// an app's — opens as this: a WebSocket, which where a proxy before the
// server stops those goes by plain requests instead (liveWay.ts,
// liveLine.ts). What opens one can't tell which it is, and needn't: it opens,
// says, hears and closes as a WebSocket does, by the same codes. A screen
// that opened a WebSocket of its own would be offline behind such a proxy,
// so the build stops at one (scripts/check-web-app-boundaries.mjs), and what
// opens its own is had to open this (standForWebSockets).
import { NO_WORD, openLine, type Line } from "./liveLine";
import { BrowserSocket, findStopped, goesByRequests } from "./liveWay";
import { liveServer } from "./liveServer";

// One not opened after this long may be left waiting by a proxy: it is found
// out beside it, and a WebSocket that opens meanwhile is it all the same.
const LONG_OPENING_MS = 8_000;
// Found stopped sooner than this it goes on by plain requests as it is; later
// it closes, for what opens it to say anew where from: an address may hold a
// ticket or a time.
const SAME_OPENING_MS = 3_500;

type Handler = ((this: WebSocket, event: never) => unknown) | null;

/** Its listeners hear the events a WebSocket's do. */
export interface LiveSocket {
  addEventListener<Type extends keyof WebSocketEventMap>(type: Type, heard: (this: WebSocket, event: WebSocketEventMap[Type]) => unknown, how?: boolean | AddEventListenerOptions): void;
  removeEventListener<Type extends keyof WebSocketEventMap>(type: Type, heard: (this: WebSocket, event: WebSocketEventMap[Type]) => unknown, how?: boolean | EventListenerOptions): void;
}

export class LiveSocket extends EventTarget implements WebSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  readonly CONNECTING = 0;
  readonly OPEN = 1;
  readonly CLOSING = 2;
  readonly CLOSED = 3;

  readonly url: string;
  readonly extensions = "";
  protocol = "";

  private readonly offers: string[];
  private readonly server: string;
  private readonly began = performance.now();
  private socket: WebSocket | null = null;
  private line: Line | null = null;
  private late = 0;
  private state: 0 | 1 | 2 | 3 = 0;
  private kind: BinaryType = "blob";
  private readonly handlers = new Map<string, Handler>();

  constructor(url: string | URL, protocols: string | string[] = []) {
    super();
    const address = new URL(url, window.location.href);
    address.protocol = address.protocol.replace(/^http/u, "ws");
    this.url = address.href;
    this.offers = typeof protocols === "string" ? [protocols] : [...protocols];
    this.server = address.origin.replace(/^ws/u, "http");
    const begin = () => {
      if (goesByRequests(this.server)) this.byRequests();
      else this.bySocket();
    };
    // One that opens with a sign-in opens at that sign-in's own server alone (serverHere.ts).
    const told = liveServer.opens(this.offers, this.server);
    if (!told) begin();
    else void told.then((its) => {
      if (this.state !== 0) return;
      if (its) begin();
      else this.cut();
    });
  }

  // The WebSocket's own while it is one: closing, as the server closes it, before it tells.
  get readyState(): 0 | 1 | 2 | 3 { return this.state === 1 && this.socket ? this.socket.readyState as 1 | 2 | 3 : this.state; }

  get binaryType(): BinaryType { return this.kind; }
  set binaryType(kind: BinaryType) {
    this.kind = kind;
    if (this.socket) this.socket.binaryType = kind;
  }

  get bufferedAmount(): number { return this.socket?.bufferedAmount ?? this.line?.waiting() ?? 0; }

  get onopen(): WebSocket["onopen"] { return this.handler("open"); }
  set onopen(handler: WebSocket["onopen"]) { this.handle("open", handler); }
  get onmessage(): WebSocket["onmessage"] { return this.handler("message"); }
  set onmessage(handler: WebSocket["onmessage"]) { this.handle("message", handler); }
  get onerror(): WebSocket["onerror"] { return this.handler("error"); }
  set onerror(handler: WebSocket["onerror"]) { this.handle("error", handler); }
  get onclose(): WebSocket["onclose"] { return this.handler("close"); }
  set onclose(handler: WebSocket["onclose"]) { this.handle("close", handler); }

  send(data: string | Blob | BufferSource): void {
    if (this.readyState === 0) throw new DOMException("Still in CONNECTING state.", "InvalidStateError");
    if (this.socket) return this.socket.send(data);
    if (this.readyState !== 1) return;
    // What is said is kept till it is taken: a copy, as its maker may write over it.
    this.line?.send(typeof data === "string" || data instanceof Blob ? data
      : new Uint8Array(ArrayBuffer.isView(data) ? data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength) as ArrayBuffer : data.slice(0)));
  }

  close(code?: number, reason?: string): void {
    if (code !== undefined && code !== 1000 && !(code >= 3000 && code <= 4999)) {
      throw new DOMException(`The close code must be 1000, or from 3000 to 4999: ${code}.`, "InvalidAccessError");
    }
    if (this.readyState >= 2) return;
    const opened = this.readyState === 1;
    this.state = 2;
    if (this.socket) this.socket.close(code, reason);
    else if (this.line) this.line.close(code, reason);
    // Not open yet and being found out: there is nothing to close.
    else if (!opened) queueMicrotask(() => this.cut());
  }

  private handler(type: string): never { return (this.handlers.get(type) ?? null) as never; }

  // As a WebSocket's, a handler is called in the place the first one of its type took among the listeners.
  private handle(type: string, handler: unknown): void {
    if (!this.handlers.has(type)) super.addEventListener(type, (event) => this.handlers.get(type)?.call(this, event as never));
    this.handlers.set(type, handler as Handler);
  }

  private bySocket(): void {
    const socket = new BrowserSocket(this.url, this.offers);
    socket.binaryType = this.kind;
    this.socket = socket;
    this.late = window.setTimeout(() => {
      if (this.state === 0) void findStopped(this.server).then((stopped) => { if (stopped) this.leaveSocket(socket); });
    }, LONG_OPENING_MS);
    socket.onopen = () => {
      window.clearTimeout(this.late);
      this.opened(socket.protocol);
    };
    socket.onmessage = ({ data }) => this.dispatchEvent(new MessageEvent("message", { data, origin: this.server }));
    let failed = false;
    socket.onerror = () => {
      failed = true;
      if (this.state !== 0) this.dispatchEvent(new Event("error"));
    };
    socket.onclose = ({ code, reason, wasClean }) => {
      window.clearTimeout(this.late);
      if (this.state !== 0) return this.closedByServer(code, reason, wasClean);
      // It never opened: the server refused it, is away, or a proxy stops them all.
      this.socket = null;
      void findStopped(this.server).then((stopped) => {
        if (this.state !== 0) return;
        if (stopped && performance.now() - this.began < SAME_OPENING_MS) return this.byRequests();
        if (failed) this.dispatchEvent(new Event("error"));
        this.closedByServer(code, reason, wasClean);
      });
    };
  }

  private leaveSocket(socket: WebSocket): void {
    if (this.state !== 0 || this.socket !== socket) return;
    socket.onopen = socket.onmessage = socket.onerror = socket.onclose = null;
    socket.close();
    this.socket = null;
    this.cut();
  }

  private byRequests(): void {
    const { pathname, search } = new URL(this.url);
    this.line = openLine(this.server, pathname + search, this.offers, {
      opened: (protocol) => { if (this.state === 0) this.opened(protocol); },
      message: (data) => {
        if (this.state !== 1) return;
        const said = typeof data === "string" ? data : this.kind === "arraybuffer" ? data.buffer : new Blob([data]);
        this.dispatchEvent(new MessageEvent("message", { data: said, origin: this.server }));
      },
      closed: (code, reason) => (code === NO_WORD ? this.cut() : this.closedByServer(code, reason, true)),
    });
  }

  private opened(protocol: string): void {
    this.protocol = protocol;
    this.state = 1;
    this.dispatchEvent(new Event("open"));
  }

  // A close doesn't say which server gave it. One that says the sign-in ended is asked about: another server's, at the
  // same address for now, is a connection lost.
  private closedByServer(code: number, reason: string, wasClean: boolean): void {
    const told = liveServer.closed(code, this.offers, this.server);
    if (!told) return this.closed(code, reason, wasClean);
    void told.then((its) => (its ? this.closed(code, reason, wasClean) : this.cut()));
  }

  private closed(code: number, reason: string, wasClean: boolean): void {
    if (this.state === 3) return;
    this.state = 3;
    this.dispatchEvent(new CloseEvent("close", { code, reason, wasClean }));
  }

  /** Ends as a connection lost does. */
  private cut(): void {
    if (this.state === 3) return;
    this.dispatchEvent(new Event("error"));
    this.closed(NO_WORD, "", false);
  }
}

/**
 * Has what opens a WebSocket by itself — a library's code, an app's — open
 * the live connection above at the paths given: the page's WebSocket is this
 * there, and the browser's own at any other address.
 */
export function standForWebSockets(paths: RegExp): void {
  const before = globalThis.WebSocket;
  const stands: typeof WebSocket = new Proxy(before, {
    construct(target, given: ConstructorParameters<typeof WebSocket>, made) {
      let ours = false;
      try {
        ours = made === stands && paths.test(new URL(given[0], window.location.href).pathname);
      } catch {
        // No address: the browser's own says so.
      }
      return ours ? new LiveSocket(...given) : Reflect.construct(target, given, made === stands ? target : made) as WebSocket;
    },
  });
  globalThis.WebSocket = stands;
}
