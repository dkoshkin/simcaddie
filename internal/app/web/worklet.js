// Copies the first microphone channel into blocks and hands them to the page.
class Capture extends AudioWorkletProcessor {
  block = new Float32Array(2048);
  at = 0;
  process([input]) {
    const x = input[0];
    for (let i = 0; x && i < x.length; i++) {
      this.block[this.at++] = x[i];
      if (this.at === this.block.length) {
        this.port.postMessage(this.block, [this.block.buffer]);
        this.block = new Float32Array(2048);
        this.at = 0;
      }
    }
    return true;
  }
}
registerProcessor('capture', Capture);
