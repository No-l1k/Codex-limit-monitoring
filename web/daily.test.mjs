import test from "node:test";
import assert from "node:assert/strict";
import { DAY, midnight, pace, forecast, dailyUsage } from "./daily.ts";
const start = Date.parse("2026-12-16T00:00:00+03:00");
const end = start + 7 * DAY;
const use = (hours, Cost, Device = 1) => ({
  At: start + (hours * DAY) / 24,
  Cost,
  Device,
});

test("live pace counts partial days and idle time", () => {
  assert.equal(pace(6, 19, start, start + DAY, end).average, 6);
  assert.equal(pace(7, 18, start, start + 2 * DAY, end).average, 3.5);
  assert.equal(pace(7, 18, start, start + 2.5 * DAY, end).average, 2.8);
  assert.equal(pace(7, 18, start, start + 2 * DAY, end).allowed, 3.6);
  assert.equal(pace(0, 25, start, start, end).average, null);
  assert.equal(pace(28, -3, start, start + DAY, end).allowed, 0);
  assert.equal(pace(28, -3, start, end, end).allowed, null);
});
test("MSK midnight, idle days, late events and four separate budgets", () => {
  assert.equal(midnight(start - 1), start - DAY);
  const { days, totals } = dailyUsage(
    [
      use(24, 1),
      use(0, 6),
      use(25, 2, 2),
      use(26, 3, 3),
      use(27, 4, 4),
      use(-1, 15),
    ],
    start,
    start + 2 * DAY,
    end,
  );
  assert.deepEqual(totals, [16, 7, 2, 3, 4]);
  assert.deepEqual(
    days.map((d) => d.spent[0]),
    [6, 10, 0],
  );
  assert.equal(days[0].target[1], 25 / 7);
  assert.equal(days[1].target[1], 19 / 6);
  assert.equal(days[2].target[1], 18 / 5);
  assert.equal(days[2].target[0], 84 / 5);
});
test("partial first and last days and no borrowing after overspend", () => {
  const { days } = dailyUsage(
    [use(12, 5), use(16, 26, 2)],
    start + DAY / 2,
    start + DAY,
    start + 1.5 * DAY,
  );
  assert.equal(days[0].target[1], 12.5);
  assert.equal(days[1].target[1], 20);
  assert.equal(days[1].target[2], 0);
});
test("forecast distinguishes exact runway, early exhaustion and missing readings", () => {
  assert.equal(forecast(4, 8, start, end).exhausted, start + 2 * DAY);
  assert.equal(forecast(1, 7, start, end).exhausted, null);
  assert.equal(forecast(0, 7, start, end).left, 7);
  assert.equal(forecast(null, 7, start, end), null);
  assert.equal(forecast(4, 8, end, end), null);
});
