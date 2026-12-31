"use client";

import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import i18next from "i18next";
import { ToastStack } from "@/components/ToastStack";
import { newId } from "./ids";
import { refusedForNowLately } from "./serverBusy";
import type { LiveAnnouncement, ToastAction, ToastMessage } from "./toastStackView";

type ProductToastTone = NonNullable<ToastMessage["tone"]>;

// Every toast stays five seconds unless what says it sets its own time, with
// a button or without, an error or not: long enough to read a line and press
// its button, short enough not to stand in the way.
const TOAST_LIFETIME_MS = 5_000;

type ProductToastContextValue = {
  dismissToast: (id: string) => void;
  /** Several actions show in order; the last one sets how long it stays. One
   * kept stays until it is dismissed by what said it (a state that lasts), or,
   * kept "until closed", by the person. */
  notify: (message: string, tone?: ProductToastTone, action?: ToastAction | readonly ToastAction[], icon?: ToastMessage["icon"], detail?: string, person?: ToastMessage["person"], kept?: boolean | "until closed") => void;
  /** Closes the toast showing this message, if one does (a message shows once: notify replaces it). */
  dismissMessage: (message: string) => void;
  /** Takes away the failures still showing, as when the sign-in they came from ends. */
  dismissErrors: () => void;
  /** Says a message to a screen reader only, nothing drawn ("1개 블록 삭제됨"
   * when blocks go). */
  announce: (message: string) => void;
};

// How long an announcement's words stay in the live region: long enough for a screen reader to say them.
const ANNOUNCEMENT_KEPT_MS = 7000;

const ProductToastContext = createContext<ProductToastContextValue | null>(null);
// The stack the app has mounted, for what is drawn outside the app's tree
// (the Mac app's right-press menu, components/desktop/DesktopTextMenu.tsx).
let mountedStack: ProductToastContextValue | null = null;

// The messages the mounted stack shows now, for what stands in for one put
// away (useToastMessageShown).
let shownMessages = new Set<string>();
const shownListeners = new Set<() => void>();

function subscribeShown(listener: () => void) {
  shownListeners.add(listener);
  return () => { shownListeners.delete(listener); };
}

/** Whether a toast shows this message now: what stands in for it while it is closed asks so. */
export function useToastMessageShown(message: string) {
  return useSyncExternalStore(subscribeShown, () => shownMessages.has(message), () => false);
}

