// The window in which a service has its person prove again that it is them,
// right before what can't be taken back or to go into a place that holds a
// whole organization (reauth.ts): the same one over every
// service's screen, in the service's own light or dark and type. It shows one
// way at a time — the password, or where the account has none the next it has
// — with the others a press away, and gives the proof once the server took
// what they gave. An outside login opens in a window of its own (companyLogin.ts).
//
// It is drawn straight into the page's body, as the browser's own modal
// dialog, over whatever the screen has open: what is under it is out of
// reach until it closes, and the focus goes back where it was.
import { loadSession } from "./authSessionStore";
import { PasskeyDeviceUnsupported, PasskeyPromptCancelled, PasskeyPromptRefused, browserPasskeysAvailable } from "./passkeyPrompt";
import { companyLoginRoad, openCompanyLoginWindow } from "./companyLogin";
import { ReauthRefused, proveReauth, proveReauthByCompany, proveReauthByPasskey, readReauthWays, type ReauthAnswer, type ReauthWays } from "./reauth";
import { languageRead, wordsFrom } from "./sharedWords";
import "./reauthWindow.css";
import en from "./locales/en/reauth.json";

/** What the window is asked for: the action the proof is made for, and how the service words it. */
export type ReauthAsk = {
  /** The action's name, the same the service's server takes the proof for. */
  action: string;
  /** What is about to be done, as a question or a title; "Confirm it's you" without it. */
  title?: string;
  /** What that means, a line or two. */
  words?: string;
  /** The word on the button that does it; "Confirm" without it. */
  confirm?: string;
  /** It can't be undone: the button is red. */
  danger?: boolean;
  /**
   * It opens a place rather than does what can't be undone (the server's
   * TakeReauthToOpen): an account with nothing to prove itself with but being
   * signed in is asked nothing, and the window answers "" — no proof needed.
   */
  opens?: boolean;
  /** The language the service's screen is in; the person's for Leafen without it. */
  language?: string;
};

type Way = "password" | "passkey" | "code" | "company" | "serverName";
type Words = ReturnType<typeof wordsIn>;
const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/reauth.json", { eager: true }), en);

/**
 * Has the person prove it is them, in a window over the page: the proof for
 * the action, "" where opening a place asks them nothing, or null where they
 * closed it.
 */
export function askReauth(ask: ReauthAsk): Promise<string | null> {
  return new Promise((answer) => new ReauthWindow(ask, answer));
}

function element<Tag extends keyof HTMLElementTagNameMap>(tag: Tag, className: string, text?: string): HTMLElementTagNameMap[Tag] {
  const made = document.createElement(tag);
  if (className) made.className = className;
  if (text !== undefined) made.textContent = text;
  return made;
}

function button(className: string, text: string, press?: () => void): HTMLButtonElement {
  const made = element("button", className, text);
  made.type = press ? "button" : "submit";
  if (press) made.addEventListener("click", press);
  return made;
}

/** The words of a login that names its provider, by a company login's that stand in the same places. */
const GOOGLE = {
  companyLabel: "googleLabel", useCompany: "useGoogle", companyOpen: "googleOpen", companyAsking: "googleAsking", companyLeft: "googleLeft",
  companyOther: "googleOther", companyFailed: "googleFailed", companyStuckAdministrator: "googleStuckAdministrator", companyElsewhere: "googleElsewhere",
  companyInApp: "googleInApp",
} as const;

let windows = 0;

class ReauthWindow {
  private readonly dialog = element("dialog", "leafen-reauth");
  private readonly form = element("form", "leafen-reauth-form");
  private readonly part = element("div", "leafen-reauth-part");
  private readonly said = element("p", "leafen-reauth-said");
  private readonly others = element("div", "leafen-reauth-others");
  private readonly confirm: HTMLButtonElement;
  private readonly cancel: HTMLButtonElement;
  private readonly words: Words;
  private readonly id = `leafen-reauth-${++windows}`;
  private ways: ReauthWays | null = null;
  private way: Way | null = null;
  private field: HTMLInputElement | null = null;
  private prompt: AbortController | null = null;
  private busy = false;
  private proof: string | null = null;

