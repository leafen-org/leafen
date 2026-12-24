import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import { agentRefusalText } from "@/components/settings/AgentAllowByCode";
import { keyLifetimeEnd } from "@/components/settings/KeyLifetimeRow";
import { agentConnectAddress } from "@/lib/agentConnection";
import { makeAgentConnectionText } from "@/lib/agentConnectionText";
import { useCopyNotice } from "@/lib/copyNotice";
import { keyLifetimeOffered, useHeldKeyDays } from "@/lib/heldKeyDays";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { publishedAddressReached, serverOrigin } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import { copyParts } from "../../../../shared-web/src/copyParts";

// How long a text's one-time code works, as the server makes it.
const CODE_LIFETIME_MS = 10 * 60_000;

/**
 * "에이전트에게 만들게 하기": the one text an agent connects with ("AI
 * 에이전트 연결"), ending with the words that have it make an app on the app
 * platform with the server's administrator — the platform's guide and SDK at
 * this server's address — and install it at once, the platform asking them
 * once (the agent passes its question on, rather than asking first); and the
 * app they have in mind, as they wrote it. The text
 * is made at the press and kept while its code works and the words are the
 * same. `unencrypted` says the server's address can't carry an agent's key,
 * with the words why; `copy` copies the text, `error` why it couldn't.
 */
export function useAgentAppText(session: Session) {
  const { t } = useTranslation(["workspaceSettingsDialog"]);
  const copyNotice = useCopyNotice();
  const [address, setAddress] = useState(() => agentConnectAddress("", serverOrigin()));
  useEffect(() => {
    let live = true;
    void fetchRuntimeConfig(true).then(({ config }) => {
      if (live) setAddress(agentConnectAddress(publishedAddressReached(config), serverOrigin()));
    }, () => undefined);
    return () => {
      live = false;
    };
  }, []);
  // The key the text's code is traded for lives as long as the connect window's would, within the organization's days.
  const heldDays = useHeldKeyDays(session);
  const lifetime = keyLifetimeOffered("1y", heldDays, true);
  const made = useRef<{ text: string; at: number; origin: string; wish: string } | null>(null);
  const making = useRef<{ wish: string; text: Promise<string> } | null>(null);
  const [error, setError] = useState("");

  function makeText(wish: string): Promise<string> {
    const kept = made.current;
    if (kept && kept.origin === address.origin && kept.wish === wish && Date.now() - kept.at < CODE_LIFETIME_MS) return Promise.resolve(kept.text);
    if (making.current?.wish === wish) return making.current.text;
    const text = (async () => {
      await i18next.loadNamespaces("agentPrompt");
      const words = { guide: `${address.origin}/a/_platform/guide`, sdk: `${address.origin}/a/_platform/sdk/`, wish, copied: true, interpolation: { escapeValue: false } };
      const startWith = [String(i18next.t("agentPrompt:buildApp", words)),
        ...(wish ? [String(i18next.t("agentPrompt:buildAppWish", words))] : [])].join("\n\n");
      const text = await makeAgentConnectionText(session, {
        workspaceId: "", clientName: t("agents.otherClientName"), expiresIn: lifetime,
        keyEnds: keyLifetimeEnd(lifetime, heldDays), publicAddress: address.outside ? address.origin : "", startWith, canTurnOnPublic: true,
      });
      made.current = { text, at: Date.now(), origin: address.origin, wish };
      return text;
    })().finally(() => {
      if (making.current?.wish === wish) making.current = null;
    });
    making.current = { wish, text };
    return text;
  }

  // Safari lets a click copy only what it starts copying during the click, so
  // a text still being made starts its copy at the press through the one
  // shared way, as a part still being made (copyParts.ts), as the connect
  // window's does.
  async function copy(wish: string) {
    setError("");
    const ready = made.current !== null && made.current.wish === wish;
    const text = makeText(wish);
    const writing = ready ? undefined : copyParts({ "text/plain": text });
    try {
      await copyNotice(await text, undefined, undefined, writing);
    } catch (failure) {
      setError(agentRefusalText(failure, t, "agents.codeFailed"));
    }
  }

  const unencrypted = address.limit === "https-required" ? t("agents.httpsRequired", { origin: address.origin }) : "";
  return { copy, error, unencrypted };
}
