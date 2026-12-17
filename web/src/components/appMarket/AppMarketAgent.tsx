import { useTranslation } from "react-i18next";
import type { Session } from "@/types";
import { useAgentAppText } from "./useAgentAppText";
import css from "./AppMarket.module.css";
import panels from "./AppMarketPanels.module.css";

/**
 * "에이전트에게 만들게 하기", where no app the server's administrator looks
 * for is listed — or whenever they ask for it from the list's end or the "⋯"
 * menu: the words to paste into an AI agent working on their computer,
 * filled with what they searched for and theirs to rewrite, a button that
 * copies them (with the agent's way to connect to this server before them),
 * and what happens next in three steps. The words are the market's to hold,
 * so what someone wrote stays as they search again or look at the list, and
 * nothing bounds how long they are: they go into the copied text alone.
 */
export function AppMarketAgent({ session, words, wish, onWish, heading }: {
  session: Session;
  /** What the person searched for, which the words start from. */
  words: string;
  /** What they wrote in the words' place, null until they write there. */
  wish: string | null;
  onWish(wish: string): void;
  /** The line over it when nothing matched the search or the category. */
  heading?: string;
}) {
  const { t } = useTranslation("serverConsole");
  const agent = useAgentAppText(session);
  const asked = wish ?? (words.trim() ? t("apps.market.agent.wishFor", { words: words.trim() }) : "");
  return (
    <section className={panels.agent} aria-labelledby="app-market-agent-title" data-market-agent>
      {heading ? (
        <>
          <h2 className={panels.agentHeading} data-market-empty>{heading}</h2>
          <p className={panels.agentLead}>{t("apps.market.agent.lead")}</p>
        </>
      ) : null}
      <div className={panels.agentBox}>
        <h3 id="app-market-agent-title">{t("apps.market.agent.title")}</h3>
        <label className={panels.agentField}>
          <span>{t("apps.market.agent.wishLabel")}</span>
          <textarea rows={4} value={asked} placeholder={t("apps.market.agent.wishPlaceholder")}
            onChange={(event) => onWish(event.target.value)} data-market-agent-wish />
        </label>
        {agent.unencrypted ? <p className={panels.agentNote} role="note">{agent.unencrypted}</p> : (
          <div className={panels.agentCopy}>
            <button type="button" className={css.primaryButton} onClick={() => void agent.copy(asked.trim())} data-market-agent-copy>
              {t("apps.market.agent.copy")}</button>
            <span>{t("apps.market.agent.copyHint")}</span>
          </div>
        )}
        {agent.error ? <p className={css.error} role="alert">{agent.error}</p> : null}
        <ol className={panels.agentSteps}>
          <li>{t("apps.market.agent.stepMake")}</li>
          <li>{t("apps.market.agent.stepAsk")}</li>
          <li>{t("apps.market.agent.stepInstall")}</li>
        </ol>
      </div>
    </section>
  );
}
