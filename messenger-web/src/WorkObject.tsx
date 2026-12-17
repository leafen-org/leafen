// A Work Object an app unfurled, as Slack's: its product's mark and name,
// its title and kind, its fields in their order, its primary actions and
// its comments' count; pressed, its details open beside the conversation
// (EntityPane.tsx).
import { useContext } from "react";

import { act } from "./act";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { linkTarget } from "./mrkdwn";
import { messengerLanguage, type Words } from "./words";
import { PeopleContext } from "./usePeople";

export type Field = {
  value?: unknown; type?: string; label?: string; key?: string; link?: string; tag_color?: string; format?: string; long?: boolean;
  image_url?: string; alt_text?: string; user?: { user_id?: string; text?: string }; boolean?: boolean; edit?: { enabled?: boolean };
};
export type Action = { text: string; action_id: string; value?: string; style?: "primary" | "danger"; url?: string; accessibility_label?: string };
export type Entity = {
  app_unfurl_url?: string; url?: string; entity_type?: string; external_ref?: { id: string; type?: string };
  entity_payload?: {
    attributes?: { title?: { text?: string }; display_id?: string; display_type?: string; product_name?: string; product_icon?: { url?: string; alt_text?: string } };
    fields?: Record<string, Field>;
    custom_fields?: (Field & { key: string; label: string })[];
    display_order?: string[];
    actions?: { primary_actions?: Action[]; overflow_actions?: Action[] };
  };
  entity_comments?: { count?: number };
};
export type EntityPlace = { channel: string; ts: string; url: string; entity: Entity; app?: string };

// Slack's names of the fields of its kinds of entity.
const LABELS: Record<string, string> = {
  status: "woStatus", assignee: "woAssignee", assigned_to: "woAssignee", due_date: "woDue", priority: "woPriority", description: "woDescription",
  severity: "woSeverity", service: "woService", created_by: "woCreatedBy", date_created: "woCreated", date_updated: "woUpdated",
  last_modified_by: "woModifiedBy", file_size: "woSize", mime_type: "woType", start_time: "woStart", end_time: "woEnd", location: "woLocation",
};

/** An entity's fields in the order it says, its own fields after them. */
export function fieldsOf(entity: Entity): (Field & { key: string })[] {
  const fields = entity.entity_payload?.fields ?? {};
  const custom = entity.entity_payload?.custom_fields ?? [];
  const order = entity.entity_payload?.display_order;
  const all = [...Object.entries(fields).filter(([key]) => key !== "preview").map(([key, field]) => ({ ...field, key })), ...custom];
  return order?.length ? [...order.flatMap((key) => all.filter((one) => one.key === key)), ...all.filter((one) => !order.includes(one.key))] : all;
}

export function fieldLabel(t: Words, field: Field & { key: string }): string {
  if (field.label) return field.label;
  const word = LABELS[field.key];
  return word ? t(word as never) : field.key.replace(/_/g, " ").replace(/^./, (first) => first.toUpperCase());
}

/** A field's value as Slack shows it: a person, a date, a time, a tag, a
 * link, yes or no, a picture, or its words. */
