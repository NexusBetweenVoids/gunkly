// Repeat rules without texts: reading, writing and working out dates. Plain functions (no Svelte, no
// translations), so scripts/rule-check.mjs can run them under Node.
// Builder state for the supported RRULE subset (see internal/schedule).
export type Rule = {
  freq: 'WEEKLY' | 'MONTHLY' | 'YEARLY';
  interval: number;
  weekdays: string[]; // WEEKLY: MO..SU
  months: number[]; // YEARLY: 1..12
  mode: 'none' | 'day' | 'nth'; // MONTHLY/YEARLY refinement
  day: number; // 1..31 or -1 (last day)
  nth: number; // 1..5 or -1 (last)
  weekday: string;
};
export const DAYS = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'];
export const newRule = (): Rule => ({
  freq: 'MONTHLY', interval: 1, weekdays: ['MO'], months: [], mode: 'day', day: 1, nth: 1, weekday: 'SA',
});

export function toRRule(r: Rule): string {
  const p = [`FREQ=${r.freq}`];
  if (r.interval > 1) p.push(`INTERVAL=${r.interval}`);
  if (r.freq === 'YEARLY' && r.months.length) p.push(`BYMONTH=${[...r.months].sort((a, b) => a - b).join(',')}`);
  if (r.freq === 'MONTHLY' && r.mode === 'day') p.push(`BYMONTHDAY=${r.day}`);
  if (r.freq === 'YEARLY' && r.mode === 'day' && r.months.length) p.push(`BYMONTHDAY=${r.day}`);
  if (r.freq === 'WEEKLY' && r.weekdays.length) p.push(`BYDAY=${DAYS.filter((d) => r.weekdays.includes(d)).join(',')}`);
  if (r.freq !== 'WEEKLY' && r.mode === 'nth' && (r.freq === 'MONTHLY' || r.months.length)) p.push(`BYDAY=${r.nth}${r.weekday}`);
  return p.join(';');
}

export function fromRRule(s: string): Rule {
  const r = { ...newRule(), mode: 'none' as Rule['mode'] };
  for (const part of s.split(';')) {
    const [k, v = ''] = part.split('=');
    if (k === 'FREQ' && ['WEEKLY', 'MONTHLY', 'YEARLY'].includes(v)) r.freq = v as Rule['freq'];
    else if (k === 'INTERVAL') r.interval = Number(v) || 1;
    else if (k === 'BYMONTH') r.months = v.split(',').map(Number);
    else if (k === 'BYMONTHDAY') [r.mode, r.day] = ['day', Number(v.split(',')[0])];
    else if (k === 'BYDAY') {
      const first = v.split(',')[0].match(/^(-?\d)?([A-Z]{2})$/);
      if (r.freq === 'WEEKLY') r.weekdays = v.split(',');
      else if (first?.[1]) [r.mode, r.nth, r.weekday] = ['nth', Number(first[1]), first[2]];
    }
  }
  return r;
}

/** Whether the rule builder shows this rule exactly (rules set through the API may use more of RRULE,
 *  for example BYSETPOS or several days of the month). */
export const representable = (s: string): boolean => norm(toRRule(fromRRule(s))) === norm(s);

// The same rule written differently compares equal: INTERVAL=1 is the default, and neither the order
// of the parts nor of a part's values matters.
const norm = (s: string): string =>
  s
    .split(';')
    .filter((p) => p && p !== 'INTERVAL=1')
    .map((p) => {
      const [k, v = ''] = p.split('=');
      return `${k}=${v.split(',').sort().join(',')}`;
    })
    .sort()
    .join(';');

// Dates. These mirror internal/schedule (Interval.Next and RRule.Next), so what the editor announces is
// what the server does; internal/schedule/testdata/next.json holds the cases both are tested against.
const MS = 864e5;
const at = (s: string): Date => new Date(`${s}T00:00:00Z`);
const str = (d: Date): string => d.toISOString().slice(0, 10);
const dayNo = (s: string): number => at(s).getTime() / MS; // 1970-01-01 = 0
const fromNo = (n: number): string => str(new Date(n * MS));
const monthNo = (s: string): number => Number(s.slice(0, 4)) * 12 + Number(s.slice(5, 7)) - 1;
const mod = (a: number, b: number): number => ((a % b) + b) % b;
/** The number of days of month m (counted from year 0). */
const daysIn = (m: number): number => new Date(Date.UTC(Math.floor(m / 12), mod(m, 12) + 1, 0)).getUTCDate();
const inMonth = (m: number, day: number): string => str(new Date(Date.UTC(Math.floor(m / 12), mod(m, 12), day)));

/** The first date after `after` of "every N days/weeks/months" from start. anchorDay: the day of the
 *  month meant (the 31st stays the 31st after a short month); default start's. */
export function nextInterval(every: number, unit: 'day' | 'week' | 'month', start: string, after: string, anchorDay = Number(start.slice(8))): string {
  if (after < start) return start;
  if (unit !== 'month') {
    const step = unit === 'week' ? every * 7 : every;
    return fromNo(dayNo(start) + (Math.floor((dayNo(after) - dayNo(start)) / step) + 1) * step);
  }
  const s = monthNo(start);
  for (let k = Math.max(1, Math.floor((monthNo(after) - s) / every)); ; k++) {
    const m = s + k * every;
    const d = inMonth(m, Math.min(anchorDay, daysIn(m)));
    if (d > after) return d;
  }
}

// The dates of a rule in month m, in order.
function datesIn(r: Rule, m: number, startDay: number): string[] {
  const dim = daysIn(m);
  let day: number;
  if (r.mode === 'nth') {
    const first = mod(DAYS.indexOf(r.weekday) - (at(inMonth(m, 1)).getUTCDay() + 6), 7) + 1; // the month's first such weekday
    day = r.nth === -1 ? first + Math.floor((dim - first) / 7) * 7 : first + (r.nth - 1) * 7;
  } else day = r.mode === 'none' ? startDay : r.day === -1 ? dim : r.day;
  return day >= 1 && day <= dim ? [inMonth(m, day)] : [];
}

/** The first date after `after` (and not before start) of a rule whose series starts at start; '' if there is none. */
export function nextDate(r: Rule, start: string, after: string): string {
  const next = fromNo(dayNo(after) + 1);
  const lower = next < start ? start : next;
  const startDay = Number(start.slice(8));
  // Periods are weeks from Monday, months or years; INTERVAL counts from start's.
  const period = (s: string): number => (r.freq === 'WEEKLY' ? Math.floor((dayNo(s) - 4) / 7) : r.freq === 'MONTHLY' ? monthNo(s) : Number(s.slice(0, 4)));
  let p = period(lower);
  p += mod(period(start) - p, r.interval);
  for (let i = 0; i < 500; i++, p += r.interval) {
    let ds: string[];
    if (r.freq === 'WEEKLY') {
      const days = r.weekdays.length ? r.weekdays : [DAYS[(at(start).getUTCDay() + 6) % 7]];
      ds = DAYS.flatMap((d, k) => (days.includes(d) ? [fromNo(p * 7 + 4 + k)] : []));
    } else if (r.freq === 'MONTHLY') ds = datesIn(r, p, startDay);
    else {
      const months = r.months.length ? [...r.months].sort((a, b) => a - b) : [Number(start.slice(5, 7))];
      ds = months.flatMap((m) => datesIn(r.months.length ? r : { ...r, mode: 'none' }, p * 12 + m - 1, startDay));
    }
    const hit = ds.find((d) => d >= lower);
    if (hit) return hit;
  }
  return '';
}
