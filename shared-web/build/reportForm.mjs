// What a service's build puts in for its screens' "Report issue"
// (shared-web/src/reportIssue.tsx): the repository's bug form as the server
// lists it (internal/app/bug_report_form.json, the one list the server's
// agent report and the pages' report read too) and the release the pages'
// package names (web/package.json), as __LEAFEN_REPORT_FORM__. Run by node as
// the services' screens build (their vite configurations).
import { readFileSync } from "node:fs";

const read = (path) => JSON.parse(readFileSync(new URL(path, import.meta.url), "utf8"));

/** A vite plugin defining __LEAFEN_REPORT_FORM__ for the screens. */
export function reportForm() {
  const form = read("../../internal/app/bug_report_form.json");
  const { version } = read("../../web/package.json");
  return {
    name: "leafen-report-form",
    config: () => ({
      define: { __LEAFEN_REPORT_FORM__: JSON.stringify({ newIssue: form.newIssue, form: form.form, version }) },
    }),
  };
}
