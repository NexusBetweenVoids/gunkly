// SHA-256 (FIPS 180-4) for the sign-up proof of work. The browser's own
// crypto.subtle is missing on plain http pages, where Gunkly must work too, and
// is slower for many tiny messages. Checked by scripts/sha256-check.mjs.

const primes: number[] = [];
for (let n = 2; primes.length < 64; n++) if (primes.every((p) => n % p)) primes.push(n);
/** The first 32 bits of the fractional part of x. */
const frac = (x: number): number => ((x % 1) * 2 ** 32) | 0;
const H = primes.slice(0, 8).map((p) => frac(Math.sqrt(p)));
const K = Int32Array.from(primes, (p) => frac(Math.cbrt(p)));
const W = new Int32Array(64);
const rot = (x: number, n: number): number => (x >>> n) | (x << (32 - n));

/** The digest as eight unsigned 32-bit words. */
export function sha256(msg: Uint8Array): number[] {
  const blocks = (msg.length + 72) >> 6; // the message, a 0x80 byte and its length in 8 bytes
  const data = new DataView(new ArrayBuffer(blocks * 64));
  new Uint8Array(data.buffer).set(msg);
  data.setUint8(msg.length, 0x80);
  data.setUint32(blocks * 64 - 4, msg.length * 8); // below 512 MB: the high word stays 0
  const out = [...H];
  for (let at = 0; at < blocks * 64; at += 64) {
    for (let i = 0; i < 16; i++) W[i] = data.getInt32(at + 4 * i);
    for (let i = 16; i < 64; i++) {
      const [x, y] = [W[i - 15], W[i - 2]];
      W[i] = W[i - 16] + (rot(x, 7) ^ rot(x, 18) ^ (x >>> 3)) + W[i - 7] + (rot(y, 17) ^ rot(y, 19) ^ (y >>> 10));
    }
    let [a, b, c, d, e, f, g, h] = out;
    for (let i = 0; i < 64; i++) {
      const t1 = (h + (rot(e, 6) ^ rot(e, 11) ^ rot(e, 25)) + ((e & f) ^ (~e & g)) + K[i] + W[i]) | 0;
      const t2 = ((rot(a, 2) ^ rot(a, 13) ^ rot(a, 22)) + ((a & b) ^ (a & c) ^ (b & c))) | 0;
      [h, g, f, e, d, c, b, a] = [g, f, e, (d + t1) | 0, c, b, a, (t1 + t2) | 0];
    }
    [a, b, c, d, e, f, g, h].forEach((v, i) => (out[i] = (out[i] + v) | 0));
  }
  return out.map((v) => v >>> 0);
}
