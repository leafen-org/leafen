import type { PageGuestLink } from "@/accessRequestWire.generated";
import { api } from "@/api";
import { i18next } from "@/i18n";
import type { Session } from "@/types";
import type { WorkspaceGuestWebLink } from "@/workspaceMembershipWire.generated";
import { readWorkspaceGuestLinks, turnOffGuestLink } from "./guestInviteLinks";
import { takeOffWeb } from "./publicContentOff";
import { settingsErrorMessage } from "./settingsErrors";

export type GuestLeftOpen = {
  /** How many of their pages stay open to them on the web; null while it isn't known. */
  webPages: number | null;
  webLinks: readonly WorkspaceGuestWebLink[];
  guestLinks: readonly PageGuestLink[];
  /** The links turned off in the window, which keep their line. */
  off: ReadonlySet<string>;
  busy: string;
  error: string;
};

export const webLinkKey = (link: WorkspaceGuestWebLink) => `${link.pageId ?? ""}:${link.databaseId ?? ""}`;

/**
 * What stays open once guests are taken out of a workspace, for the question
 * asked first: the web links and sites their pages are open by, and the guest
 * invite links that still let someone in — each turned off from there. Kept
 * outside a component, since the question is drawn in a root of its own
 * (ConfirmActionDialog). A part that can't be read isn't said to be closed.
 */
export async function readGuestLeftOpen(session: Session, workspaceId: string, guests: readonly string[]) {
  const signal = AbortSignal.timeout(5000);
  const [web, links] = await Promise.allSettled([
    api.readGuestLeftOpen(session, workspaceId, guests, signal), readWorkspaceGuestLinks(session, workspaceId, signal),
  ]);
  let state: GuestLeftOpen = {
    webPages: web.status === "fulfilled" ? web.value.webPages : null,
    webLinks: web.status === "fulfilled" ? web.value.webLinks : [],
    guestLinks: links.status === "fulfilled" ? links.value.filter((link) => !link.stopped) : [],
    off: new Set(), busy: "", error: "",
  };
  const listeners = new Set<() => void>();
  const set = (change: Partial<GuestLeftOpen>) => {
    state = { ...state, ...change };
    for (const listener of listeners) listener();
  };
  async function turnOff(key: string, act: () => Promise<void>, failed: string) {
    if (state.busy) return;
    set({ busy: key, error: "" });
    try {
      await act();
      set({ busy: "", off: new Set([...state.off, key]) });
    } catch (failure) {
      set({ busy: "", error: settingsErrorMessage(failure, failed) });
    }
  }
  return {
    get: () => state,
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    turnOffLink: (link: PageGuestLink) => turnOff(link.id, () => turnOffGuestLink(session, link.id), i18next.t("topBar:guestLinkOffFailed")),
    turnOffWeb: (link: WorkspaceGuestWebLink) => turnOff(webLinkKey(link), async () => {
      const page = { pageId: link.pageId ?? "", databaseId: link.databaseId };
      if (link.site) await takeOffWeb(session, page, "site");
      if (link.link) await takeOffWeb(session, page, "link");
      // Another link may still open the same page: the count is the server's to say.
      const left = await api.readGuestLeftOpen(session, workspaceId, guests).catch(() => null);
      set({ webPages: left ? left.webPages : null });
    }, i18next.t("workspaceSettingsDialog:publicTurnOffFailed")),
  };
}

export type GuestLeftOpenStore = Awaited<ReturnType<typeof readGuestLeftOpen>>;