  constructor(private readonly ask: ReauthAsk, answer: (proof: string | null) => void) {
    const language = languageRead(ask.language);
    this.words = wordsIn(language);
    this.confirm = button("leafen-reauth-confirm", ask.confirm ?? this.words("confirm"));
    if (ask.danger) this.confirm.dataset.danger = "true";
    this.cancel = button("leafen-reauth-cancel", this.words("cancel"), () => this.close());
    this.dialog.lang = language;
    // Over a window of the pages, which shuts what lies outside it (web/src/lib/modalFocus.ts), it stays open to the
    // focus and to a screen reader: without this its field took neither a press nor a key.
    this.dialog.dataset.reactAriaTopLayer = "true";
    this.dialog.setAttribute("aria-labelledby", `${this.id}-title`);
    this.said.id = `${this.id}-said`;
    this.said.setAttribute("role", "alert");
    const title = element("h2", "leafen-reauth-title", ask.title ?? this.words("title"));
    title.id = `${this.id}-title`;
    const acts = element("div", "leafen-reauth-acts");
    acts.append(this.cancel, this.confirm);
    this.form.noValidate = true;
    this.form.append(title, ...(ask.words ? [element("p", "leafen-reauth-words", ask.words)] : []), this.part, this.said, this.others, acts);
    this.dialog.append(this.form);
    this.form.addEventListener("submit", (event) => {
      event.preventDefault();
      void this.submit();
    });
    // Its keys and presses are its own: none reaches the screen under it.
    for (const kind of ["keydown", "keyup", "keypress", "click", "mousedown", "pointerdown", "paste"]) {
      this.dialog.addEventListener(kind, (event) => event.stopPropagation());
    }
    // Escape, and a press outside it, close it but while the server checks an answer.
    this.dialog.addEventListener("cancel", (event) => { if (this.held()) event.preventDefault(); });
    this.dialog.addEventListener("mousedown", (event) => { if (event.target === this.dialog && !this.held()) this.close(); });
    this.dialog.addEventListener("close", () => {
      this.prompt?.abort();
      this.dialog.remove();
      answer(this.proof);
    });
    document.body.append(this.dialog);
    this.dialog.showModal();
    void this.read();
  }

  private close(): void {
    this.dialog.close();
  }

  /** The server is checking what was typed; a passkey's prompt and the company's window can be left. */
  private held(): boolean {
    return this.busy && this.way !== "passkey" && this.way !== "company";
  }

  /** The words about the login the person goes through again, by which one it is. */
  private login(words: keyof typeof GOOGLE): string {
    if (this.ways?.login === "google") return this.words(GOOGLE[words]);
    return this.words(words === "companyLabel" && this.ways?.login ? "linkedLabel" : words);
  }

  /** Reads the ways the person has, and shows the first. */
  private async read(): Promise<void> {
    this.say("");
    this.part.replaceChildren(element("p", "leafen-reauth-reading", this.words("checking")));
    this.others.replaceChildren();
    this.confirm.hidden = false;
    this.confirm.disabled = true;
    try {
      this.ways = await readReauthWays();
    } catch (error) {
      if (!this.dialog.open) return;
      this.part.replaceChildren();
      this.confirm.hidden = true;
      this.others.replaceChildren(button("leafen-reauth-other", this.words("again"), () => void this.read()));
      this.say(this.why(error));
      return;
    }
    if (!this.dialog.open) return;
    // The server's name, the one answer of an account with no way, proves
    // nothing being signed in doesn't: opening a place takes no proof of it.
    if (this.ask.opens && this.ways.serverName) {
      this.proof = "";
      return this.close();
    }
    this.show(this.offered()[0] ?? null);
  }

  /** The ways that work here, the first the one shown first. */
  private offered(): Way[] {
    const { password, passkey, code, sso, serverName } = this.ways ?? {};
    const ways: Way[] = [];
    if (password) ways.push("password");
    // A browser with no passkeys of its own offers none while another way is there.
    if (passkey && (browserPasskeysAvailable() || !(password || code || sso))) ways.push("passkey");
    if (code) ways.push("code");
    if (sso) ways.push("company");
    return ways.length || !serverName ? ways : ["serverName"];
  }

