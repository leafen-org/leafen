import { i18next } from "@/i18n";
import { confirmActions } from "@/components/ConfirmActionDialog";
import { pushRoute } from "@/lib/router";

const PUBLIC_PAGES_ADDRESS = "/settings?section=public-pages";

/**
 * Asks before a switch that keeps publishing off goes off — the workspace's
 * "보안", data loss prevention's or a teamspace's — as what was published
 * before opens to the web again at once: how many pages and forms (the
 * server's publicContentKept, which `read` reads anew), a number alone, as some
 * may be ones the person can't open; those they can are listed under the
 * settings' "공개 페이지", a press away, which leaves the switch on. With none to
 * open it doesn't ask. The number is read once more after a yes: were more to
 * open by then than was said — another of the switches went off meanwhile — it
 * asks again with that number. Resolves true only when the switch may go off;
 * `read` answers null when it couldn't be read, which its caller says.
 */
export async function mayReopenPublicContent(read: () => Promise<number | null | undefined>): Promise<boolean> {
  let said = 0;
  for (;;) {
    const kept = await read();
    if (kept === null) return false;
    if ((kept ?? 0) <= said) return true;
    said = kept ?? 0;
    if (!(await saidYes(said))) return false;
  }
}

async function saidYes(kept: number): Promise<boolean> {
  const answer = await confirmActions({
    message: i18next.t("workspaceSettingsDialog:publicReopenTitle", { count: kept }),
    detail: i18next.t("workspaceSettingsDialog:publicReopenDetail"),
    actions: [
      { value: "reopen", label: i18next.t("workspaceSettingsDialog:publicReopenConfirm") },
      { value: "list", label: i18next.t("workspaceSettingsDialog:publicReopenList") },
    ],
    roomy: true,
    markers: { dialog: { "data-public-reopen": String(kept) } },
  });
  if (answer === "list") {
    pushRoute(`${PUBLIC_PAGES_ADDRESS}&from=${encodeURIComponent(`${window.location.pathname}${window.location.search}`)}`);
  }
  return answer === "reopen";
}
