import type { ReactNode } from "react";
import type { GraphDataSource } from "@/contentGraph";
import { CardPageContentContext, type CardPageContent } from "@/lib/cardPageContent";
import {
  DatabaseDocsRowsContext, DatabaseMeetingRowsContext, DatabaseOwnUntitledNameContext, DatabaseProjectRowsContext,
  DatabaseRowTemplateNameContext, DatabaseSprintRowsContext, DatabaseTaskRolePropertiesContext, DatabaseTaskRowsContext,
} from "./untitledRowName";

/**
 * What a database's view tells the cells, cards and pages under it of its
 * rows: whether they are tasks, sprints, projects, meetings or docs, the
 * task properties that keep their type, the name its untitled pages go by,
 * and where its cards read their pages' content.
 */
export function DatabaseRowKindProviders({ source, tasks, lockedRoles, rowTemplateName, cardPageContent, children }: {
  source: GraphDataSource;
  tasks: boolean;
  lockedRoles: ReadonlySet<string>;
  rowTemplateName: string;
  cardPageContent: CardPageContent | null;
  children: ReactNode;
}) {
  return <DatabaseTaskRowsContext.Provider value={tasks}>
    <DatabaseTaskRolePropertiesContext.Provider value={lockedRoles}>
    <DatabaseSprintRowsContext.Provider value={Boolean(source.sprintStatusPropertyId)}>
    <DatabaseProjectRowsContext.Provider value={Boolean(source.projectDatabase)}>
    <DatabaseMeetingRowsContext.Provider value={Boolean(source.meetingDatabase)}>
    <DatabaseDocsRowsContext.Provider value={Boolean(source.docsDatabase)}>
    <DatabaseRowTemplateNameContext.Provider value={rowTemplateName}>
    <DatabaseOwnUntitledNameContext.Provider value={source.untitledName?.trim() ?? ""}>
    <CardPageContentContext.Provider value={cardPageContent}>{children}</CardPageContentContext.Provider>
    </DatabaseOwnUntitledNameContext.Provider>
    </DatabaseRowTemplateNameContext.Provider>
    </DatabaseDocsRowsContext.Provider>
    </DatabaseMeetingRowsContext.Provider>
    </DatabaseProjectRowsContext.Provider>
    </DatabaseSprintRowsContext.Provider>
    </DatabaseTaskRolePropertiesContext.Provider>
  </DatabaseTaskRowsContext.Provider>;
}
