// src/lib/sha256.ts against Node's SHA-256, for every length around the block
// boundaries. Runs under plain Node (type stripping).
import { createHash } from 'node:crypto';
import { sha256 } from '../src/lib/sha256.ts';

for (let n = 0; n <= 300; n++) {
  const msg = Uint8Array.from({ length: n }, (_, i) => (i * 131 + n) & 255);
  const got = sha256(msg).map((w) => w.toString(16).padStart(8, '0')).join('');
  const want = createHash('sha256').update(msg).digest('hex');
  if (got !== want) {
    console.error(`sha256-check: ${n} bytes: got ${got}, want ${want}`);
    process.exit(1);
  }
}
console.log('sha256-check: 301 lengths ok');
