// The dates the chore editor announces (src/lib/rule.ts) against the cases the server's schedule package
// is tested with (internal/schedule/testdata/next.json). Runs under plain Node (type stripping).
import { readFileSync } from 'node:fs';
import { fromRRule, nextDate, nextInterval, representable } from '../src/lib/rule.ts';

const file = process.argv[2] ?? new URL('../../internal/schedule/testdata/next.json', import.meta.url);
const cases = JSON.parse(readFileSync(file, 'utf8'));
let bad = 0;
for (const { rule, start, after, next } of cases) {
  const iv = /^every (\d+) (day|week|month)$/.exec(rule);
  // Weekly without weekdays is what the builder holds with every box unticked: start's weekday.
  const r = iv ? null : /^FREQ=WEEKLY(;INTERVAL=\d+)?$/.test(rule) ? { ...fromRRule(rule), weekdays: [] } : representable(rule) ? fromRRule(rule) : null;
  const got = iv ? nextInterval(Number(iv[1]), iv[2], start, after) : r ? nextDate(r, start, after) : 'not representable';
  if (got !== next) {
    console.error(`rule-check: ${rule} from ${start} after ${after}: got ${got || 'none'}, want ${next || 'none'}`);
    bad++;
  }
}
if (bad) process.exit(1);
console.log(`rule-check: ${cases.length} dates ok`);
