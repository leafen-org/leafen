import type { PointerEvent as ReactPointerEvent } from "react";
import { useTranslation } from "react-i18next";
import { inlineEndKey, inlineStartKey } from "@/lib/readingDirection";
import { widthHandleValues } from "@/lib/widthHandleValues";
import { styles } from "./sidebarStyles";

/**
 * The desktop sidebar's edge, which drags its width between `minWidth` and
 * `maxWidth`; a double press or Home gives it its width at first. A screen
 * reader hears where the width stands between the two in hundredths.
 */
export function SidebarResizeHandle({ width, minWidth, maxWidth, onResizeStart, onResizeNudge, onResizeReset }: {
  width: number;
  minWidth: number;
  maxWidth: number;
  onResizeStart: (event: ReactPointerEvent<HTMLDivElement>) => void;
  onResizeNudge: (delta: number) => void;
  onResizeReset: () => void;
}) {
  const { t } = useTranslation("sidebar");
  return (
    <div
      className={styles.resizeHandle}
      role="separator"
      aria-orientation="vertical"
      aria-label={t("resizeSidebar")}
      tabIndex={0}
      {...widthHandleValues(width, minWidth, maxWidth)}
      onPointerDown={onResizeStart}
      onDoubleClick={onResizeReset}
      // 10px a press, Shift or not.
      onKeyDown={(event) => {
        // Toward the page is narrower, whichever side the sidebar is on.
        if (event.key === inlineStartKey(event.currentTarget)) {
          event.preventDefault();
          onResizeNudge(-10);
        } else if (event.key === inlineEndKey(event.currentTarget)) {
          event.preventDefault();
          onResizeNudge(10);
        } else if (event.key === "Home") {
          event.preventDefault();
          onResizeReset();
        }
      }}
    />
  );
}
