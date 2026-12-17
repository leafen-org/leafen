// A message added to a list, as Slack's message menu does (구성 › 리스트에
// 추가…): a list picked by its title, the message's words made a new item's
// name, and the item opened to fill in its other fields.
import { callMethod } from "./api";
import { GivenPick } from "./GivenPick";
import { broadcast } from "./liveBus";
import type { ShownMessage } from "./Message";
import { plainText } from "./mrkdwn";
import type { Words } from "./words";

type Schema = { list?: { list_metadata?: { schema?: { id: string; is_primary_column?: boolean }[] } } };

export function AddToList(props: { t: Words; message: ShownMessage; names: Record<string, string>; onClose: () => void }) {
  const { t } = props;
  async function add(list: string) {
    props.onClose();
    const info = (await callMethod("slackLists.info", { list_id: list })) as Schema & { ok: boolean; error?: string };
    if (!info.ok) return broadcast({ type: "refused", why: info.error ?? "" });
    const columns = info.list?.list_metadata?.schema ?? [];
    const name = columns.find((column) => column.is_primary_column) ?? columns[0];
    const words = plainText(props.message.text, props.names).trim();
    const blocks = [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: words }] }] }];
    const answer = await callMethod("slackLists.items.create", {
      list_id: list,
      initial_fields: JSON.stringify(name ? [{ column_id: name.id, rich_text: blocks }] : []),
    });
    if (!answer.ok) return broadcast({ type: "refused", why: answer.error });
    broadcast({ type: "open_list", file: list, item: (answer.item as { id: string }).id });
  }
  return <GivenPick t={t} names={props.names} kind="list" title={t("addToListTitle")} onClose={props.onClose} onPick={(list) => void add(list)} />;
}
