import { useTranslation } from "react-i18next";
import { keyRefusalWordsKey, type KeyRefusal, type KeyRefusalNext } from "@/lib/keyRefusal";
import { useAnsweringServices } from "@/lib/serverServices";
import { joinSentences } from "@/lib/sentenceGap";
import { styles as settingsStyles } from "./workspaceSettingsOverviewStyles";
import notice from "./SettingsRowNotice.module.css";

// Where its organization's key policy refuses a listed key now, its row says
// why and what is left to do, in the red notice an administrator's refusal
// takes — the same words in every list of keys: the agent connections, the
// settings' connections and tokens, the developer tools' lists — and on the
// page those lists send a person to, beside the button that makes the key
// again: an API token connection's, an MCP token's or agent connection's —
// where a press there was refused, said as it happens (alert).

// The services an organization's key policy holds its people's keys in as
// well (internal/app/service_key_policy.go), each named where it answers on
// this server: a key it refuses in one of its workspaces is refused there too.
const KEY_POLICY_SERVICES = ["drive", "messenger", "platform"] as const;

/** Those services that answer here, named as a sentence lists them; "" where none does. */
export function useKeyPolicyServices(): string {
  const { t, i18n } = useTranslation("workspaceSettingsDialog");
  const answering = useAnsweringServices();
  const names = KEY_POLICY_SERVICES.filter((name) => answering.includes(name)).map((name) => t(`agents.keyPolicyServices.${name}`));
  return names.length ? new Intl.ListFormat(i18n.language, { type: "conjunction" }).format(names) : "";
}

/**
 * The words for a key the policy refuses in these workspaces; a key the
 * services take (`inServices` — an agent connection's, an MCP token's) says
 * they refuse it too, where one answers.
 */
export function useKeyRefusalWords() {
  const { t } = useTranslation("workspaceSettingsDialog");
  const services = useKeyPolicyServices();
  return (refusal: KeyRefusal, next: KeyRefusalNext, workspaces: string, inServices = false) => {
    const words = t(`agents.keyRefused.${keyRefusalWordsKey(refusal, next)}`, { workspaces });
    return joinSentences([words, inServices && services && next !== "refresh" && t("agents.keyRefused.inServices", { services })]);
  };
}

/** Among a list row's words, or under a key on its page. */
export function KeyRefusalNotice({ refusal, next, workspaces, alert, inServices }: {
  refusal: KeyRefusal | undefined; next: KeyRefusalNext; workspaces: string; alert?: boolean; inServices?: boolean;
}) {
  const words = useKeyRefusalWords();
  return refusal ? (
    <div className={settingsStyles.errorText} data-key-refused={refusal} data-key-refused-next={next}
      role={alert ? "alert" : undefined}>{words(refusal, next, workspaces, inServices)}</div>
  ) : null;
}

/** A failure of a press on a key's row, said there, as its policy notice is. */
export function KeyRowFailure({ message }: { message: string }) {
  return message ? <div className={settingsStyles.errorText} role="alert" data-key-row-failure>{message}</div> : null;
}

/** In a table: a row of its own under the key's row, across every column, as a row's failure stands there. */
export function KeyRefusalTableRow({ refusal, next, workspaces, columns, inServices }: {
  refusal: KeyRefusal | undefined; next: KeyRefusalNext; workspaces: string; columns: number; inServices?: boolean;
}) {
  const words = useKeyRefusalWords();
  return refusal ? (
    <tr className={notice.tableRow} data-key-refused-row>
      <td colSpan={columns}><div className={settingsStyles.errorText} data-key-refused={refusal}>{words(refusal, next, workspaces, inServices)}</div></td>
    </tr>
  ) : null;
}
