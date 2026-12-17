// The huddle's sound as it is heard and taken: "huddle-voice" plays one
// person's — it begins once a little is kept, keeps as much as their line's
// unevenness needs, and lets go of what makes it late — and "huddle-mic"
// hands on what the microphone takes, twenty milliseconds at a time.
class Voice extends AudioWorkletProcessor {
  constructor() {
    super();
    this.kept = [];
    this.waiting = 0;
    this.at = 0;
    this.on = false;
    // How much is kept before it begins: 50 ms, more after each gap.
    this.aim = 2400;
    this.calm = 0;
    this.quiet = 0;
    this.port.onmessage = ({ data }) => {
      this.kept.push(data);
      this.waiting += data.length;
      this.quiet = 0;
    };
  }

  process(_, [[out]]) {
    // What is kept waits for more only so long: the end of a sentence is said.
    this.quiet += out.length;
    if (!this.on && (this.waiting >= this.aim || (this.waiting > 0 && this.quiet > this.aim * 2))) this.on = true;
    if (!this.on) return true;
    for (let i = 0; i < out.length; i++) {
      if (this.kept.length === 0) {
        this.on = false;
        // A gap while words were still coming: more is kept from here on.
        if (this.quiet < 9600) this.aim = Math.min(24000, this.aim + 1920);
        this.calm = 0;
        break;
      }
      out[i] = this.kept[0][this.at++];
      this.waiting--;
      if (this.at >= this.kept[0].length) {
        this.kept.shift();
        this.at = 0;
      }
    }
    this.calm += out.length;
    if (this.calm > 480000) {
      this.aim = Math.max(2400, this.aim - 960);
      this.calm = 0;
    }
    while (this.waiting > this.aim * 2 + 4800 && this.kept.length > 1) {
      const gone = this.kept.shift();
      this.waiting -= gone.length - this.at;
      this.at = 0;
    }
    return true;
  }
}
registerProcessor("huddle-voice", Voice);

const PIECE = 960;
class Mic extends AudioWorkletProcessor {
  constructor() {
    super();
    this.piece = new Float32Array(PIECE);
    this.at = 0;
  }

  process([input]) {
    const channels = input.length;
    if (channels === 0) return true;
    for (let i = 0; i < input[0].length; i++) {
      let sum = 0;
      for (const channel of input) sum += channel[i];
      this.piece[this.at++] = sum / channels;
      if (this.at === PIECE) {
        const full = this.piece;
        this.piece = new Float32Array(PIECE);
        this.at = 0;
        this.port.postMessage(full, [full.buffer]);
      }
    }
    return true;
  }
}
registerProcessor("huddle-mic", Mic);
