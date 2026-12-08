import { useTranslation } from "react-i18next";
import { keyRefusalWordsKey, type KeyRefusal, type KeyRefusalNext } from "@/lib/keyRefusal";
import { styles as settingsStyles } from "./workspaceSettingsOverviewStyles";
import notice from "./SettingsRowNotice.module.css";

// Where its organization's key policy refuses a listed key now, its row says
// why and what is left to do, in the red notice an administrator's refusal
// takes — the same words in every list of keys: the agent connections, the
// settings' connections and tokens, the developer tools' lists — and on the
// page those lists send a person to, beside the button that makes the key
// again: an API token connection's, an MCP token's or agent connection's —
// where a press there was refused, said as it happens (alert).

/** The words for a key the policy refuses in these workspaces. */
export function useKeyRefusalWords() {
  const { t } = useTranslation("workspaceSettingsDialog");
  return (refusal: KeyRefusal, next: KeyRefusalNext, workspaces: string) =>
    t(`agents.keyRefused.${keyRefusalWordsKey(refusal, next)}`, { workspaces });
}

/** Among a list row's words, or under a key on its page. */
export function KeyRefusalNotice({ refusal, next, workspaces, alert }: {
  refusal: KeyRefusal | undefined; next: KeyRefusalNext; workspaces: string; alert?: boolean;
}) {
  const words = useKeyRefusalWords();
  return refusal ? (
    <div className={settingsStyles.errorText} data-key-refused={refusal} data-key-refused-next={next}
      role={alert ? "alert" : undefined}>{words(refusal, next, workspaces)}</div>
  ) : null;
}

/** A failure of a press on a key's row, said there, as its policy notice is. */
export function KeyRowFailure({ message }: { message: string }) {
  return message ? <div className={settingsStyles.errorText} role="alert" data-key-row-failure>{message}</div> : null;
}

/** In a table: a row of its own under the key's row, across every column, as a row's failure stands there. */
export function KeyRefusalTableRow({ refusal, next, workspaces, columns }: {
  refusal: KeyRefusal | undefined; next: KeyRefusalNext; workspaces: string; columns: number;
}) {
  const words = useKeyRefusalWords();
  return refusal ? (
    <tr className={notice.tableRow} data-key-refused-row>
      <td colSpan={columns}><div className={settingsStyles.errorText} data-key-refused={refusal}>{words(refusal, next, workspaces)}</div></td>
    </tr>
  ) : null;
}
