import { fmt } from './dates';
import { t, type Key } from './i18n';
import { DAYS, fromRRule, representable, type Rule } from './rule';

export * from './rule';

const dayName = (code: string, style: 'long' | 'short' = 'long') =>
  fmt(`2024-01-0${DAYS.indexOf(code) + 1}`, { weekday: style }); // 2024-01-01 is a Monday
export const monthName = (m: number) => fmt(`2024-${String(m).padStart(2, '0')}-01`, { month: 'long' });
const list = (xs: string[]) => new Intl.ListFormat(undefined, { type: 'conjunction' }).format(xs);
const NTH: Record<number, Key> = {
  1: 'rule.nth.1', 2: 'rule.nth.2', 3: 'rule.nth.3', 4: 'rule.nth.4', 5: 'rule.nth.5', [-1]: 'rule.nth.last',
};
export const nthKey = (n: number): Key => NTH[n] ?? 'rule.nth.last';

/** Human-readable summary of a rule, e.g. "Every month, on the first Saturday". */
export function describe(r: Rule): string {
  const years = r.freq === 'MONTHLY' && r.interval % 12 === 0; // "every 24 months" reads better as years
  const base = t(r.freq === 'WEEKLY' ? 'rule.week' : r.freq === 'MONTHLY' && !years ? 'rule.month' : 'rule.year', { count: years ? r.interval / 12 : r.interval });
  const bits: string[] = [];
  if (r.freq === 'WEEKLY' && r.weekdays.length) bits.push(t('rule.onDays', { days: list(DAYS.filter((d) => r.weekdays.includes(d)).map((d) => dayName(d))) }));
  if (r.freq === 'YEARLY' && r.months.length) bits.push(t('rule.inMonths', { months: list([...r.months].sort((a, b) => a - b).map(monthName)) }));
  if (r.freq !== 'WEEKLY' && (r.freq === 'MONTHLY' || r.months.length)) {
    if (r.mode === 'nth') bits.push(t('rule.onNth', { nth: t(nthKey(r.nth)), day: dayName(r.weekday) }));
    else if (r.mode === 'day') bits.push(r.day === -1 ? t('rule.lastDay') : t('rule.onDay', { day: r.day }));
  }
  return bits.length ? t('rule.preview', { base, detail: bits.join(', ') }) : base;
}

/** Summary of a stored rule: described when the builder understands it, else shown as it is. */
export const describeRRule = (s: string): string => (representable(s) ? describe(fromRRule(s)) : t('rule.customRaw', { rule: s }));
