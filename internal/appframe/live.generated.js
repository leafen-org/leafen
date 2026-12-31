// Leafen: an app's rooms go on where a proxy stops WebSockets. Written by scripts/generate-app-frame-live.mjs from shared-web/src/liveSocket.ts.
(() => {
const liveLinePath = "/api/leafen/v1/live-line";
const liveLineFrameName = ".live-line";
const liveLineKinds = {
    open: "open",
    opened: "opened",
    refused: "refused",
    text: "text",
    binary: "binary",
    close: "close",
    closed: "closed",
};
const liveLineBounds = {
    holdMs: 20000,
    partBytes: 524288,
    headBytes: 262144,
    framesMost: 512,
    linesMost: 64,
};
const NO_WORD = 1006;
const SAY_PAUSE_MS = 40;
const TRY_AGAIN_MS = [300, 1_000, 2_000];
const CUT_AFTER_MS = 6_000;
const CUT_AWAY_MS = 1_000;
const ANSWER_WAIT_MS = 15_000;
const SLOWEST_BYTES_MS = 8;
const REST_MS = 3_000;
const CLOSE_WAIT_MS = 5_000;
const LEAVING_BYTES = 60_000;
const SMALLEST_PART = 16_384;
const BROWSER_KEY = "leafen.live-line.browser";
const encoder = new TextEncoder(), decoder = new TextDecoder();
const nothing = new Uint8Array(0);
function randomKey() {
    return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
}
function browserKey() {
    try {
        const kept = localStorage.getItem(BROWSER_KEY);
        if (kept && /^[0-9a-f]{32}$/u.test(kept))
            return kept;
        const made = randomKey();
        localStorage.setItem(BROWSER_KEY, made);
        return made;
    }
    catch {
        return "";
    }
}
const liveDoor = { asked: liveLinePath, tried: liveLinePath };
const seen = () => typeof document === "undefined" || document.visibilityState === "visible";
async function askDoor(server, head, bodies, how = {}) {
    const told = encoder.encode(JSON.stringify(head));
    const body = new Uint8Array(bodies.reduce((all, { length }) => all + length, 4 + told.length));
    new DataView(body.buffer).setUint32(0, told.length);
    body.set(told, 4);
    let at = 4 + told.length;
    for (const bytes of bodies)
        (body.set(bytes, at), at += bytes.length);
    try {
        const response = await fetch(server + liveDoor.asked, { method: "POST", body, cache: "no-store", ...how });
        if (response.status !== 200)
            return { status: response.status, after: Number(response.headers.get("Retry-After")) * 1_000 || 0 };
        const whole = new Uint8Array(await response.arrayBuffer());
        const size = whole.length < 4 ? Infinity : new DataView(whole.buffer).getUint32(0);
        if (size > whole.length - 4)
            return { status: 0, after: 0 };
        const answer = JSON.parse(decoder.decode(whole.subarray(4, 4 + size)));
        return Array.isArray(answer.frames) ? { answer, bytes: whole.subarray(4 + size) } : { status: 0, after: 0 };
    }
    catch {
        return { status: 0, after: 0 };
    }
}
async function doorAnswers(server, waitMs) {
    const asked = await askDoor(server, { heard: 0, first: 1, frames: [] }, [], { signal: AbortSignal.timeout(waitMs) });
    return "answer" in asked ? "yes" : asked.status === 404 || asked.status === 405 ? "none" : "away";
}
const tabs = new Map();
function openLine(server, path, protocols, hears) {
    let tab = tabs.get(server);
    if (!tab)
        tabs.set(server, tab = new Tab(server));
    return tab.open(path, protocols, hears);
}
function closeQuietLines(server, quietMs) {
    return tabs.get(server)?.closeQuiet(quietMs) ?? true;
}
class Failing {
    tries = 0;
    since = 0;
    over() { this.tries = 0; }
    lasts(ms) {
        if (!this.tries)
            this.since = performance.now();
        return ++this.tries > 2 && performance.now() - this.since > ms;
    }
    pause() { return TRY_AGAIN_MS[Math.min(this.tries, TRY_AGAIN_MS.length) - 1]; }
}
class Tab {
    server;
    key = randomKey();
    browser = browserKey();
    fresh = true;
    over = false;
    going = false;
    wide = false;
    lines = new Map();
    made = 0;
    said = [];
    took = 0;
    heard = 0;
    part = liveLineBounds.partBytes;
    saying = false;
    saidAt = 0;
    changed = false;
    hearing = false;
    holds = null;
    wake = null;
    rest = 0;
    constructor(server) {
        this.server = server;
        if (typeof document === "undefined")
            return;
        document.addEventListener("visibilitychange", this.onSight);
        window.addEventListener("pagehide", this.onGoing);
        window.addEventListener("pageshow", this.onBack);
        this.followWide();
    }
    open(path, protocols, hears) {
        const number = ++this.made;
        const line = { hears, waiting: 0, last: performance.now(), ends: 0 };
        window.clearTimeout(this.rest);
        this.lines.set(number, line);
        this.put(number, { line: number, is: liveLineKinds.open, path, protocols }, nothing);
        void this.hear();
        return {
            send: (data) => this.message(number, data),
            close: (code, reason) => {
                if (!this.lines.has(number) || line.ends)
                    return;
                this.put(number, { line: number, is: liveLineKinds.close, ...(code ? { code, reason } : {}) }, nothing);
                line.ends = window.setTimeout(() => this.ended(number, NO_WORD, ""), CLOSE_WAIT_MS);
            },
            waiting: () => line.waiting,
        };
    }
    closeQuiet(quietMs) {
        const now = performance.now();
        for (const [number, line] of [...this.lines]) {
            if (line.waiting || now - line.last <= quietMs)
                continue;
            this.put(number, { line: number, is: liveLineKinds.close }, nothing);
            this.ended(number, NO_WORD, "");
        }
        return this.lines.size === 0;
    }
    message(number, data) {
        const line = this.lines.get(number);
        if (!line)
            return;
        line.last = performance.now();
        if (data instanceof Blob) {
            const waits = { frame: { line: number, is: liveLineKinds.binary }, bytes: null };
            this.said.push(waits);
            line.waiting += data.size;
            void data.arrayBuffer().catch(() => nothing.buffer).then((read) => {
                const at = this.said.indexOf(waits);
                if (at >= 0)
                    this.said.splice(at, 1, ...this.parts(waits.frame, new Uint8Array(read)));
                void this.say();
            });
            return;
        }
        const text = typeof data === "string";
        this.put(number, { line: number, is: text ? liveLineKinds.text : liveLineKinds.binary }, text ? encoder.encode(data) : data);
    }
    put(number, frame, bytes) {
        if (this.over)
            return;
        const line = this.lines.get(number);
        if (line)
            line.waiting += bytes.length;
        this.said.push(...this.parts(frame, bytes));
        if (this.going)
            queueMicrotask(() => this.leave());
        else
            void this.say();
    }
    parts(frame, bytes) {
        if (!bytes.length)
            return [{ frame, bytes }];
        const parts = [];
        for (let at = 0; at < bytes.length; at += this.part) {
            const part = bytes.subarray(at, at + this.part), more = at + this.part < bytes.length || frame.more;
            parts.push({ frame: { ...frame, bytes: part.length, ...(more ? { more: true } : {}) }, bytes: part });
        }
        return parts;
    }
    head(more) {
        return {
            tab: this.key, ...(this.fresh ? { fresh: true, at: this.server } : {}), ...(this.browser ? { browser: this.browser } : {}), ...(this.wide ? { wide: true } : {}),
            ...(seen() ? { seen: true } : {}), heard: this.heard, first: this.took + 1, frames: [], ...more,
        };
    }
    next(most) {
        const some = [];
        let bytes = 0;
        for (const one of this.said) {
            if (!one.bytes || some.length === liveLineBounds.framesMost || some.length > 0 && bytes + one.bytes.length > most)
                break;
            some.push(one);
            bytes += one.bytes.length;
        }
        return some;
    }
    async say() {
        if (this.saying)
            return;
        this.saying = true;
        for (const failed = new Failing(); !this.over && !this.going;) {
            const pause = this.saidAt + SAY_PAUSE_MS - performance.now();
            if (pause > 0 && seen())
                await sleep(pause);
            const some = this.next(this.part);
            if (!some.length && !this.changed)
                break;
            this.changed = false;
            this.saidAt = performance.now();
            const bodies = some.map(({ bytes }) => bytes ?? nothing);
            const size = bodies.reduce((all, { length }) => all + length, 0);
            const asked = await askDoor(this.server, this.head({ frames: some.map(({ frame }) => frame) }), bodies, { signal: AbortSignal.timeout(ANSWER_WAIT_MS + size / SLOWEST_BYTES_MS) });
            if (this.over)
                return;
            if (!("answer" in asked)) {
                if (asked.status === 413 && this.part > SMALLEST_PART)
                    this.smaller();
                else if (!await this.tryAgain(asked, failed))
                    return;
                continue;
            }
            failed.over();
            this.fresh = false;
            this.taken(asked.answer.took);
            if (some.length)
                this.wake?.();
        }
        this.saying = false;
    }
    smaller() {
        this.part = Math.max(SMALLEST_PART, this.part >> 2);
        this.said = this.said.flatMap((one) => (one.bytes ? this.parts(one.frame, one.bytes) : [one]));
    }
    taken(took) {
        while (this.took < took && this.said.length) {
            const { frame, bytes } = this.said.shift(), line = this.lines.get(frame.line);
            if (line)
                line.waiting -= bytes?.length ?? 0;
            this.took++;
        }
    }
    async hear() {
        if (this.hearing)
            return;
        this.hearing = true;
        for (const failed = new Failing(); !this.over && !this.going && this.lines.size > 0;) {
            this.holds = new AbortController();
            const late = window.setTimeout(() => this.holds?.abort(), liveLineBounds.holdMs + ANSWER_WAIT_MS);
            const asked = await askDoor(this.server, this.head({ hold: true }), [], { signal: this.holds.signal });
            window.clearTimeout(late);
            if (this.over)
                return;
            if (!("answer" in asked)) {
                if (!await this.tryAgain(asked, failed))
                    return;
                continue;
            }
            failed.over();
            this.fresh = false;
            this.taken(asked.answer.took);
            let at = 0;
            for (const [index, frame] of asked.answer.frames.entries()) {
                const bytes = asked.bytes.subarray(at, at += frame.bytes ?? 0), number = asked.answer.first + index;
                if (number !== this.heard + 1)
                    continue;
                this.heard = number;
                this.told(frame, bytes);
                await null;
            }
            if (asked.answer.again)
                await new Promise((done) => { this.wake = done; window.setTimeout(done, asked.answer.again); });
            this.wake = null;
        }
        this.hearing = false;
    }
    told(frame, bytes) {
        const line = this.lines.get(frame.line);
        if (!line)
            return;
        line.last = performance.now();
        switch (frame.is) {
            case liveLineKinds.opened: return line.hears.opened(frame.protocol ?? "");
            case liveLineKinds.text: return line.hears.message(decoder.decode(bytes));
            case liveLineKinds.binary: return line.hears.message(bytes.slice());
            case liveLineKinds.refused: return this.ended(frame.line, NO_WORD, "");
            case liveLineKinds.closed: return this.ended(frame.line, frame.code ?? NO_WORD, frame.reason ?? "");
        }
    }
    ended(number, code, reason) {
        const line = this.lines.get(number);
        if (!line)
            return;
        window.clearTimeout(line.ends);
        this.lines.delete(number);
        if (!this.lines.size && !this.over)
            this.rest = window.setTimeout(() => { if (!this.lines.size)
                this.end(); }, REST_MS);
        line.hears.closed(code, reason);
    }
    async tryAgain({ status, after }, failed) {
        const none = status === 410 || this.fresh;
        if (none)
            this.fresh = true;
        if (none || failed.lasts(status === 502 ? CUT_AWAY_MS : CUT_AFTER_MS)) {
            this.end();
            return false;
        }
        await sleep(Math.max(Math.min(after, 5_000), failed.pause()));
        return !this.over;
    }
    end() {
        if (this.over)
            return;
        this.over = true;
        if (tabs.get(this.server) === this)
            tabs.delete(this.server);
        document.removeEventListener("visibilitychange", this.onSight);
        window.removeEventListener("pagehide", this.onGoing);
        window.removeEventListener("pageshow", this.onBack);
        this.holds?.abort();
        this.wake?.();
        if (!this.fresh)
            this.leave();
        for (const number of [...this.lines.keys()])
            this.ended(number, NO_WORD, "");
    }
    leave() {
        const some = this.next(LEAVING_BYTES);
        void askDoor(this.server, this.head({ leaving: true, frames: some.map(({ frame }) => frame) }), some.map(({ bytes }) => bytes ?? nothing), { keepalive: true })
            .then((asked) => { if ("answer" in asked)
            this.taken(asked.answer.took); });
    }
    onSight = () => {
        if (!this.lines.size)
            return;
        this.changed = true;
        this.wake?.();
        void this.say();
    };
    onGoing = () => {
        if (!this.lines.size)
            return;
        this.going = true;
        this.leave();
    };
    onBack = (event) => {
        if (event.persisted && this.going)
            this.end();
    };
    followWide() {
        try {
            const watch = new PerformanceObserver((list) => {
                for (const entry of list.getEntries()) {
                    if (!entry.name.endsWith(liveLinePath) || !entry.nextHopProtocol)
                        continue;
                    this.wide = /^h[23]/u.test(entry.nextHopProtocol);
                    watch.disconnect();
                }
            });
            watch.observe({ type: "resource" });
        }
        catch {
        }
    }
}
function sleep(ms) {
    return new Promise((done) => { window.setTimeout(done, ms); });
}
const BrowserSocket = globalThis.WebSocket;
const STOPPED_KEY = "leafen.live-line.stopped";
const DOOR_WAIT_MS = 5_000;
const OPEN_WAIT_MS = 8_000;
const OPEN_ANSWERS = 6;
const OPENS_MS = 30_000;
const AWAY_MS = 10_000;
const NO_DOOR_MS = 10 * 60_000;
const FIRST_TRY_MS = 2_000;
const TRY_MS = 5 * 60_000;
const SHOWN_TRY_MS = 30_000;
const QUIET_MS = 1_500;
const stoppedHere = new Map();
const notUntil = new Map();
const asking = new Map();
const trying = new Set();
function remembered() {
    try {
        const kept = JSON.parse(localStorage.getItem(STOPPED_KEY) ?? "{}");
        return typeof kept === "object" && kept !== null ? kept : {};
    }
    catch {
        return {};
    }
}
function remember(server, stopped) {
    if (stopped)
        stoppedHere.set(server, Date.now());
    else
        stoppedHere.delete(server);
    try {
        const kept = remembered();
        if (stopped)
            kept[server] = Date.now();
        else
            delete kept[server];
        if (Object.keys(kept).length)
            localStorage.setItem(STOPPED_KEY, JSON.stringify(kept));
        else
            localStorage.removeItem(STOPPED_KEY);
    }
    catch {
    }
}
function goesByRequests(server) {
    if (!stoppedHere.has(server) && !(server in remembered()))
        return false;
    comeBack(server);
    return true;
}
function opens(server, answerMs, none = false) {
    return new Promise((done) => {
        let socket;
        try {
            socket = new BrowserSocket(server.replace(/^http/u, "ws") + `${liveDoor.tried}?at=${encodeURIComponent(server)}${none ? "&door=none" : ""}`);
        }
        catch {
            return done(true);
        }
        const end = (opened) => {
            window.clearTimeout(late);
            socket.onopen = socket.onclose = null;
            socket.close();
            done(opened);
        };
        const late = window.setTimeout(() => end(false), Math.max(OPEN_WAIT_MS, answerMs * OPEN_ANSWERS));
        socket.onopen = () => end(true);
        socket.onclose = () => end(false);
    });
}
async function find(server) {
    const not = (forMs) => {
        notUntil.set(server, Date.now() + forMs);
        return false;
    };
    if (navigator.onLine === false)
        return not(0);
    const began = performance.now(), answered = await doorAnswers(server, DOOR_WAIT_MS);
    if (answered !== "yes")
        return not(answered === "none" ? NO_DOOR_MS : AWAY_MS);
    if (await opens(server, performance.now() - began))
        return not(OPENS_MS);
    if (await doorAnswers(server, DOOR_WAIT_MS) !== "yes")
        return not(AWAY_MS);
    remember(server, true);
    return true;
}
function findStopped(server) {
    if (goesByRequests(server))
        return Promise.resolve(true);
    if (Date.now() < (notUntil.get(server) ?? 0))
        return Promise.resolve(false);
    let found = asking.get(server);
    if (!found) {
        found = find(server).finally(() => asking.delete(server));
        asking.set(server, found);
    }
    return found;
}
async function liveWayAt(server, answers) {
    if (window.location.protocol === "https:" && server.startsWith("http:"))
        return "unknown";
    if (!await answers())
        return "unknown";
    const began = performance.now(), door = await doorAnswers(server, DOOR_WAIT_MS);
    if (await opens(server, performance.now() - began, door !== "yes"))
        return "websockets";
    return !await answers() ? "unknown" : door === "yes" ? "requests" : "none";
}
function comeBack(server) {
    if (trying.has(server) || typeof document === "undefined")
        return;
    trying.add(server);
    let timer = window.setTimeout(attempt, FIRST_TRY_MS), triedAt = performance.now(), busy = false;
    const shown = () => { if (document.visibilityState === "visible" && performance.now() - triedAt > SHOWN_TRY_MS)
        void attempt(); };
    document.addEventListener("visibilitychange", shown);
    async function attempt() {
        if (busy)
            return;
        busy = true;
        window.clearTimeout(timer);
        triedAt = performance.now();
        if (document.visibilityState === "visible" && await opens(server, 0)) {
            document.removeEventListener("visibilitychange", shown);
            trying.delete(server);
            remember(server, false);
            closeAsQuiet(server);
            return;
        }
        busy = false;
        timer = window.setTimeout(attempt, TRY_MS);
    }
}
function closeAsQuiet(server) {
    if (!closeQuietLines(server, QUIET_MS))
        window.setTimeout(() => closeAsQuiet(server), QUIET_MS);
}
const liveServer = { opens: () => null, closed: () => null };
const LONG_OPENING_MS = 8_000;
const SAME_OPENING_MS = 3_500;
class LiveSocket extends EventTarget {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSING = 2;
    static CLOSED = 3;
    CONNECTING = 0;
    OPEN = 1;
    CLOSING = 2;
    CLOSED = 3;
    url;
    extensions = "";
    protocol = "";
    offers;
    server;
    began = performance.now();
    socket = null;
    line = null;
    late = 0;
    state = 0;
    kind = "blob";
    handlers = new Map();
    constructor(url, protocols = []) {
        super();
        const address = new URL(url, window.location.href);
        address.protocol = address.protocol.replace(/^http/u, "ws");
        this.url = address.href;
        this.offers = typeof protocols === "string" ? [protocols] : [...protocols];
        this.server = address.origin.replace(/^ws/u, "http");
        const begin = () => {
            if (goesByRequests(this.server))
                this.byRequests();
            else
                this.bySocket();
        };
        const told = liveServer.opens(this.offers, this.server);
        if (!told)
            begin();
        else
            void told.then((its) => {
                if (this.state !== 0)
                    return;
                if (its)
                    begin();
                else
                    this.cut();
            });
    }
    get readyState() { return this.state === 1 && this.socket ? this.socket.readyState : this.state; }
    get binaryType() { return this.kind; }
    set binaryType(kind) {
        this.kind = kind;
        if (this.socket)
            this.socket.binaryType = kind;
    }
    get bufferedAmount() { return this.socket?.bufferedAmount ?? this.line?.waiting() ?? 0; }
    get onopen() { return this.handler("open"); }
    set onopen(handler) { this.handle("open", handler); }
    get onmessage() { return this.handler("message"); }
    set onmessage(handler) { this.handle("message", handler); }
    get onerror() { return this.handler("error"); }
    set onerror(handler) { this.handle("error", handler); }
    get onclose() { return this.handler("close"); }
    set onclose(handler) { this.handle("close", handler); }
    send(data) {
        if (this.readyState === 0)
            throw new DOMException("Still in CONNECTING state.", "InvalidStateError");
        if (this.socket)
            return this.socket.send(data);
        if (this.readyState !== 1)
            return;
        this.line?.send(typeof data === "string" || data instanceof Blob ? data
            : new Uint8Array(ArrayBuffer.isView(data) ? data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength) : data.slice(0)));
    }
    close(code, reason) {
        if (code !== undefined && code !== 1000 && !(code >= 3000 && code <= 4999)) {
            throw new DOMException(`The close code must be 1000, or from 3000 to 4999: ${code}.`, "InvalidAccessError");
        }
        if (this.readyState >= 2)
            return;
        const opened = this.readyState === 1;
        this.state = 2;
        if (this.socket)
            this.socket.close(code, reason);
        else if (this.line)
            this.line.close(code, reason);
        else if (!opened)
            queueMicrotask(() => this.cut());
    }
    handler(type) { return (this.handlers.get(type) ?? null); }
    handle(type, handler) {
        if (!this.handlers.has(type))
            super.addEventListener(type, (event) => this.handlers.get(type)?.call(this, event));
        this.handlers.set(type, handler);
    }
    bySocket() {
        const socket = new BrowserSocket(this.url, this.offers);
        socket.binaryType = this.kind;
        this.socket = socket;
        this.late = window.setTimeout(() => {
            if (this.state === 0)
                void findStopped(this.server).then((stopped) => { if (stopped)
                    this.leaveSocket(socket); });
        }, LONG_OPENING_MS);
        socket.onopen = () => {
            window.clearTimeout(this.late);
            this.opened(socket.protocol);
        };
        socket.onmessage = ({ data }) => this.dispatchEvent(new MessageEvent("message", { data, origin: this.server }));
        let failed = false;
        socket.onerror = () => {
            failed = true;
            if (this.state !== 0)
                this.dispatchEvent(new Event("error"));
        };
        socket.onclose = ({ code, reason, wasClean }) => {
            window.clearTimeout(this.late);
            if (this.state !== 0)
                return this.closedByServer(code, reason, wasClean);
            this.socket = null;
            void findStopped(this.server).then((stopped) => {
                if (this.state !== 0)
                    return;
                if (stopped && performance.now() - this.began < SAME_OPENING_MS)
                    return this.byRequests();
                if (failed)
                    this.dispatchEvent(new Event("error"));
                this.closedByServer(code, reason, wasClean);
            });
        };
    }
    leaveSocket(socket) {
        if (this.state !== 0 || this.socket !== socket)
            return;
        socket.onopen = socket.onmessage = socket.onerror = socket.onclose = null;
        socket.close();
        this.socket = null;
        this.cut();
    }
    byRequests() {
        const { pathname, search } = new URL(this.url);
        this.line = openLine(this.server, pathname + search, this.offers, {
            opened: (protocol) => { if (this.state === 0)
                this.opened(protocol); },
            message: (data) => {
                if (this.state !== 1)
                    return;
                const said = typeof data === "string" ? data : this.kind === "arraybuffer" ? data.buffer : new Blob([data]);
                this.dispatchEvent(new MessageEvent("message", { data: said, origin: this.server }));
            },
            closed: (code, reason) => (code === NO_WORD ? this.cut() : this.closedByServer(code, reason, true)),
        });
    }
    opened(protocol) {
        this.protocol = protocol;
        this.state = 1;
        this.dispatchEvent(new Event("open"));
    }
    closedByServer(code, reason, wasClean) {
        const told = liveServer.closed(code, this.offers, this.server);
        if (!told)
            return this.closed(code, reason, wasClean);
        void told.then((its) => (its ? this.closed(code, reason, wasClean) : this.cut()));
    }
    closed(code, reason, wasClean) {
        if (this.state === 3)
            return;
        this.state = 3;
        this.dispatchEvent(new CloseEvent("close", { code, reason, wasClean }));
    }
    cut() {
        if (this.state === 3)
            return;
        this.dispatchEvent(new Event("error"));
        this.closed(NO_WORD, "", false);
    }
}
function standForWebSockets(paths) {
    const before = globalThis.WebSocket;
    const stands = new Proxy(before, {
        construct(target, given, made) {
            let ours = false;
            try {
                ours = made === stands && paths.test(new URL(given[0], window.location.href).pathname);
            }
            catch {
            }
            return ours ? new LiveSocket(...given) : Reflect.construct(target, given, made === stands ? target : made);
        },
    });
    globalThis.WebSocket = stands;
}
const here = new URL(document.currentScript.src).pathname, plugin = here.startsWith("/apps-frame/");
const rooms = plugin ? "/api/leafen/v1/app-rooms/" : "/a/_platform/rooms/";
liveDoor.tried = rooms + liveLineFrameName;
liveDoor.asked = plugin ? here.slice(0, here.lastIndexOf("/") + 1) + liveLineFrameName : liveDoor.tried;
standForWebSockets(new RegExp(`^${rooms}`, "u"));
})();
