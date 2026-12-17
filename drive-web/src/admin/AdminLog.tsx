// The console's administrators' log, as the original's admin log events:
// what was changed in the console, when, by whom and through what.
import { t } from "../i18n";
import { adminApi, type AdminAct, type AdminActivity } from "./adminApi";
import { useDefaultLabelsSaid } from "./labels/DefaultLabels";
import { LogPage, stamp } from "./LogPage";
import { eventName, events, through, told } from "./logWords";
import type { ScreenProps } from "./useAdmin";

export function AdminLog({ data, notify, open }: ScreenProps) {
  useDefaultLabelsSaid(notify);
  const facts = (activity: AdminActivity, act: AdminAct): [string, string][] => [
    [t("admin.log.date"), stamp(activity.id.time)], [t("admin.log.event"), eventName(act)], [t("admin.log.description"), told(data, act)],
    [t("admin.log.actor"), activity.actor.email || activity.actor.displayName], [t("admin.log.through"), through(activity.actor.callerType)],
  ];
  return (
    <LogPage path="reporting/audit/admin" file="admin-log" notify={notify} open={open}
      filters={[
        { id: "date", label: "admin.log.date", kind: "dates" },
        { id: "event", label: "admin.log.event", kind: "choice", options: Object.entries(events).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "actor", label: "admin.log.actor", kind: "person" },
        { id: "text", label: "admin.log.description", kind: "text" },
      ]}
      heads={[{ label: "admin.log.date" }, { label: "admin.log.event" }, { label: "admin.log.description", kind: "opens" }, { label: "admin.log.actor", kind: "actor" }, { label: "admin.log.through" }]}
      read={async (on, asked) => {
        const answer = await adminApi.log("admin", { ...asked, eventName: on.event?.value ?? "", query: on.text?.value ?? "" });
        return {
          next: answer.nextPageToken,
          lines: answer.items.flatMap((activity) => activity.events.map((act, at) => {
            const all = facts(activity, act);
            return { id: `${activity.id.uniqueQualifier}-${at}`, facts: all, cells: all.map(([, value]) => value) };
          })),
        };
      }} />
  );
}
