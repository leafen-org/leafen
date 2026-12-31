import type { InteractiveAutomationUnsentStep } from "@/interactiveAutomationWire.generated";
import { i18next } from "@/i18n";
import { openServerAdmin } from "@/components/serverAdmin/serverAdminModel";
import { loadSession } from "@/lib/authSessionStore";
import type { useOptionalProductToast } from "./productToast";
import { readServerAdministrator } from "./serverAdministrator";

type Reason = InteractiveAutomationUnsentStep["reason"];

const WORDS: Record<Reason, string> = {
  email_off: "mailOff",
  email_failed: "mailFailed",
  email_uncertain: "mailUncertain",
  email_often: "mailOften",
  webhook_off: "webhookOff",
  webhook_address: "webhookAddress",
  webhook_unreachable: "webhookUnreachable",
  webhook_timeout: "webhookTimeout",
  webhook_refused: "webhookRefused",
  webhook_failed: "webhookFailed",
  slack_off: "slackOff",
  slack_failed: "slackFailed",
  outside_off: "outsideOff",
  failed: "failed",
};

const said = (key: string, values?: Record<string, unknown>) => i18next.t(`blockItem:button.unsent.${key}`, values) as string;

/**
 * What a run says of the steps that sent nothing: which of the button's steps
 * and why, one line for each reason. A webhook that didn't go through ended
 * the run, so its line begins with the button not having run. `steps` is how
 * many the button has: the only one isn't numbered.
 */
export function buttonUnsentLines(unsent: readonly InteractiveAutomationUnsentStep[], steps: number) {
  const alike = new Map<string, InteractiveAutomationUnsentStep[]>();
  for (const step of unsent) {
    const key = [step.reason, step.status || "", step.retrying === true, step.stopped === true].join();
    alike.set(key, [...(alike.get(key) ?? []), step]);
  }
  return [...alike.values()].map((same) => {
    const [{ reason, status, retrying, stopped }] = same;
    const why = said(WORDS[reason] ?? WORDS.failed, { status });
    return {
      reason,
      text: [
        stopped ? i18next.t("blockItem:button.failed") as string : "",
        steps > 1 ? said("atStep", { steps: same.map(({ step }) => step).join(", "), why }) : why,
        retrying ? said("retrying") : "",
      ].filter(Boolean).join(" "),
    };
  });
}

/**
 * Says them, over what else the run said: the steps that did run keep their
 * own notice, with its undo. Where the mail is what isn't set up, an
 * administrator of the server is offered its settings.
 */
export async function sayButtonUnsent(
  toast: ReturnType<typeof useOptionalProductToast>, unsent: readonly InteractiveAutomationUnsentStep[], steps: number,
) {
  if (!toast || !unsent.length) return;
  const session = unsent.some(({ reason }) => reason === "email_off") ? loadSession() : null;
  const administrator = session ? await readServerAdministrator(session) : false;
  for (const { reason, text } of buttonUnsentLines(unsent, steps)) {
    toast.notify(text, "default", administrator && reason === "email_off"
      ? { label: said("mailSettings"), onClick: () => openServerAdmin({ section: "server-email" }), autoDismissMs: 12_000 } : undefined);
  }
}