export function FieldValue({ field }: { field: Field }) {
  const { users } = useContext(PeopleContext);
  const language = messengerLanguage();
  if (field.type === "slack#/types/user") {
    const id = field.user?.user_id ?? (typeof field.value === "string" ? field.value : "");
    return <span>{users[id]?.real_name || users[id]?.name || field.user?.text || id}</span>;
  }
  if (field.type === "slack#/types/date" && typeof field.value === "string") {
    const day = new Date(`${field.value}T00:00:00`);
    return <span>{Number.isNaN(day.getTime()) ? field.value : new Intl.DateTimeFormat(language, { dateStyle: "medium" }).format(day)}</span>;
  }
  if (field.type === "slack#/types/timestamp" && field.value !== undefined) {
    const at = new Date(Number(field.value) * 1000);
    return <span>{Number.isNaN(at.getTime()) ? String(field.value) : new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(at)}</span>;
  }
  if (field.image_url) return <img className="m-wo-image" src={linkTarget(field.image_url) ?? undefined} alt={field.alt_text ?? ""} />;
  if (typeof field.boolean === "boolean" || typeof field.value === "boolean") return (field.boolean ?? field.value) ? <I.Check size={14} /> : <I.Close size={14} />;
  const words = String(field.value ?? "");
  if (field.tag_color) return <span className="m-wo-tag" data-color={field.tag_color}>{words}</span>;
  const link = field.link && linkTarget(field.link);
  return link ? <a href={link} target="_blank" rel="noreferrer noopener">{words}</a> : <span>{words}</span>;
}

/** An entity's action pressed, on its card or in its details: the app hears it. */
export function pressAction(place: EntityPlace, action: Action, inDetails: boolean) {
  const target = action.url && linkTarget(action.url);
  if (target) window.open(target, "_blank", "noopener,noreferrer");
  void act("entities.act", { channel: place.channel, ts: place.ts, url: place.url, action_id: action.action_id, value: action.value ?? "", in: inDetails ? "details" : "card" });
}

export function ActionButton({ place, action, inDetails }: { place: EntityPlace; action: Action; inDetails: boolean }) {
  const look = action.style === "primary" ? " m-block-primary" : action.style === "danger" ? " m-block-danger" : "";
  return (
    <button type="button" className={`m-block-button${look}`} aria-label={action.accessibility_label} onClick={(event) => (event.stopPropagation(), pressAction(place, action, inDetails))}>
      {action.text}
    </button>
  );
}

/** Its product's mark and name, as the card and the pane head them. */
export function Product({ entity, app }: { entity: Entity; app?: string }) {
  const attributes = entity.entity_payload?.attributes;
  const icon = attributes?.product_icon?.url && linkTarget(attributes.product_icon.url);
  return (
    <span className="m-wo-product">
      {icon ? <img src={icon} alt={attributes?.product_icon?.alt_text ?? ""} width={16} height={16} /> : <I.Apps size={16} />}
      <span>{attributes?.product_name || app || ""}</span>
    </span>
  );
}

export function WorkObjectCard({ t, place }: { t: Words; place: EntityPlace }) {
  const { entity } = place;
  const attributes = entity.entity_payload?.attributes;
  const fields = fieldsOf(entity).filter((field) => !field.long).slice(0, 6);
  const comments = entity.entity_comments;
  const open = (tab: "details" | "comments" = "details") => broadcast({ type: "open_entity", place, tab });
  return (
    <div className="m-wo-card" role="button" tabIndex={0} onClick={() => open()} onKeyDown={(event) => event.key === "Enter" && open()}>
      <Product entity={entity} app={place.app} />
      <div className="m-wo-title">
        <strong>{attributes?.title?.text}</strong>
        {(attributes?.display_type || attributes?.display_id) && <span className="m-dim">{[attributes?.display_type, attributes?.display_id].filter(Boolean).join(" · ")}</span>}
      </div>
      {fields.length > 0 && (
        <dl className="m-wo-fields">
          {fields.map((field) => (
            <div key={field.key}>
              <dt>{fieldLabel(t, field)}</dt>
              <dd><FieldValue field={field} /></dd>
            </div>
          ))}
        </dl>
      )}
      <div className="m-wo-foot">
        {(entity.entity_payload?.actions?.primary_actions ?? []).slice(0, 2).map((action) => <ActionButton key={action.action_id} place={place} action={action} inDetails={false} />)}
        {comments && (
          <button type="button" className="m-link-button" onClick={(event) => (event.stopPropagation(), open("comments"))}>
            {t("woComments", { count: comments.count ?? 0 })}
          </button>
        )}
      </div>
    </div>
  );
}
