// The console's log of what was done with files: who viewed, took, made,
// changed, shared or deleted which file, when and through what.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { NO_SIGN_IN } from "../driveTypes";
import { kindName, kindOf } from "../format";
import { t, type MessageKey } from "../i18n";
import { roleName } from "../share/roles";
import { adminApi, type AdminAct } from "./adminApi";
import { LogPage, stamp, type LogLine } from "./LogPage";
import { through } from "./logWords";
import type { ScreenProps } from "./useAdmin";
import { labelled } from "../i18n/joined";
import { fromTo } from "@leafen/shared-web/fromTo";

const events = {
  view: "admin.driveLog.view", download: "admin.driveLog.download", access_item_content: "admin.driveLog.access", sync_item_content: "admin.driveLog.sync", search: "admin.driveLog.search",
  create: "admin.driveLog.create", upload: "admin.driveLog.upload", copy: "admin.driveLog.copy", source_copy: "admin.driveLog.sourceCopy", edit: "admin.driveLog.edit", rename: "admin.driveLog.rename",
  move: "admin.driveLog.move", trash: "admin.driveLog.trash", untrash: "admin.driveLog.untrash", delete: "admin.driveLog.delete", change_user_access: "admin.driveLog.userAccess",
  change_document_visibility: "admin.driveLog.visibilityChange", publish_change: "admin.driveLog.publishChange", label_added: "admin.driveLog.labelAdded", label_removed: "admin.driveLog.labelRemoved", label_field_value_changed: "admin.driveLog.labelChanged",
  add_lock: "admin.driveLog.lock", remove_lock: "admin.driveLog.unlock", takeout: "admin.driveLog.takeout",
} satisfies Record<string, MessageKey>;

const eventName = (name: string) => (name in events ? t(events[name as keyof typeof events]) : t(name.startsWith("comment_") ? "admin.driveLog.comment" : name.startsWith("approval_") ? "admin.driveLog.approval" : "admin.driveLog.other"));

const visibilities = {
  private: "admin.driveLog.private", shared_internally: "admin.driveLog.shared", people_within_domain_with_link: "admin.driveLog.organizationLink", public_in_the_domain: "admin.driveLog.organization",
  people_with_link: "admin.driveLog.link", public_on_the_web: "admin.driveLog.public",
} satisfies Record<string, MessageKey>;

const visibilityName = (word: string) => (word in visibilities ? t(visibilities[word as keyof typeof visibilities]) : word);

/** A folder's name, the top one's in the screen's language: every My Drive is kept by the one name. */
const folder = (name: string) => (name === "My Drive" ? t("nav.myDrive") : name);

/** What an event did, in a line, beside the file it names. */
function told(act: AdminAct, of: (name: string) => string): string {
  const before = of("old_value");
  const after = of("new_value");
  const role = (word: string) => (word ? roleName(word) : t("admin.driveLog.noAccess"));
  switch (act.name) {
    case "change_user_access":
    case "change_document_visibility": {
      const target = of("target_user") === "anyone" ? t("admin.driveLog.public") : of("target_user") || t("admin.driveLog.organization");
      return labelled(target, fromTo(role(before), role(after)));
    }
    case "publish_change": {
      const said = (word: string) => (word === "unpublished" ? t("admin.driveLog.unpublished") : visibilityName(word));
      return fromTo(said(before), said(after));
    }
    case "label_added":
    case "label_removed":
    case "label_field_value_changed":
      return [of("label_title"), of("rule_name") && t("admin.driveLog.byRule", { rule: of("rule_name") })].filter(Boolean).join(" · ");
    case "rename":
      return fromTo(fileNameInLine(before), fileNameInLine(after));
    case "move":
      return fromTo(folder(before), folder(after));
    case "copy":
      return t("admin.driveLog.copiedFrom", { name: fileNameInLine(before) });
    case "source_copy":
      return t("admin.driveLog.copiedTo", { name: fileNameInLine(after) });
    case "search":
      return of("search_query");
    case "takeout":
      return t("admin.driveLog.takeoutFiles", { count: Number(of("files")) });
  }
  return eventName(act.name);
}

export function DriveLog({ notify, open }: ScreenProps) {
  return (
    <LogPage path="reporting/audit/drive" file="drive-log" wide notify={notify} open={open}
      filters={[
        { id: "date", label: "admin.log.date", kind: "dates" },
        { id: "event", label: "admin.log.event", kind: "choice", options: Object.entries(events).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "actor", label: "admin.log.actor", kind: "person" },
        { id: "title", label: "admin.driveLog.name", kind: "text" },
        { id: "owner", label: "admin.driveLog.owner", kind: "text" },
        { id: "visibility", label: "admin.driveLog.visibility", kind: "choice", options: Object.entries(visibilities).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "doc", label: "admin.driveLog.id", kind: "text" },
        { id: "caller", label: "admin.log.through", kind: "choice", options: ["USER", "KEY", "DEVICE"].map((value) => ({ value, label: through(value) })) },
      ]}
      heads={[{ label: "admin.log.date" }, { label: "admin.driveLog.name" }, { label: "admin.driveLog.type" }, { label: "admin.driveLog.visibility" }, { label: "admin.log.event" },
        { label: "admin.log.description", kind: "opens" }, { label: "admin.log.actor", kind: "actor" }, { label: "admin.driveLog.owner" }, { label: "admin.log.through" }]}
      read={async (on, asked) => {
        const filters = [on.doc && `doc_id==${on.doc.value}`, on.owner && `owner==${on.owner.value}`, on.visibility && `visibility==${on.visibility.value}`].filter(Boolean).join(",");
        const answer = await adminApi.log("drive", { ...asked, eventName: on.event?.value ?? "", query: on.title?.value ?? "", caller: on.caller?.value ?? "", filters });
        return {
          next: answer.nextPageToken,
          lines: answer.items.flatMap((activity) => activity.events.map((act, at): LogLine => {
            const of = (name: string) => act.parameters.find((each) => each.name === name)?.value ?? "";
            const line = [stamp(activity.id.time), of("doc_title"), of("mime_type") && kindName(kindOf(of("mime_type"))), visibilityName(of("visibility")), eventName(act.name), told(act, of),
              activity.actor.email || activity.actor.displayName || t(activity.actor.profileId === NO_SIGN_IN ? "admin.driveLog.noSignIn" : "admin.driveLog.server"), of("owner"), of("app_name") || through(activity.actor.callerType)];
            const names: MessageKey[] = ["admin.log.date", "admin.driveLog.name", "admin.driveLog.type", "admin.driveLog.visibility", "admin.log.event", "admin.log.description", "admin.log.actor",
              "admin.driveLog.owner", "admin.log.through"];
            return { id: `${activity.id.uniqueQualifier}-${at}`, cells: line, facts: [...names.map((name, index): [string, string] => [t(name), line[index]]), [t("admin.driveLog.id"), of("doc_id")]] };
          })),
        };
      }} />
  );
}
