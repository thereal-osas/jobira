import { parseApiDate } from "@/lib/api";

// Helpers for the analytics pages. They only count records the API returned;
// nothing is estimated.

export interface MonthBucket {
  label: string;
  start: Date;
  end: Date;
}

// The last `count` calendar months, oldest first, ending with this month.
export function lastMonths(count: number, now = new Date()): MonthBucket[] {
  return Array.from({ length: count }, (_, index) => {
    const start = new Date(now.getFullYear(), now.getMonth() - (count - 1 - index), 1);
    const end = new Date(start.getFullYear(), start.getMonth() + 1, 1);
    return { label: start.toLocaleDateString("en-GB", { month: "short" }), start, end };
  });
}

export function countByMonth(values: (string | null | undefined)[], months: MonthBucket[]): number[] {
  const counts = months.map(() => 0);
  for (const value of values) {
    const date = parseApiDate(value ?? null);
    if (!date) continue;
    const index = months.findIndex((month) => date >= month.start && date < month.end);
    if (index >= 0) counts[index]++;
  }
  return counts;
}

// Counts per key, busiest first.
export function countBy<T>(items: T[], key: (item: T) => string | null | undefined): { name: string; value: number }[] {
  const counts = new Map<string, number>();
  for (const item of items) {
    const name = key(item);
    if (!name) continue;
    counts.set(name, (counts.get(name) ?? 0) + 1);
  }
  return [...counts.entries()].map(([name, value]) => ({ name, value })).sort((a, b) => b.value - a.value || a.name.localeCompare(b.name));
}

// Keeps the top `limit` entries and sums the rest as "Other".
export function topWithOther(items: { name: string; value: number }[], limit: number) {
  if (items.length <= limit) return items;
  const rest = items.slice(limit).reduce((sum, item) => sum + item.value, 0);
  return [...items.slice(0, limit), { name: "Other", value: rest }];
}

// How many dates fall in the last `days` days, and in the `days` before that.
export function inWindows(values: (string | null | undefined)[], days: number, now = new Date()) {
  const ms = days * 24 * 60 * 60 * 1000;
  let current = 0;
  let previous = 0;
  for (const value of values) {
    const date = parseApiDate(value ?? null);
    if (!date) continue;
    const age = now.getTime() - date.getTime();
    if (age < 0) continue;
    if (age <= ms) current++;
    else if (age <= 2 * ms) previous++;
  }
  return { current, previous };
}

export function percent(part: number, whole: number) {
  return whole > 0 ? Math.round((part / whole) * 100) : 0;
}

// Chart series colours in the Jobira palette, busiest first.
export const chartColours = ["var(--brand-leaf)", "var(--brand-blue)", "var(--violet)", "var(--warning)", "var(--muted-foreground)"];

// A smooth line through the points. Control points sit halfway between
// neighbours at each end's height, so the curve never dips below zero.
export function smoothPath(points: [number, number][]) {
  return points.reduce((path, [x, y], index) => {
    if (index === 0) return `M${x},${y}`;
    const [px, py] = points[index - 1];
    const mid = (px + x) / 2;
    return `${path} C${mid},${py} ${mid},${y} ${x},${y}`;
  }, "");
}

// "Good morning" etc. in the visitor's own time, like the theme.
export function greeting(now = new Date()) {
  const hour = now.getHours();
  if (hour < 12) return "Good morning";
  if (hour < 18) return "Good afternoon";
  return "Good evening";
}

export function firstName(fullName: string | undefined) {
  return fullName?.trim().split(/\s+/)[0] ?? "";
}

// "+3 vs previous 3 months". Returns null when there's nothing to compare
// with, so tiles never show a made-up change.
export function changeNote(current: number, previous: number, period: string): string | null {
  if (current === 0 && previous === 0) return null;
  const diff = current - previous;
  if (diff === 0) return `Same as ${period}`;
  return `${diff > 0 ? "+" : ""}${diff} vs ${period}`;
}
