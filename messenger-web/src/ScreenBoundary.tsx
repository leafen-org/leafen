// A part of the screen that couldn't be drawn — a fault in it, or its code
// not coming, or coming cut short (the server on another build by then, a
// copy the browser kept half of) — says so in its place, the rest of the
// messenger going on, with trying again: drawn anew, or the page loaded
// again, its failed files fetched first, when it was the code. Code cut off
// because the page is being left is no fault: nothing is said of it unless
// the page stays. A card in a message (card) says it in one line, the
// message's words and the rest of the conversation as they were. Beside
// trying again it offers "Report issue" with the fault's reference, the bug
// form opening with the messenger named (shared-web reportIssue).
import { Component, type ReactNode } from "react";
import { fetchFailedAppFilesAgain, noteModuleFailure } from "@leafen/shared-web/appFiles";
import { errorReferenceLine, newErrorReference, ReportIssueLink } from "@leafen/shared-web/reportIssue";

import { pageGoing, whenPageStays } from "./pageGoing";
import type { Words } from "./words";

const codeGone = (error: Error) => error.name === "SyntaxError" || /dynamically imported module|module script failed|unable to preload|loading chunk|load failed/i.test(error.message);

export class ScreenBoundary extends Component<{ t: Words; whole?: boolean; card?: boolean; children: ReactNode }, { error: Error | null; going: boolean; reference: string }> {
  state: { error: Error | null; going: boolean; reference: string } = { error: null, going: false, reference: "" };

  static getDerivedStateFromError(error: Error) {
    return { error, going: codeGone(error) && pageGoing(), reference: newErrorReference() };
  }

  componentDidCatch(error: Error) {
    noteModuleFailure(error);
    void whenPageStays().then(() => this.setState({ going: false }));
  }

  render() {
    const { t, whole, card } = this.props;
    const { error, going, reference } = this.state;
    if (!error) return this.props.children;
    if (going) return null;
    const again = () => {
      if (whole || codeGone(error)) void fetchFailedAppFilesAgain().then(() => window.location.reload());
      else this.setState({ error: null });
    };
    if (card) return <p className="m-dim m-broken-card" role="note">{t("cardBroken")}</p>;
    return (
      <div className={whole ? "m-broken m-broken-whole" : "m-broken"} role="alert">
        <strong>{t("screenBroken")}</strong>
        <p>{t("screenBrokenHelp")}</p>
        <small className="m-dim">{errorReferenceLine(reference)}</small>
        <div className="m-broken-actions">
          <button type="button" className="m-outline" onClick={again}>{t("tryAgain")}</button>
          <ReportIssueLink part="Messenger" reference={reference} />
        </div>
      </div>
    );
  }
}
