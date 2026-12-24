import { useEffect, useState } from "react";
import { giveUpSignInThroughApp } from "@/lib/appSignIn";
import { deviceToReturnTo } from "@/lib/desktopFirstRun";
import { isPhoneApp } from "@/lib/packagedOrigins";
import { returnToLocalProfile } from "@/lib/profileSwitch";

/**
 * The way back from another server's sign-in in the app's own screen: to
 * this device, or on a phone, which runs no server of its own, to its start
 * (FirstInstall). It is offered once the app says there is somewhere to go
 * back to (deviceToReturnTo) — none on a computer whose organization named
 * the server and that serves nothing itself, where the way back led to the
 * same sign-in. Leaving the screen, that way or any other, gives up a login
 * left in the computer's browser (giveUpSignInThroughApp).
 */
export function useWayBackToDevice(offered: boolean): { leave?: () => void; toStart: boolean } {
  const [there, setThere] = useState(false);
  useEffect(() => () => { void giveUpSignInThroughApp(); }, []);
  useEffect(() => {
    if (!offered) return undefined;
    let current = true;
    void deviceToReturnTo().then((answer) => { if (current) setThere(answer); });
    return () => { current = false; };
  }, [offered]);
  return {
    leave: offered && there ? () => { void giveUpSignInThroughApp().then(returnToLocalProfile); } : undefined,
    toStart: offered && isPhoneApp(),
  };
}
