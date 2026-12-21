// What a file's activity dashboard shows (internal/drive/v3/view_history.go).
import { call } from "../api";
import type { ViewHistory, ViewHistoryShown } from "../viewHistoryWire.generated";

export type { ViewHistory };

const at = (id: string) => `/drive/v3/files/${encodeURIComponent(id)}/viewHistory?utcOffset=${-new Date().getTimezoneOffset()}`;

export const dashboardApi = {
  read: (id: string) => call<ViewHistory>(at(id)),
  show: (id: string, here: boolean) => call<ViewHistory>(at(id), { method: "PUT", body: JSON.stringify({ here } satisfies ViewHistoryShown) }),
};
