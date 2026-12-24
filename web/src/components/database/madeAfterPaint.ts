import { flushSync } from "react-dom";
import { afterNextPaint } from "@/lib/afterPress";

/**
 * Makes a relation, or a database beside another (useSourcesBeside.ts),
 * where making it draws the view or the page again with it: the frame its
 * "관계형 추가" is pressed in shows the press taken, and it is made once that
 * frame is painted. Drawn in the press, the table again with
 * its new column and the relation's settings held the press's answer back
 * some 200 to 300 ms on a slow device. It is made and drawn in one go, so
 * the settings it opens have the focus before the next key comes, and a key
 * pressed before that frame makes it at once and goes to them.
 */
export function madeAfterPaint<Made>(make: () => Promise<Made>): Promise<Made> {
  return new Promise((resolve, reject) => {
    let made = false;
    const go = () => {
      if (made) return;
      made = true;
      window.removeEventListener("keydown", go, true);
      flushSync(() => { make().then(resolve, reject); });
    };
    window.addEventListener("keydown", go, true);
    afterNextPaint(go);
  });
}
