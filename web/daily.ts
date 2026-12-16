export const DAY = 86400000;
const offset = 3 * 3600000;
export const midnight = (at: number) =>
  Math.floor((at + offset) / DAY) * DAY - offset;

export function pace(
  spent: number,
  remaining: number,
  start: number,
  now: number,
  end: number,
) {
  const average = now > start ? (spent * DAY) / (now - start) : null;
  const allowed =
    end > now ? (Math.max(0, remaining) * DAY) / (end - now) : null;
  return { average, allowed };
}

export function forecast(
  average: number | null,
  remaining: number,
  now: number,
  end: number,
) {
  if (average === null || average < 0 || end <= now) return null;
  const left = remaining - (average * (end - now)) / DAY;
  const exhausted =
    remaining <= 0
      ? now
      : left < 0 && average > 0
        ? now + (remaining * DAY) / average
        : null;
  return { left, exhausted };
}

type Usage = { Device: number; At: number; Cost: number };
type Bucket = { day: number; spent: number[]; target: number[] };

// Index 0 is the combined estimate. Indices 1–4 match server device IDs.
export function dailyUsage(
  rows: Usage[],
  start: number,
  now: number,
  end: number,
) {
  const days: Bucket[] = [];
  const first = midnight(start);
  for (let day = first; day <= midnight(now); day += DAY) {
    days.push({ day, spent: Array(5).fill(0), target: [] });
  }
  for (const row of rows) {
    if (row.At < start || row.At > now) continue;
    const bucket = days[(midnight(row.At) - first) / DAY];
    bucket.spent[row.Device] += row.Cost;
    bucket.spent[0] += row.Cost;
  }
  const totals = [0, 0, 0, 0, 0];
  for (const bucket of days) {
    const from = Math.max(start, bucket.day);
    const until = Math.min(end, bucket.day + DAY);
    // Freeze the day's budget at opening, prorating both partial days.
    bucket.target = totals.map((used, id) =>
      end > from
        ? (Math.max(0, (id ? 25 : 100) - used) * (until - from)) / (end - from)
        : 0,
    );
    bucket.spent.forEach((value, id) => (totals[id] += value));
  }
  return { days, totals };
}
