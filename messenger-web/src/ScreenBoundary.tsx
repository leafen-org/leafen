// A part of the screen that couldn't be drawn — a fault in it, or its code
// not coming, or coming cut short (the server on another build by then, a
// copy the browser kept half of) — says so in its place, the rest of the
// messenger going on, with trying again: drawn anew, or the page loaded
// again, its failed files fetched first, when it was the code. Code cut off
// because the page is being left is no fault: nothing is said of it unless
// the page stays. A card in a message (card) says it in one line, the
// message's words and the rest of the conversation as they were; it is drawn
// anew once what it is of (of) is something else. Beside
// trying again it offers "Report issue" with the fault's reference, the bug
// form opening with the messenger named (shared-web reportIssue). Code that
// didn't come because the server went to a new build while the page stayed
// open is no fault either: the part says the new version is there, with
// Refresh, as the page's own notice of it does (shared-web newVersion).
//
// Each part that comes on its own (a huddle's windows, the admin pages, a
// workflow's) has a boundary of its own around it, so a fault there leaves
// the conversation as it was. A part that stands over the screen (over)
// says it in a window of its own there, closed as the part would be
// (onClose); one that can be closed in place offers Close beside trying
// again; one put away (shut — a huddle's window hidden) says nothing until
// it is shown again.
import { Component, type ReactNode } from "react";
import { fetchFailedAppFilesAgain, noteModuleFailure } from "@leafen/shared-web/appFiles";
import { anotherBuildServed, codeDidNotCome as codeGone } from "@leafen/shared-web/newVersion";
import { newVersionWords } from "@leafen/shared-web/newVersionWords";
import { errorReferenceLine, newErrorReference, ReportIssueLink } from "@leafen/shared-web/reportIssue";

import { Over } from "./Confirm";
import { pageGoing, whenPageStays } from "./pageGoing";
import type { Words } from "./words";

type Caught = { error: Error | null; going: boolean; reference: string; asking: boolean; newer: boolean };

type Placed = { t: Words; whole?: boolean; card?: boolean; of?: unknown; over?: boolean; onClose?: () => void; shut?: boolean; children: ReactNode };

export class ScreenBoundary extends Component<Placed, Caught> {
  state: Caught = { error: null, going: false, reference: "", asking: false, newer: false };

  static getDerivedStateFromError(error: Error) {
    const gone = codeGone(error);
    return { error, going: gone && pageGoing(), reference: newErrorReference(), asking: gone, newer: false };
  }

  componentDidCatch(error: Error) {
    noteModuleFailure(error);
    void whenPageStays().then(() => this.setState({ going: false }));
    if (!codeGone(error)) return;
    void anotherBuildServed().then((newer) => {
      if (this.state.error === error) this.setState({ asking: false, newer });
    });
  }

  componentDidUpdate(before: { of?: unknown }) {
    if (this.state.error && before.of !== this.props.of) this.setState({ error: null });
  }

  render() {
    const { t, whole, card, over, onClose, shut } = this.props;
    const { error, going, reference, asking, newer } = this.state;
    if (!error) return this.props.children;
    if (going || asking || shut) return null;
    if (card && !over) return <p className="m-dim m-broken-card" role="note">{t("cardBroken")}</p>;
    const close = onClose && <button type="button" className="m-plain" onClick={onClose}>{t("close")}</button>;
    const placed = (said: ReactNode, role: "status" | "alert") => {
      const kind = over ? "m-broken m-broken-over" : whole ? "m-broken m-broken-whole" : "m-broken";
      if (!over) return <div className={kind} role={role}>{said}</div>;
      return (
        <Over onClose={onClose ?? (() => undefined)}>
          <div className={`m-modal ${kind}`} role={role === "alert" ? "alertdialog" : "dialog"} onClick={(event) => event.stopPropagation()}>{said}</div>
        </Over>
      );
    };
    if (newer) {
      const words = newVersionWords();
      return placed(
        <>
          <strong>{words.ready}</strong>
          <div className="m-broken-actions">
            <button type="button" className="m-outline" onClick={() => window.location.reload()}>{words.reload}</button>
            {close}
          </div>
        </>,
        "status",
      );
    }
    const again = () => {
      if (whole || codeGone(error)) void fetchFailedAppFilesAgain().then(() => window.location.reload());
      else this.setState({ error: null });
    };
    return placed(
      <>
        <strong>{t("screenBroken")}</strong>
        <p>{t("screenBrokenHelp")}</p>
        <small className="m-dim">{errorReferenceLine(reference)}</small>
        <div className="m-broken-actions">
          <button type="button" className="m-outline" onClick={again}>{t("tryAgain")}</button>
          <ReportIssueLink part="Messenger" reference={reference} />
          {close}
        </div>
      </>,
      "alert",
    );
  }
}
