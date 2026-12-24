import { useLayoutEffect, useSyncExternalStore } from "react";

// The windows the app draws beside the product rather than from it, each on
// its own as the page opens: another server's page asking to list this
// account's workspaces (ServerConnectConsent), an agent's request to connect
// (LocalAgentRequests), the notice of a link this browser didn't use
// (SignedInLinkNotice) and another account's sign-in that a server's switcher
// opened here (AddAccountWindow) — or that the person opened from the start
// screen or the workspace menu, "새 기기 로그인" (DeviceSignInDialog) and "AI
// 에이전트 연결" (AgentConnectDialog). Drawn before what the product opens by
// itself, they ended under it: a window opened after one stands over it as
// the top window and shuts it from the pointer and the keys while it stays
// drawn on top (2026-12-11: signed in to a new server through another
// server's "다른 서버의 계정 추가", the first run's address step opened under
// its "허용" window, whose answers pressed nothing while Tab went to the
// step's hidden "완료"; the "계정 추가" window opened there took no typing;
// 2026-12-22: an outside address opened from "AI 에이전트 연결" had the phone
// offered under it, and the address's own "완료" pressed nothing).
// While one shows, what waits for a window over the product waits for it
// (productWindows.ts windowOverProduct: the first run's steps, ⌘N, ⌘/), and
// so does the sidebar's offer to make a workspace.

const shown = new Set<object>();
const listeners = new Set<() => void>();

function tell() {
  for (const listener of [...listeners]) listener();
}

/** Whether such a window is on screen now. */
export function windowBesideProduct(): boolean {
  return shown.size > 0;
}

export function subscribeWindowsBesideProduct(listener: () => void): () => void {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Counts the window drawing this while `open`, from the commit it is drawn in. */
export function useWindowBesideProduct(open: boolean): void {
  useLayoutEffect(() => {
    if (!open) return undefined;
    const mark = {};
    shown.add(mark);
    tell();
    return () => {
      shown.delete(mark);
      tell();
    };
  }, [open]);
}

/** Whether one is on screen while that is `asked`, drawn again as it changes: with nothing waiting on it, one opening redraws nothing here. */
export function useWindowBesideProductShown(asked: boolean): boolean {
  return useSyncExternalStore(subscribeWindowsBesideProduct, () => asked && windowBesideProduct(), () => false);
}