  /** Shows a way; none, why the person can't prove it here. */
  private show(way: Way | null): void {
    this.prompt?.abort();
    this.way = way;
    this.field = null;
    this.say("");
    if (!way) {
      this.part.replaceChildren();
      this.others.replaceChildren();
      this.confirm.hidden = true;
      this.say(!this.ways?.ssoOff ? this.words("elsewhere") : this.words(this.ways.administrator ? "companyOffAdministrator" : "companyOff"));
      this.cancel.focus();
      return;
    }
    // The company's login comes back to a browser at the server's own address alone.
    const at = this.ways?.ssoOrigin ?? "";
    const road = companyLoginRoad();
    const away = way !== "company" ? "" : road === "none" ? this.login("companyInApp")
      : road === "window" && at && at !== window.location.origin ? this.login("companyElsewhere").replace("{{origin}}", at) : "";
    if (way === "passkey" || way === "company") {
      this.part.replaceChildren(element("p", "leafen-reauth-label", away || (way === "passkey" ? this.words("passkeyLabel") : this.login("companyLabel"))));
    } else {
      this.part.replaceChildren(...this.fieldOf(way));
    }
    const names = { password: "usePassword", passkey: "usePasskey", code: "useCode", company: "useCompany", serverName: "serverName" } as const;
    this.others.replaceChildren(...this.offered().filter((other) => other !== way).map((other) =>
      button("leafen-reauth-other", other === "company" ? this.login("useCompany") : this.words(names[other]), () => {
        this.show(other);
        // A passkey asked for by name is asked at once.
        if (other === "passkey") void this.submit();
      })));
    this.confirm.hidden = away !== "";
    this.confirm.textContent = way === "passkey" ? this.words("usePasskey") : way === "company" ? this.login("companyOpen")
      : this.ask.confirm ?? this.words("confirm");
    this.ready();
    if (away) this.cancel.focus();
    else this.focus();
  }

  private fieldOf(way: Exclude<Way, "passkey" | "company">): HTMLElement[] {
    const label = element("label", "leafen-reauth-label",
      way === "serverName" ? this.words("serverName").replace("{{name}}", this.ways?.serverName ?? "") : this.words(way));
    const field = element("input", "leafen-reauth-field");
    field.id = label.htmlFor = `${this.id}-field`;
    field.type = way === "password" ? "password" : "text";
    field.autocomplete = way === "password" ? "current-password" : way === "code" ? "one-time-code" : "off";
    if (way === "code") {
      field.inputMode = "numeric";
      field.maxLength = 8;
    }
    if (way === "serverName") field.spellcheck = false;
    field.setAttribute("aria-describedby", this.said.id);
    field.addEventListener("input", () => {
      this.say("");
      this.ready();
    });
    this.field = field;
    const parts: HTMLElement[] = [label, field];
    const email = loadSession()?.user.email;
    if (way === "password" && email) {
      // The account's name, for a password manager to fill the password by.
      const name = element("input", "");
      name.type = "text";
      name.autocomplete = "username";
      name.value = email;
      name.hidden = name.readOnly = true;
      parts.unshift(name);
    }
    return parts;
  }

  /** The button goes once there is something to send. */
  private ready(): void {
    this.confirm.disabled = this.busy || (this.field !== null && this.field.value.trim() === "");
    for (const other of this.others.querySelectorAll("button")) other.disabled = this.busy;
    this.cancel.disabled = this.held();
    if (this.field) this.field.disabled = this.busy;
    this.dialog.setAttribute("aria-busy", String(this.busy));
  }

  private focus(): void {
    // A touch screen's field opens with the keyboard down.
    if (this.field && !window.matchMedia("(pointer: coarse)").matches) this.field.focus();
    else if (this.field) this.dialog.focus();
    else this.confirm.focus();
  }

