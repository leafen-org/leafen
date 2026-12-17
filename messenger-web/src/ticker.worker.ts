// A clock for a recording: it ticks at the pace it is asked for, and goes
// on while the page is out of sight.
self.onmessage = (event: MessageEvent<number>) => {
  setInterval(() => self.postMessage(0), event.data);
};