export function ProductToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [announcement, setAnnouncement] = useState<LiveAnnouncement | undefined>();
  const announce = useCallback((message: string) => setAnnouncement({ id: newId(), message }), []);
  // Said once, its words leave the live region a while later: a screen reader reading the page on, or
  // another page opened since, finds no "1개 블록 삭제됨" left over from before.
  useEffect(() => {
    if (!announcement) return undefined;
    const timer = setTimeout(() => setAnnouncement((now) => now?.id === announcement.id ? undefined : now), ANNOUNCEMENT_KEPT_MS);
    return () => clearTimeout(timer);
  }, [announcement]);
  const dismissalTimers = useRef(new Map<string, ReturnType<typeof setTimeout>>());
  // The timed toasts, each with its time on screen.
  const timed = useRef(new Map<string, number>());

  const dismissToast = useCallback((id: string) => {
    const timer = dismissalTimers.current.get(id);
    if (timer) clearTimeout(timer);
    dismissalTimers.current.delete(id);
    timed.current.delete(id);
    setToasts((current) => current.filter((toast) => toast.id !== id));
  }, []);

  const schedule = useCallback((id: string, lifetime: number) => {
    const timer = dismissalTimers.current.get(id);
    if (timer) clearTimeout(timer);
    dismissalTimers.current.set(id, setTimeout(() => dismissToast(id), lifetime));
  }, [dismissToast]);

  // A toast under the pointer or holding focus waits for it to leave, then
  // starts its whole time again, so it isn't gone while being read.
  const holdToast = useCallback((id: string, held: boolean) => {
    const lifetime = timed.current.get(id);
    if (lifetime === undefined) return;
    if (!held) { schedule(id, lifetime); return; }
    const timer = dismissalTimers.current.get(id);
    if (timer) clearTimeout(timer);
    dismissalTimers.current.delete(id);
  }, [schedule]);

  const show = useCallback((
    message: string,
    tone: ProductToastTone = "default",
    actions?: ToastAction | readonly ToastAction[],
    icon?: ToastMessage["icon"],
    detail?: string,
    person?: ToastMessage["person"],
    kept: boolean | "until closed" = false,
  ) => {
    const id = newId();
    const list: readonly ToastAction[] = actions === undefined ? [] : "label" in actions ? [actions] : actions;
    const action = list.at(-1), leadingActions = list.slice(0, -1);
    setToasts((current) => {
      // A message shows once — a question about a person once for each person (mentionInvite.ts).
      const next = [
        ...current.filter((toast) => toast.message !== message || toast.person?.userId !== person?.userId),
        { id, message, tone, action, ...(leadingActions.length ? { leadingActions } : {}), ...(icon ? { icon } : {}), ...(detail ? { detail } : {}), ...(person ? { person } : {}),
          ...(kept === "until closed" ? { untilClosed: true } : {}) },
      ];
      // Four at most: the oldest that goes by itself makes room first, a question waiting for its answer last.
      while (next.length > 4) {
        const passing = next.findIndex((toast) => toast.id !== id && timed.current.has(toast.id));
        next.splice(passing >= 0 ? passing : 0, 1);
      }
      return next;
    });
    const lifetime = kept || action?.autoDismissMs === null ? undefined : action?.autoDismissMs ?? TOAST_LIFETIME_MS;
    if (lifetime !== undefined) {
      timed.current.set(id, lifetime);
      schedule(id, lifetime);
    }
  }, [schedule]);

  // A failure told just as the server refused a request for now — after
  // asking it again long enough — says beside why, whatever its own words
  // (lib/serverBusy.ts); a change kept here to send later tells no failure.
  const notify = useCallback<ProductToastContextValue["notify"]>((message, tone, ...rest) => {
    show(message, tone, ...rest);
    const busy = i18next.t("common:serverBusy");
    if (tone === "error" && message !== busy && refusedForNowLately()) show(busy, "error");
  }, [show]);

  const dismissMessage = useCallback((message: string) => {
    setToasts((current) => {
      for (const toast of current) {
        if (toast.message !== message) continue;
        const timer = dismissalTimers.current.get(toast.id);
        if (timer) clearTimeout(timer);
        dismissalTimers.current.delete(toast.id);
        timed.current.delete(toast.id);
      }
      return current.filter((toast) => toast.message !== message);
    });
  }, []);

  const dismissErrors = useCallback(() => {
    setToasts((current) => {
      for (const toast of current) {
        if (toast.tone !== "error") continue;
        const timer = dismissalTimers.current.get(toast.id);
        if (timer) clearTimeout(timer);
        dismissalTimers.current.delete(toast.id);
        timed.current.delete(toast.id);
      }
      return current.filter((toast) => toast.tone !== "error");
    });
  }, []);

  useEffect(() => () => {
    for (const timer of dismissalTimers.current.values()) clearTimeout(timer);
    dismissalTimers.current.clear();
  }, []);

  useEffect(() => {
    const next = new Set(toasts.map((toast) => toast.message));
    if (next.size === shownMessages.size && [...next].every((message) => shownMessages.has(message))) return;
    shownMessages = next;
    for (const listener of shownListeners) listener();
  }, [toasts]);
  useEffect(() => () => {
    shownMessages = new Set();
    for (const listener of shownListeners) listener();
  }, []);

  const value = useMemo(() => ({ announce, dismissErrors, dismissMessage, dismissToast, notify }), [announce, dismissErrors, dismissMessage, dismissToast, notify]);
  useEffect(() => {
    mountedStack = value;
    return () => { if (mountedStack === value) mountedStack = null; };
  }, [value]);

  return (
    <ProductToastContext.Provider value={value}>
      {children}
      <ToastStack dismissToast={dismissToast} toasts={toasts} onHold={holdToast} announcement={announcement} />
    </ProductToastContext.Provider>
  );
}

/** The app's toast stack for what is drawn outside its tree; none before the app is drawn. */
export function appToastStack() {
  return mountedStack;
}

/** The toast stack when one is mounted; editors on published pages have none. */
export function useOptionalProductToast() {
  return useContext(ProductToastContext);
}

export function useProductToast() {
  const value = useContext(ProductToastContext);
  if (!value) throw new Error("useProductToast must be used inside ProductToastProvider.");
  return value;
}
