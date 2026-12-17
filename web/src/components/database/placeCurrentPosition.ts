import { isPackagedClient } from "@/lib/packagedOrigins";

/** How long "현재 위치" waits for a position while the page is in front. */
const WAIT_MS = 10_000;
/** The longest it waits in all, however long an ask stays open. */
const CEILING_MS = 60_000;

/** Why no position came, as navigator.geolocation numbers it: 1 refused, 2 unavailable, 3 out of time; 0 stopped. */
export type PositionFailure = { code: number };

/**
 * The device's position for "현재 위치", once. Its wait must not count the
 * time the person spends reading the location ask: Chromium (browsers, the
 * Android and Windows apps' web views) counts a request's timeout from the
 * call, so reading the ask for a few seconds and then allowing it ended in
 * "couldn't get the location". Leafen's Mac and iPhone apps start its
 * timeout only once the person has answered, so there the request's own
 * timeout is used as it is. Elsewhere the wait is the page's own: it counts
 * only while the page is in front (a lost focus or a hidden page stops it,
 * and it starts over in full when the page is back) and, in a browser,
 * not while the browser says it is still asking (the permission's state is
 * "prompt"); the Android app takes the page out of focus while Android
 * asks. A slow first fix after allowing still comes, a position that never
 * comes still ends in the notice, and nothing waits more than a minute.
 * Aborting `signal` (the picker closed or moved on) stops it.
 */
export function currentPosition(signal: AbortSignal): Promise<GeolocationPosition> {
  return window.location.origin === "wails://localhost" ? timedByEngine(signal) : timedByPage(signal);
}

/**
 * What the Mac and iPhone apps say when the system doesn't let the app have
 * the location: the Mac app's WebKit (desktop/geolocation_darwin.m) says so
 * as a position it couldn't find, since a refusal would hold for the page's
 * life and keep the location off after it is turned on in the system's
 * settings; the iPhone app says it in the same words.
 */
const APP_REFUSED = "leafen: location not allowed";

function timedByEngine(signal: AbortSignal): Promise<GeolocationPosition> {
  return new Promise((resolve, reject) => {
    const end = (finish: () => void) => { clearTimeout(ceiling); signal.removeEventListener("abort", aborted); finish(); };
    const aborted = () => end(() => reject({ code: 0 } satisfies PositionFailure));
    // An ask nobody answers leaves WebKit's timeout unstarted; the minute still ends it.
    const ceiling = setTimeout(() => end(() => reject({ code: 3 } satisfies PositionFailure)), CEILING_MS);
    signal.addEventListener("abort", aborted, { once: true });
    navigator.geolocation.getCurrentPosition(
      (position) => end(() => resolve(position)),
      (failure) => end(() => reject({ code: failure?.message === APP_REFUSED ? 1 : failure?.code ?? 2 })),
      { enableHighAccuracy: false, timeout: WAIT_MS, maximumAge: 0 },
    );
  });
}

function timedByPage(signal: AbortSignal): Promise<GeolocationPosition> {
  return new Promise((resolve, reject) => {
    const geolocation = navigator.geolocation;
    let done = false;
    let covered = false;
    let asking = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let watch: number | undefined;
    let permission: PermissionStatus | undefined;
    const ceiling = setTimeout(() => fail({ code: 3 }), CEILING_MS);
    const count = () => {
      clearTimeout(timer);
      timer = !covered && !asking && document.visibilityState === "visible"
        ? setTimeout(() => fail({ code: 3 }), WAIT_MS)
        : undefined;
    };
    const lost = () => { covered = true; count(); };
    const back = () => { covered = false; count(); };
    const answered = () => { asking = permission?.state === "prompt"; count(); };
    const stop = () => {
      done = true;
      clearTimeout(timer);
      clearTimeout(ceiling);
      if (watch !== undefined) geolocation.clearWatch(watch);
      window.removeEventListener("blur", lost);
      window.removeEventListener("focus", back);
      document.removeEventListener("visibilitychange", count);
      permission?.removeEventListener("change", answered);
      signal.removeEventListener("abort", aborted);
    };
    function fail(failure: PositionFailure) { stop(); reject(failure); }
    function aborted() { fail({ code: 0 }); }
    window.addEventListener("blur", lost);
    window.addEventListener("focus", back);
    document.addEventListener("visibilitychange", count);
    signal.addEventListener("abort", aborted);
    // No timeout of the engine's own: the waits above are the only ones.
    watch = geolocation.watchPosition(
      (position) => { stop(); resolve(position); },
      (failure) => fail({ code: failure?.code ?? 2 }),
      { enableHighAccuracy: false, maximumAge: 0 },
    );
    if (signal.aborted) { aborted(); return; }
    count();
    // A browser reports whether it is still asking; the apps' web views report "prompt" throughout.
    if (!isPackagedClient() && navigator.permissions?.query) {
      void navigator.permissions.query({ name: "geolocation" }).then((status) => {
        if (done) return;
        permission = status;
        status.addEventListener("change", answered);
        answered();
      }, () => undefined);
    }
  });
}
