// A message added to a list, as Slack's message menu does (구성 › 리스트에
// 추가…): a list picked by its title and added, the message's words made a
// new item's name, and the item opened to fill in its other fields; or a new
// list made of it — its name, the message and who reported it — and opened.
import { useState } from "react";

import { callMethod } from "./api";
import { GivenPick } from "./GivenPick";
import { broadcast } from "./liveBus";
import type { ShownMessage } from "./Message";
import { plainText } from "./mrkdwn";
import type { Words } from "./words";

type Schema = { list?: { list_metadata?: { schema?: { id: string; key?: string; is_primary_column?: boolean }[] } } };

export function AddToList(props: { t: Words; message: ShownMessage; channel: string; me: string; names: Record<string, string>; onClose: () => void }) {
  const { t } = props;
  const [chosen, setChosen] = useState("");
  const words = () => plainText(props.message.text, props.names).trim();
  const named = () => [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: words() }] }] }];
  async function columns(list: string) {
    const info = (await callMethod("slackLists.info", { list_id: list })) as Schema & { ok: boolean; error?: string };
    if (!info.ok) return void broadcast({ type: "refused", why: info.error ?? "" });
    return info.list?.list_metadata?.schema ?? [];
  }
  async function add(list: string) {
    props.onClose();
    const schema = await columns(list);
    if (!schema) return;
    const name = schema.find((column) => column.is_primary_column) ?? schema[0];
    const answer = await callMethod("slackLists.items.create", {
      list_id: list,
      initial_fields: JSON.stringify(name ? [{ column_id: name.id, rich_text: named() }] : []),
    });
    if (!answer.ok) return broadcast({ type: "refused", why: answer.error });
    broadcast({ type: "open_list", file: list, item: (answer.item as { id: string }).id });
  }
  // Slack's: an untitled list of the message, its name, the message itself and its reporter (who is told of it).
  async function makeNew() {
    props.onClose();
    const made = await callMethod("slackLists.create", {
      name: t("untitledList"),
      schema: JSON.stringify([
        { key: "name", name: t("nameWord"), type: "text", is_primary_column: true },
        { key: "message", name: t("fieldMessage"), type: "message" },
        { key: "reporter", name: t("listReporter"), type: "user", options: { notify_users: true } },
      ]),
    });
    if (!made.ok) return broadcast({ type: "refused", why: made.error });
    const list = String(made.list_id);
    const link = await callMethod("chat.getPermalink", { channel: props.channel, message_ts: props.message.ts });
    const schema = (await columns(list)) ?? [];
    const id = (key: string) => schema.find((column) => column.key === key)?.id ?? "";
    const answer = await callMethod("slackLists.items.create", {
      list_id: list,
      initial_fields: JSON.stringify([
        { column_id: id("name"), rich_text: named() },
        ...(link.ok ? [{ column_id: id("message"), message: [String(link.permalink)] }] : []),
        ...(props.me ? [{ column_id: id("reporter"), user: [props.me] }] : []),
      ].filter((field) => field.column_id)),
    });
    if (!answer.ok) broadcast({ type: "refused", why: answer.error });
    broadcast({ type: "open_list", file: list });
  }
  const foot = (
    <>
      <button type="button" className="m-outline" onClick={() => void makeNew()}>{t("newListMake")}</button>
      <span className="m-modal-buttons">
        <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
        <button type="button" className="m-green" disabled={!chosen} onClick={() => void add(chosen)}>{t("add")}</button>
      </span>
    </>
  );
  return <GivenPick t={t} names={props.names} kind="list" title={t("addToListTitle")} placeholder={t("addToListFind")} look="m-list-pick" chosen={chosen} foot={foot}
    onClose={props.onClose} onPick={setChosen} />;
}
