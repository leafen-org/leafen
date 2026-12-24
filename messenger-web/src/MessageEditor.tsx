// A message edited in place: the box a message is written in, in the place of
// its words and files, holding both (its formatting tools above; +, Aa and
// emoji below; Cancel and Save on the right), Enter saving and Esc leaving it
// as it was. A file taken out of it comes off the message, and stays its
// owner's.
import { Composer } from "./Composer";
import { FailedLine } from "./FailedLine";
import type { ShownMessage } from "./Message";
import type { ShownFile } from "./MessageFiles";
import { richBlocks } from "./richtext";
import type { MessageEdits } from "./useBoxSend";
import type { WaitingFile } from "./waitingFiles";
import type { Words } from "./words";

/** A refused edit's words, files and why, back in the box. */
export type RefusedEdit = { text: string; blocks?: string; files: WaitingFile[]; why: string };

/** A message's files as the box holds those there already. */
const inBox = (files: ShownFile[] = []): WaitingFile[] => files.map(({ id, name, size, title, alt, mimetype, url, clip }) => ({
  id, name, size, title, alt_txt: alt, mimetype, url, picked: true,
  ...(clip && { media: { subtype: `slack_${clip.kind}`, duration_ms: clip.duration, audio_wave_samples: clip.samples } }),
}));

export function MessageEditor(props: {
  t: Words;
  language: string;
  message: ShownMessage;
  names: Record<string, string>;
  refused?: RefusedEdit;
  onSave: MessageEdits;
  onCancel: () => void;
}) {
  const { t, message, refused } = props;
  const text = refused ? refused.text : message.text;
  const kept = refused ? refused.blocks && JSON.parse(refused.blocks) : message.blocks;
  const blocks = richBlocks(kept).length > 0 || !text ? kept : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text }] }] }];
  const people = Object.entries(props.names).map(([id, name]) => ({ id, name }));
  return (
    <div className="m-edit" onKeyDown={(event) => event.key === "Escape" && !event.defaultPrevented && props.onCancel()}>
      {refused && <FailedLine t={t} why={refused.why} edit onClose={props.onCancel} />}
      <Composer t={t} language={props.language} people={people} names={props.names} draft={blocks} draftFiles={refused?.files ?? inBox(message.files)}
        placeholder={t("editPlaceholder")} inlineEdit={{ onSave: props.onSave, onCancel: props.onCancel }} />
    </div>
  );
}
