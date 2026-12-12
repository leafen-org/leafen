import { localFirstProductCache } from "./localFirstProductCache";
import { createOfflinePagePinService } from "./offlinePagePinService";
import { forgetPinsForWalk, pinsForWalk } from "./pinWalkRead";

export const offlinePagePinService = createOfflinePagePinService({
  ...localFirstProductCache.pins,
  walkPins: pinsForWalk,
  setPin: (userId, pageId, pinned) => {
    forgetPinsForWalk();
    return localFirstProductCache.pins.setPin(userId, pageId, pinned);
  },
});
