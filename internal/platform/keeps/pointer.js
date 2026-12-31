// Written first in an endpoint's page that keeps things (endpoint_keeps.go), as
// it stands on a screen nobody uses: the pointer goes while it is still, and
// comes back as it is moved. A browser says it moved as what is under it
// changes too; one at the same place didn't.
(() => {
  const STILL_MS = 3000;
  const hides = document.createElement("style");
  hides.textContent = "*,*::before,*::after{cursor:none!important}";
  let x = -1, y = -1, still;
  const shows = () => {
    clearTimeout(still);
    if (hides.parentNode) hides.parentNode.removeChild(hides);
    still = setTimeout(() => document.documentElement.appendChild(hides), STILL_MS);
  };
  const moved = (event) => {
    if (event.type === "mousemove" && event.screenX === x && event.screenY === y) return;
    x = event.screenX;
    y = event.screenY;
    shows();
  };
  for (const what of ["mousemove", "mousedown", "wheel"]) addEventListener(what, moved, { capture: true, passive: true });
  shows();
})();
