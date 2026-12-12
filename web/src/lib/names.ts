import { has, t, type Key } from './i18n';
import type { Status } from './types';

// Translated names of server-defined templates and starter areas (area.<key>, template.<key>).
export function nameOf(prefix: 'area' | 'template', key: string): string {
  const k = `${prefix}.${key}`;
  return has(k) ? t(k as Key) : key.replace(/_/g, ' ');
}

export const STATUS: Record<Status, Key> = {
  overdue: 'home.overdue', today: 'status.today', thisWeek: 'home.thisWeek', later: 'home.later',
  none: 'status.none', paused: 'status.paused', archived: 'home.archived',
};
export type Unit = 'day' | 'week' | 'month' | 'year';
export type Interval = { every: number; unit: Unit };
export const UNIT: Record<Unit, Key> = { day: 'unit.day', week: 'unit.week', month: 'unit.month', year: 'unit.year' };

/** The API has no years: 24 months is shown as 2 years (and saved as months again by the editor). */
export const inYears = (i: Interval): Interval => (i.unit === 'month' && i.every % 12 === 0 ? { every: i.every / 12, unit: 'year' } : i);

// The wording of the common intervals; the rest reads "Every 5 days".
const PRESET: Record<string, Key> = {
  '1day': 'repeat.daily', '1week': 'repeat.weekly', '2week': 'repeat.2weeks', '1month': 'repeat.monthly',
  '3month': 'repeat.3months', '6month': 'repeat.6months', '1year': 'repeat.yearly',
};
/** "Every week", "Every 3 months", "Every 2 years" (texts from the chores area). */
export function everyText(i: Interval): string {
  const { every, unit } = inYears(i);
  const p = PRESET[`${every}${unit}`];
  return p ? t(p) : t('repeat.every', { count: every, unit: t(UNIT[unit], { count: every }) });
}