  private say(line: string): void {
    this.said.textContent = line;
    this.said.hidden = line === "";
    if (line && this.field) this.field.setAttribute("aria-invalid", "true");
    else this.field?.removeAttribute("aria-invalid");
  }

  private async submit(): Promise<void> {
    const way = this.way;
    if (!way || this.busy || (this.field && this.field.value.trim() === "")) return;
    const given = this.field?.value ?? "";
    // One begun before gives way to it; opened while the press still counts.
    if (way === "company") this.prompt?.abort();
    const byApp = way === "company" && companyLoginRoad() === "app";
    const company = way === "company" && !byApp ? openCompanyLoginWindow() : null;
    if (way === "company" && !byApp && !company) return this.say(this.words("companyBlocked"));
    this.busy = true;
    this.say("");
    const named = this.confirm.textContent;
    this.confirm.textContent = way === "company" ? this.login("companyAsking") : this.words(way === "passkey" ? "passkeyAsking" : "checking");
    this.ready();
    const prompt = way === "passkey" || way === "company" ? new AbortController() : null;
    this.prompt = prompt;
    // Back without finishing: said so, with the button to start again; the window may finish yet.
    const left = () => {
      if (!this.dialog.open || prompt?.signal.aborted) return;
      this.busy = false;
      this.confirm.textContent = named;
      this.ready();
      this.say(this.orElse(this.login("companyLeft")));
    };
    try {
      this.proof = way === "company" && prompt ? await proveReauthByCompany(this.ask.action, company, prompt.signal, left)
        : prompt ? await proveReauthByPasskey(this.ask.action, prompt.signal)
          : await proveReauth(this.ask.action, this.answerOf(way, given));
      // Closed meanwhile, it goes unused and ends by itself.
      if (this.dialog.open) return this.close();
      this.proof = null;
    } catch (error) {
      if (!this.dialog.open || prompt?.signal.aborted) return;
      this.busy = false;
      this.confirm.textContent = named;
      this.ready();
      this.say(this.why(error));
      if (this.field) {
        this.field.focus();
        this.field.select();
      } else {
        this.confirm.focus();
      }
      // What the account can prove itself with changed meanwhile, on another device.
      if (error instanceof ReauthRefused && error.why === "missing") void this.read();
    }
  }

  private answerOf(way: Way, given: string): ReauthAnswer {
    if (way === "password") return { password: given };
    return way === "code" ? { code: given.trim() } : { serverName: given.trim() };
  }

  /** Why the company's login came to nothing, and what else there is to do: an administrator's to do, or to ask one for. */
  private orElse(why: string): string {
    return `${why} ${this.ways?.administrator ? this.login("companyStuckAdministrator") : this.words("companyStuck")}`;
  }

  private why(error: unknown): string {
    if (error instanceof PasskeyDeviceUnsupported) return this.words("passkeyDevice");
    if (error instanceof PasskeyPromptCancelled) return this.words("passkeyNotAllowed");
    if (error instanceof PasskeyPromptRefused) {
      return this.words(error.end === "notAllowed" ? "passkeyNotAllowed" : error.end === "address" ? "passkeyAddress" : "passkeyDevice");
    }
    const why = error instanceof ReauthRefused ? error.why : "failed";
    if (why === "wrong") {
      const wrong = { password: "wrongPassword", passkey: "wrongPasskey", code: "wrongCode", company: "companyExpired", serverName: "wrongServerName" } as const;
      return this.words(wrong[this.way ?? "password"]);
    }
    const minutes = error instanceof ReauthRefused ? Math.round(error.waits / 60) : 0;
    if (why === "wait" && minutes > 1) return this.words("waitMinutes").replace("{{minutes}}", String(minutes));
    if (why === "companyOther") return this.login(why).replace("{{email}}", loadSession()?.user.email ?? "");
    if (why === "companyFailed") return this.orElse(this.login(why));
    if (why === "companyOff" && this.ways?.administrator) return this.words("companyOffAdministrator");
    return this.words(why === "missing" ? "failed" : why);
  }
}
