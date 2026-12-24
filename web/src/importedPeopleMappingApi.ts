import type { LeftPersonPages, LeftPersonPagesAction, PeopleRuleOpening, PeopleRuleWaits } from "./lib/peopleRuleWaits";
import type { Session } from "./types";
import type {
  NativeImportedPeopleApplyInput,
  NativeImportedPeopleApplyResult,
  NativeImportedPeopleScanInput,
  NativeImportedPeopleScanResult,
} from "./notionImportWire.generated";

type JsonRequest = <T>(
  path: string,
  init?: RequestInit,
  session?: Session | null,
) => Promise<T>;

function importedPeoplePath(workspaceId: string, suffix: "scan" | "apply" | "waits" | "openings") {
  return `/workspaces/${encodeURIComponent(workspaceId)}/imported-people/${suffix}`;
}

export function createImportedPeopleMappingApi(request: JsonRequest) {
  return {
    scanImportedPeople: (
      session: Session,
      workspaceId: string,
      input: NativeImportedPeopleScanInput,
      options: { signal?: AbortSignal } = {},
    ) => request<NativeImportedPeopleScanResult>(
      importedPeoplePath(workspaceId, "scan"),
      { method: "POST", body: JSON.stringify(input), signal: options.signal },
      session,
    ),
    applyImportedPeopleMappings: (
      session: Session,
      workspaceId: string,
      input: NativeImportedPeopleApplyInput,
      options: { signal?: AbortSignal } = {},
    ) => request<NativeImportedPeopleApplyResult>(
      importedPeoplePath(workspaceId, "apply"),
      { method: "POST", body: JSON.stringify(input), signal: options.signal },
      session,
    ),
    peopleRuleWaits: (session: Session, workspaceId: string, options: { brief?: boolean; signal?: AbortSignal } = {}) => request<PeopleRuleWaits>(
      `${importedPeoplePath(workspaceId, "waits")}${options.brief ? "?brief=1" : ""}`,
      { signal: options.signal },
      session,
    ),
    choosePeopleRuleWait: (session: Session, workspaceId: string, wait: PeopleRuleOpening, open: boolean) => request<PeopleRuleWaits>(
      importedPeoplePath(workspaceId, "waits"),
      { method: "POST", body: JSON.stringify({ userId: wait.userId, dataSourceId: wait.dataSourceId, open, pages: wait.pages, writers: wait.writers }) },
      session,
    ),
    chooseLeftPersonPages: (session: Session, workspaceId: string, person: LeftPersonPages, action: LeftPersonPagesAction) => request<PeopleRuleWaits>(
      `/workspaces/${encodeURIComponent(workspaceId)}/left-people/pages`,
      { method: "POST", body: JSON.stringify({ userId: person.userId, action, pages: person.pages, way: person.way === "rows" ? person.way : undefined }) },
      session,
    ),
    peopleRuleOpenings: (session: Session, workspaceId: string, mappings: Record<string, string>) => request<{ openings: PeopleRuleOpening[] }>(
      importedPeoplePath(workspaceId, "openings"),
      { method: "POST", body: JSON.stringify({ mappings }) },
      session,
    ),
  };
}
