// Under the words of a message an earlier page left on its way
// (leftSends.ts): that it is being sent, or that it wasn't — and why, where
// the server said — with sending it again and deleting it.
import { whyWords } from "./FailedLine";
import type { MessageActions, ShownMessage } from "./Message";
import type { Words } from "./words";

export function LeftLine({ t, message, actions }: { t: Words; message: ShownMessage; actions: MessageActions }) {
  const id = message.client;
  if (!message.left || !id) return null;
  if (message.left === "waits") return <div className="m-left-line m-left-waits" role="status">{t("leftSending")}</div>;
  return (
    <div className="m-left-line">
      <span className="m-left-not" role="status">{t("leftNotSent")}</span>
      {message.refused && <span>{whyWords(t, message.refused)}</span>}
      <button type="button" className="m-link-button" onClick={() => actions.onSendAgain?.(id)}>{t("leftSendAgain")}</button>
      <button type="button" className="m-link-button" onClick={() => actions.onDropSend?.(id)}>{t("delete")}</button>
    </div>
  );
}
