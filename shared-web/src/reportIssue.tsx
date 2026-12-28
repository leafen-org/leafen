// The one way a service's screens offer to report a problem in Leafen
// itself, as the pages' do (web/src/lib/errorReport.ts): "Report issue"
// opens the repository's bug form in a new tab with what the screen knows
// safely filled in — the version, the system and how it is reached, the part
// of Leafen it is in (the form's "Part of Leafen", which the server's
// services are called by: Messenger, Drive, Office), and the error's
// reference and kind — never what was on the screen, an address or anything
// personal; nothing is sent until the person submits the form. The form's
// address and the version come from the server's own list of the form
// (internal/app/bug_report_form.json) and the pages' release, put in by each
// service's build (shared-web/build/reportForm.mjs). A part of a service's
// screen that couldn't be drawn says so with it (ScreenFault), as the pages'
// error screen does — or, its code gone with a new build, that the new
// version is there; a service with its own such screen puts the link in it
// (ReportIssueLink).
import { Component, type ReactNode } from "react";
import { inAppWindow } from "./appWindow";
import { anotherBuildServed, codeDidNotCome } from "./newVersion";
import { newVersionWords } from "./newVersionWords";
import { PACKAGED_ORIGINS } from "./packagedOrigins";
import { languageRead, wordsFrom } from "./sharedWords";
import "./reportIssue.css";
import en from "./locales/en/reportIssue.json";

declare const __LEAFEN_REPORT_FORM__: { newIssue: string; form: string; version: string };

/** The parts of Leafen a service's screens report, as the form names them. */
export type ReportPart = "Messenger" | "Drive" | "Office";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/reportIssue.json", { eager: true }), en);

/** A new error reference, as the pages make one: LF-, twelve and six hexadecimal digits. */
export function newErrorReference(): string {
  const bytes = new Uint8Array(9);
  globalThis.crypto.getRandomValues(bytes);
  const value = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("").toUpperCase();
  return `LF-${value.slice(0, 12)}-${value.slice(12)}`;
}

function operatingSystem(agent: string): string {
  if (/\bAndroid\b/i.test(agent)) return "Android";
  if (/\b(?:iPhone|iPad|iPod)\b/i.test(agent)) return "iOS";
  if (/\bWindows\b/i.test(agent)) return "Windows";
  if (/\b(?:Macintosh|Mac OS X)\b/i.test(agent)) return "macOS";
  if (/\bLinux\b/i.test(agent)) return "Linux";
  return "Other";
}

function client(agent: string): string {
  if (inAppWindow() || PACKAGED_ORIGINS.includes(window.location.origin)) return /\b(?:Android|iPhone|iPad)\b/i.test(agent) ? "phone app" : "desktop app";
  if (/\bEdg(?:e|A|iOS)?\//i.test(agent)) return "Edge browser";
  if (/\b(?:Chrome|CriOS)\//i.test(agent)) return "Chrome browser";
  if (/\bFirefox\//i.test(agent)) return "Firefox browser";
  if (/\bSafari\//i.test(agent) && /\bVersion\//i.test(agent)) return "Safari browser";
  return "Other browser";
}

/** The bug form's address, with what the screen knows safely filled in. */
export function reportIssueAddress(part: ReportPart, reference: string, kind = "render-crash"): string {
  const form = __LEAFEN_REPORT_FORM__;
  const agent = navigator.userAgent;
  const address = new URL(form.newIssue);
  address.searchParams.set("template", form.form);
  address.searchParams.set("version", /^[0-9A-Za-z][0-9A-Za-z.+-]{0,63}$/.test(form.version) ? form.version : "unknown");
  address.searchParams.set("system", `${operatingSystem(agent)} · ${client(agent)}`);
  address.searchParams.set("service", part);
  address.searchParams.set("details", [`Reference: ${reference}`, `Error class: ${kind}`, `Part: ${part}`].join("\n"));
  return address.toString();
}

/** "Report issue", opening the bug form for a part of Leafen in a new tab. */
export function ReportIssueLink({ part, reference, className, language }: { part: ReportPart; reference: string; className?: string; language?: string }) {
  return (
    <a className={className ?? "leafen-report-issue"} href={reportIssueAddress(part, reference)} target="_blank" rel="noopener noreferrer" data-report-issue={part}>
      {wordsIn(languageRead(language))("report")}
    </a>
  );
}

/** The error reference line, in the person's words. */
export function errorReferenceLine(reference: string, language?: string): string {
  return wordsIn(languageRead(language))("reference").replace("{{reference}}", reference);
}

/**
 * What a service's screen shows where it couldn't be drawn: that something
 * went wrong, its reference, "Try again" — drawn anew, or the page loaded
 * again for a whole screen — and "Report issue". `said` is what the service
 * says of what was being done on a whole screen, and `again` how its page is
 * loaded again where something is waited for first.
 */
type Fault = { error: Error | null; reference: string; asking: boolean; newer: boolean };

export class ScreenFault extends Component<{ part: ReportPart; whole?: boolean; said?: ReactNode; again?: () => void; children: ReactNode }, Fault> {
  state: Fault = { error: null, reference: "", asking: false, newer: false };

  static getDerivedStateFromError(error: Error) {
    return { error, reference: newErrorReference(), asking: codeDidNotCome(error), newer: false };
  }

  // Code that didn't come because the server went to a new build meanwhile is no fault: the new version is said.
  componentDidCatch(error: Error) {
    if (!codeDidNotCome(error)) return;
    void anotherBuildServed().then((newer) => {
      if (this.state.error === error) this.setState({ asking: false, newer });
    });
  }

  render() {
    const { part, whole, said: told, again = () => window.location.reload() } = this.props;
    const { error, reference, asking, newer } = this.state;
    if (!error) return this.props.children;
    if (asking) return null;
    if (newer) {
      const said = newVersionWords();
      return (
        <div className={whole ? "leafen-screen-fault leafen-screen-fault-whole" : "leafen-screen-fault"} role="status" data-screen-fault={part}>
          <strong>{said.ready}</strong>
          {told}
          <div className="leafen-screen-fault-actions">
            <button type="button" onClick={() => again()}>{said.reload}</button>
          </div>
        </div>
      );
    }
    const words = wordsIn(languageRead());
    return (
      <div className={whole ? "leafen-screen-fault leafen-screen-fault-whole" : "leafen-screen-fault"} role="alert" data-screen-fault={part}>
        <strong>{words("title")}</strong>
        <p>{words("detail")}</p>
        {told}
        <small>{errorReferenceLine(reference)}</small>
        <div className="leafen-screen-fault-actions">
          <button type="button" onClick={() => (whole ? again() : this.setState({ error: null, reference: "" }))}>{words("retry")}</button>
          <ReportIssueLink part={part} reference={reference} />
        </div>
      </div>
    );
  }
}
