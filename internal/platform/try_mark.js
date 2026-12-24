// The mark on every page of a server started to try apps (internal/app
// try_apps_mark.go): that it is one, that no mail or push leaves it, and the
// time on the apps' clock, with the way to the page of the tries. It is drawn
// in elements of its own with nothing of the page's, whatever page it is on. A
// window with pages of its own draws it too (shared-web triesMark.ts), and says
// which server it is of.
(() => {
  if (window.top !== window || document.getElementById("leafen-tries-apps")) return;
  const korean = (document.documentElement.lang || navigator.language || "").toLowerCase().startsWith("ko");
  const words = korean
    ? { tries: "앱 테스트 서버", keeps: "메일과 알림이 밖으로 나가지 않습니다", clock: "앱의 시각", open: "테스트 도구", from: "앱을 테스트하려고 띄운 서버입니다" }
    : { tries: "Apps are tried here", keeps: "no mail or push leaves this server", clock: "The apps’ time", open: "Try tools", from: "This server was started to try apps" };
  const server = document.documentElement.dataset.triesApps ?? "";
  const make = (tag, style, text) => {
    const made = document.createElement(tag);
    Object.assign(made.style, style);
    if (text) made.textContent = text;
    return made;
  };
  const host = make("div", { all: "initial", position: "fixed", insetBlockStart: "0", insetInline: "0", display: "flex", justifyContent: "center",
    pointerEvents: "none", zIndex: "2147483647" });
  host.id = "leafen-tries-apps";
  host.setAttribute("role", "status");
  host.lang = korean ? "ko" : "en";
  // It takes no press but on its link: what it lies over, such as a search field at the top, is pressed through it.
  const line = make("div", { display: "flex", gap: "8px", maxWidth: "calc(100vw - 16px)", boxSizing: "border-box", padding: "2px 10px 3px",
    borderRadius: "0 0 8px 8px", background: "#7a4b00", color: "#ffffff", font: "500 11px/16px ui-sans-serif, -apple-system, 'Segoe UI', 'Apple SD Gothic Neo', 'Noto Sans KR', sans-serif",
    whiteSpace: "nowrap", overflow: "hidden" });
  const clock = make("span", { overflow: "hidden", textOverflow: "ellipsis" });
  const open = make("a", { color: "#ffffff", textDecoration: "underline", cursor: "pointer", pointerEvents: "auto" }, words.open);
  open.title = `${words.from}: ${words.keeps}.`;
  open.href = `${server}/a/_platform/try/`;
  if (server && server !== location.origin) open.target = "_blank";
  line.append(make("span", { fontWeight: "700" }, words.tries), clock, open);
  host.append(line);
  document.body.append(host);
  // A page that draws itself anew takes what isn't its own out of its body.
  new MutationObserver(() => { if (!host.isConnected) document.body.append(host); }).observe(document.body, { childList: true });
  const look = async () => {
    if (document.visibilityState === "hidden") return;
    try {
      const said = await (await fetch(`${server}/a/_platform/try/clock`, { cache: "no-store" })).json();
      const ahead = said.aheadMs;
      clock.textContent = ahead < 1000 ? "" : `${words.clock} ${new Intl.DateTimeFormat(korean ? "ko" : "en", { ...(new Date(Date.now() + ahead).getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }), month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })
        .format(new Date(Date.now() + ahead))}`;
    } catch {
      // The server is gone, or starts again: what the mark says stays.
    }
  };
  document.addEventListener("visibilitychange", look);
  addEventListener("leafen-tries-moved", look);
  setInterval(look, 5000);
  void look();
})();
