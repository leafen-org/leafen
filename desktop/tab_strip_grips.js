// Where a Mac window's strip takes a press at once while the window is
// behind another (window_tabs_darwin.m): the row of its tabs, as Notion's
// app drags a tab of a window behind as soon as it is pressed (its Mac app,
// seen 2026-12-06: the tab moved, the window stayed). A press anywhere else
// only brings the window forward, as Notion's "+" does; the row's empty
// places move the window as before (tab_strip_edge.js). The row is told,
// as it shows in the strip's CSS pixels, whenever it moves or sizes.
(function () {
  "use strict";
  // strip: tabs (the tabs' row), list (the room it shows in), state and send.
  window.leafenStripGrips = function (strip) {
    let told = "";
    function tell() {
      const state = strip.state();
      if (!state || state.platform !== "mac") return;
      const row = strip.tabs.getBoundingClientRect();
      const room = strip.list.getBoundingClientRect();
      const x = Math.round(Math.max(row.left, room.left)), right = Math.round(Math.min(row.right, room.right));
      const y = Math.round(Math.max(row.top, room.top)), bottom = Math.round(Math.min(row.bottom, room.bottom));
      const said = [x, y, right, bottom].join();
      if (said === told) return;
      told = said;
      strip.send({ do: "grip", x, y, right, bottom });
    }
    // What is before the row (the sidebar's part, back and forward), the
    // room and the row itself sizing moves or sizes the row.
    const watch = new ResizeObserver(tell);
    for (const id of ["lead", "nav", "list", "tabs"]) {
      const node = document.getElementById(id);
      if (node) watch.observe(node);
    }
  };
})();
