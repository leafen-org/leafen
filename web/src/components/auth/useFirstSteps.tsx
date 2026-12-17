import { type ReactNode, Suspense, useCallback, useEffect, useRef, useState } from "react";
import { ProductLoadingScreen } from "@/components/loading/ProductLoadingScreen";
import { lazyScreen } from "@/lib/lazyScreen";
import type { Session } from "@/types";

const AuthenticatedAccountGates = lazyScreen(() => import("./AuthenticatedAccountGates").then((module) => ({
  default: module.AuthenticatedAccountGates,
})), { entry: true });

/**
 * A sign-in's first steps (signInGoesOn.ts signInStanding) where it goes on
 * to something other than the documents, which ask them as they open: a
 * service's page, an app signing in through this browser. `show` puts them on
 * the screen and tells `over` once they are; meanwhile `shown` says so and
 * `screen` is what is drawn. A sign-out from them, or the sign-in ending,
 * leaves what waited for them.
 */
export function useFirstSteps(session: Session | null, onSession: (session: Session | null) => void): {
  show: (over?: () => void) => void;
  shown: boolean;
  screen: ReactNode;
} {
  const [shown, setShown] = useState(false);
  const waiting = useRef<() => void>(() => undefined);
  const show = useCallback((over: () => void = () => undefined) => {
    waiting.current = over;
    setShown(true);
  }, []);
  const over = useCallback(() => {
    setShown(false);
    const goOn = waiting.current;
    waiting.current = () => undefined;
    goOn();
  }, []);
  const account = session?.user.id ?? "";
  useEffect(() => () => {
    waiting.current = () => undefined;
    setShown(false);
  }, [account]);
  return { show, shown, screen: session && shown ? (
    <Suspense fallback={<ProductLoadingScreen source="auth" />}>
      <AuthenticatedAccountGates key={account} session={session} onSession={onSession} onStepsOver={over} />
    </Suspense>
  ) : null };
}
