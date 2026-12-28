import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Window } from "@wailsio/runtime";
import { fieldEscape } from "@/lib/fieldKeyBoundary";
import type { WindowTabs } from "@/lib/windowTabs/tabs";
import type { WindowSide } from "@/lib/windowTabs/windowSide";
import { AllTabsList } from "./AllTabsList";

// The window is this wide and no taller than this, as the list is drawn in a page (TabMenus.module.css).
const WIDTH = 320;
const TALLEST = 480;

/** The small window of every open tab, under the row's button: it opens with the tabs as the row has them, and the one chosen is shown by the row. */
export function AllTabsWindow({ side }: { side: WindowSide }) {
  const list = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  // Counted, so it opens anew each time: nothing typed, the tab shown chosen.
  const [opened, setOpened] = useState<{ tabs: WindowTabs; count: number } | null>(null);
  useEffect(() => {
    const stop = side.on("leafen:tabs-all", (said) => {
      setOpened((was) => ({ tabs: JSON.parse(said) as WindowTabs, count: (was?.count ?? 0) + 1 }));
    });
    void side.allReady().catch(() => undefined);
    return stop;
  }, [side]);
  useLayoutEffect(() => {
    if (!opened || !list.current) return;
    input.current?.focus();
    void Window.SetSize(WIDTH, Math.min(TALLEST, Math.ceil(list.current.scrollHeight)));
  }, [opened]);
  const close = useCallback(() => void side.all({ open: false, end: 0, foot: 0, tabs: "" }), [side]);
  if (!opened) return null;
  return (
    <div onKeyDown={(event) => fieldEscape(event) && close()}>
      <AllTabsList key={opened.count} whole list={list} input={input} tabs={opened.tabs} onShow={(id) => void side.picked(id)} onClose={close} />
    </div>
  );
}
