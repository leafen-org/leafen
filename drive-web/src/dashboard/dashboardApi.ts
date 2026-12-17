// What a file's activity dashboard shows (internal/drive/v3/view_history.go).
import { call } from "../api";
import type { DriveUser } from "../driveTypes";

export type ViewHistory = {
  /** Whether the person may see the dashboard, and the views in it. */
  canSeeDashboard: boolean; canSeeViews?: boolean;
  /** Whether the person's own views show: let by the organization, of every file, and of this one. */
  you: { allowed: boolean; everywhere: boolean; here: boolean };
  viewers?: { user: DriveUser; lastViewTime?: string; shared: boolean }[];
  /** The numbers, counted by the server of everyone: the lists stop at a few hundred, and say so. */
  viewerCount?: number; weekViewers?: number; sharedCount?: number;
  /** Whether the list of those who opened it, or of those it's shared with, stops short. */
  viewersCut?: boolean; sharedCut?: boolean;
  viewerTrend?: { day: string; viewers: number }[];
  commentTrend?: { day: string; threads: number; replies: number }[];
  openComments?: number;
};

const at = (id: string) => `/drive/v3/files/${encodeURIComponent(id)}/viewHistory?utcOffset=${-new Date().getTimezoneOffset()}`;

export const dashboardApi = {
  read: (id: string) => call<ViewHistory>(at(id)),
  show: (id: string, here: boolean) => call<ViewHistory>(at(id), { method: "PUT", body: JSON.stringify({ here }) }),
};
