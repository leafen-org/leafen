import { tellTabs } from "./followAcrossTabs";

/** What naming someone as who they are here would open to them in a database, by its page rules (people_rule_openings.go). */
export interface PeopleRuleOpening {
  /** The imported person asked about; absent for what waits. */
  sourceId?: string;
  userId: string;
  name: string;
  email: string;
  avatar: string;
  dataSourceId: string;
  /** "" for a database the reader can't open. */
  databaseTitle: string;
  pageId: string;
  pages: number;
  /** Buttons, automations and templates that would write them there from then on. */
  writers: number;
  /** An automation writes people there from what other properties say. */
  copies: boolean;
  /** The owner chose to leave the database as it is. */
  kept: boolean;
  /** They are named there right already, by rules an update put back on a moved database (page_rules_put_back.go). */
  putBack?: boolean;
}

/** Someone who left the workspace, and the pages a database's page rules opened to them (left_people_pages.go). */
export interface LeftPersonPages {
  userId: string;
  name: string;
  email: string;
  avatar: string;
  /**
   * How they left: "" where nothing says; "moved" didn't, and the pages weren't open to them where the workspace moved from
   * either; "rows" didn't, and the pages went to another database and are open by the old one's rules (page_rule_strays.go).
   */
  way: "removed" | "left" | "demoted" | "moved" | "rows" | "";
  /** The pages are closed to them; otherwise they open them still. */
  closed: boolean;
  pages: number;
  /** The owner has chosen; either can be chosen again. */
  chosen: boolean;
}

export type LeftPersonPagesAction = "open" | "close" | "keep";

export interface PeopleRuleWaits {
  waits: PeopleRuleOpening[];
  waiting: number;
  /** How many of waiting are over rules put back alone. */
  putBackWaiting: number;
  left: LeftPersonPages[];
  leftWaiting: number;
  /** How many of leftWaiting a move brought. */
  movedWaiting: number;
  /** How many of leftWaiting have pages open that went to another database. */
  rowsWaiting: number;
}

/** How many of each the owner has yet to choose for. */
export type PeopleRuleWaitCounts = Pick<PeopleRuleWaits, "waiting" | "putBackWaiting" | "leftWaiting" | "movedWaiting" | "rowsWaiting">;

/** The state the band over the app follows for all of the person's tabs. */
export const peopleRuleWaitsTopic = (workspaceId: string) => `people-rule-waits:${workspaceId}`;

/** Tells the band how many are left, read or after a choice (usePeopleRuleWaitsNotice). */
export function tellPeopleRuleWaits(workspaceId: string, { waiting, putBackWaiting = 0, leftWaiting, movedWaiting, rowsWaiting = 0 }: PeopleRuleWaitCounts) {
  tellTabs(peopleRuleWaitsTopic(workspaceId), { waiting, putBackWaiting, leftWaiting, movedWaiting, rowsWaiting });
}
