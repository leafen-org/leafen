import { Trans } from "react-i18next";

import { waysAmong } from "../../../shared-web/src/waysWhole/among";

/** Trans for a line that says a way through the screens, which it holds whole as the app's other lines do (shared-web/src/waysWhole). */
export const WayTrans = ((props: Parameters<typeof Trans>[0]) => waysAmong(Trans(props))) as typeof Trans;
