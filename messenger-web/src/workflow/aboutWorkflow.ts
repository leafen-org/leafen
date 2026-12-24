// What a workflow says of itself where it is listed: its description, or, of
// one whose maker wrote none, that it is a new one — in the reader's own
// language, which is why it isn't kept. An app's own is described by the app.
import type { Words } from "../words";

export const aboutWorkflow = (t: Words, workflow: { description: string; app_id?: string }): string =>
  workflow.description || (workflow.app_id ? "" : t("wfNewAbout"));
