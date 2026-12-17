import { useTranslation } from "react-i18next";
import { useServiceAnswers } from "./serverServices";

/**
 * What allowing an agent's connection means in the messenger, while it
 * answers on this server: there the agent writes in its person's name as
 * they would — in channels with guests or joined to Slack too — without
 * asking them each message, so the person is told once, where they allow
 * it. Every screen that asks for that yes says it: the MCP consent screen,
 * the connection text's key line and the confirm for another computer's
 * code; the server's own question in the conversation says the same
 * (agent_connect_messenger_line.go). "" where the messenger doesn't answer.
 */
export function useAgentMessengerLine(): string {
  const { t } = useTranslation("authGate");
  return useServiceAnswers("messenger") ? t("mcpConsent.agentMessenger") : "";
}
