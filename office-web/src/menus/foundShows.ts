// What the menus' search finds that would show nothing: an engine's command that only answers — a check of the file, a
// page's setup, a deck's header and footer. Chosen there, it does what opens the window of it.
import type { Do } from "./types";

const accessibility: Do = ({ chips }) => chips?.panel("accessibility");

export const foundShows: Partial<Record<string, Do>> = {
  "file.accessibility": accessibility, "view.accessibilityPane": accessibility, "review.accessibility": accessibility, "review.checkAccessibility": accessibility,
  // A sheet's page is set up where it is printed.
  "pageLayout.pageSetup": ({ asPdf }) => asPdf("print"),
  "design.headerFooter": ({ run }) => run("app.dialog", { id: "headerFooter" }),
};
