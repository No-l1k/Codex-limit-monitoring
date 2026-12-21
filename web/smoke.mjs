import { chromium } from "playwright";
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { once } from "node:events";
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
const dir = mkdtempSync(join(tmpdir(), "limit-smoke-"));
const exe = resolve("../bin/limit.exe");
const origin = "http://127.0.0.1:18762";
const env = {
  ...process.env,
  ORIGIN: origin,
  LISTEN: "127.0.0.1:18762",
  DB: join(dir, "test.db"),
};
const owner = execFileSync(exe, ["owner"], { env, encoding: "utf8" }).trim();
const server = spawn(exe, [], { env, windowsHide: true });
let browser;
try {
  browser = await chromium.launch({ channel: "chrome", headless: true });
  const page = await browser.newPage({
    viewport: { width: 1300, height: 1024 },
  });
  page.setDefaultTimeout(4000);
  page.on("pageerror", (e) => console.error(e.message));
  await page.goto(owner);
  await page.getByText("Недельный лимит", { exact: false }).first().waitFor();
  const api = async (op, data = {}) =>
    page.evaluate(
      async ([op, data]) => {
        const response = await fetch("/api/v1/" + op, {
          method: "POST",
          headers: { "X-Limit": "1", "Content-Type": "application/json" },
          body: JSON.stringify(data),
        });
        if (!response.ok) throw Error(op + response.status);
        return response.json();
      },
      [op, data],
    );
  await page.getByText("Настройки").click();
  await page.getByText("Ссылка для установки").first().click();
  const url = await page.locator(".share code").innerText();
  const guest = await browser.newPage();
  await guest.goto(url);
  const ready = guest.waitForEvent("download", { timeout: 8000 });
  await guest.getByText("Скачать для Windows").click();
  const setup = readFileSync(await (await ready).path());
  const base = readFileSync(resolve("../bin/limit-agent.exe"));
  const update = page.waitForEvent("download", { timeout: 8000 });
  await page.getByText("Скачать обновление агента для Windows").click();
  assert.equal((await update).suggestedFilename(), "LimitMonitor-Update.exe");
  assert.ok(base.equals(readFileSync(await (await update).path())));
  assert.ok(base.equals(setup.subarray(0, base.length)));
  assert.equal(setup.subarray(-12).toString(), "LimitSetupV1");
  const config = JSON.parse(setup.subarray(base.length, -16).toString());
  assert.equal(config.Server, origin);
  assert.equal(config.Code, url.split("#install=")[1]);
  assert.equal(await guest.getByText("Настройки").count(), 0);
  const keys = [(await api("enroll", { Token: config.Code })).Key];
  await guest.reload();
  await guest.getByText("Ссылка недействительна").waitFor({ timeout: 4000 });
  await assert.rejects(api("download", { Token: config.Code }), /401/);
  await guest.close();
  for (let i = 2; i <= 4; i++)
    keys.push(
      (await api("enroll", { Token: await api("code", { Device: i }) })).Key,
    );
  const end = Date.now() + 86400000;
  const send = async (i, used, input, cached = 0, output = 0) =>
    api("send", {
      Token: keys[i],
      Packet: {
        Tag: "a".repeat(64),
        Events: [
          {
            ID: randomUUID(),
            Session: "synthetic-" + i,
            At: Date.now(),
            Project: "Test",
            Model: "gpt-6.3-astra",
            input_tokens: input,
            cached_input_tokens: cached,
            output_tokens: output,
            Reading: { Used: used, End: end },
          },
        ],
      },
    });
  await send(0, 0, 0);
  for (let i = 0; i < 4; i++)
    await send(
      i,
      [27, 39, 47, 51][i],
      [381000000, 168000000, 110000000, 57000000][i],
    );
  await page.reload();
  await page.getByText(/Сверх бюджета/).waitFor();
  await page.screenshot({ path: "../bin/dashboard.png", fullPage: true });
  const fixture = await api("view");
  const day = 86400000;
  const start = Date.parse("2026-12-16T00:00:00+03:00");
  const reading = (time, Used) => ({
    At: start + time * day,
    Used,
    End: start + 7 * day,
  });
  fixture.Start = start;
  fixture.Now = start + 2 * day;
  fixture.PeriodFirst = reading(0, 0);
  fixture.BeforeToday = reading(1.9, 22);
  fixture.Last = reading(2, 23);
  fixture.Rows = [6, 4, 1, 1, 1, 6, 2, 1, 0, 1, 0, 0].map((Cost, i) => ({
    ...fixture.Rows[1],
    Device: (i % 4) + 1,
    At: start + Math.floor(i / 4) * day,
    Cost,
  }));
  const demo = await browser.newPage();
  await demo.clock.install();
  await demo.route("**/api/v1/view", (route) =>
    route.fulfill({ json: fixture }),
  );
  await demo.goto(origin);
  const firstDevice = demo.locator(".daily-row").first();
  await firstDevice.getByText(/3,5%\/сут/).waitFor({ timeout: 4000 });
  assert.match(await firstDevice.innerText(), /3,6%\/сут/);
  assert.match(
    await demo.locator(".daily-row").nth(1).innerText(),
    /Бюджет примерно до/,
  );
  assert.match(
    await demo.locator(".account-pace").innerText(),
    /Сегодня 1 п. п./,
  );
  await demo.getByText("Динамика расхода").click();
  const bars = demo.locator(".bars button");
  assert.equal(await bars.count(), 3);
  await bars.first().hover();
  assert.match(await demo.locator(".day-info").innerText(), /12%/);
  await demo.screenshot({ path: "../bin/daily.png", fullPage: true });
  await demo.getByLabel("Компьютер на графике").selectOption("1");
  await bars.nth(1).click();
  assert.match(await demo.locator(".day-info").innerText(), /17 дек.*1%/);
  fixture.Now += day / 2;
  await demo.clock.fastForward(61000);
  await firstDevice.getByText(/2,8%\/сут/).waitFor({ timeout: 3000 });
  fixture.Rows[0].Gap = true;
  await demo.getByTitle("Обновить", { exact: true }).click({ timeout: 2000 });
  await demo.getByText(/Для прогноза нужны/).waitFor({ timeout: 3000 });
  assert.equal(await demo.getByText(/Бюджет примерно до/).count(), 0);
  await demo.setViewportSize({ width: 390, height: 850 });
  assert.ok(
    await demo.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  );
  await demo.close();
  await page.getByText("Подробная статистика").click();
  await page.getByText("Итого").waitFor();
  const grouping = page.getByLabel("Группировка");
  const names = page.locator("tbody td:first-child");
  await grouping.selectOption("Чат");
  assert.equal(await names.count(), 4);
  assert.match(await names.first().innerText(), /synthetic-0/);
  await page.getByRole("button", { name: "Токены", exact: true }).click();
  assert.match(await names.first().innerText(), /synthetic-3/);
  await grouping.selectOption("ПК");
  assert.equal(await names.first().innerText(), "Компьютер 1");
  await page.getByRole("button", { name: "Расход", exact: true }).click();
  assert.equal(await names.first().innerText(), "Компьютер 4");
  await page.locator(".stats select").first().selectOption("2");
  assert.equal(await names.count(), 1);
  assert.equal(
    (await page.locator("tfoot td").nth(5).innerText()).replace(/\s/g, ""),
    "168000000",
  );
  await page.getByText("Настройки").click();
  await page.getByText("Модели", { exact: true }).click();
  await page.getByText("Добавить").click();
  await page.locator("[name=name]").fill("extra");
  await page.locator("[name=i]").fill("100");
  await page.locator("[name=p]").fill("1");
  await page.getByText("Пересчитать текущий период").click();
  await page.getByText("extra", { exact: true }).waitFor();
  const view = await api("link");
  const visitor = await browser.newPage();
  await visitor.goto(view);
  await visitor.getByText(/Сверх бюджета/).waitFor({ timeout: 4000 });
  assert.equal(await visitor.getByText("Настройки").count(), 0);
  const forbidden = () =>
    visitor.evaluate(
      async () =>
        (
          await fetch("/api/v1/model", {
            method: "POST",
            headers: { "X-Limit": "1" },
            body: "{}",
          })
        ).status,
    );
  assert.equal(await forbidden(), 401);
  await api("unlink", { Link: (await api("view")).Links[0] });
  await visitor.reload();
  await visitor.getByText("Доступ по ссылке").waitFor({ timeout: 4000 });
  await send(0, 2, 10000, 8000);
  await send(1, 3, 20000, 0, 12);
  await page.reload();
  await page.getByText("Возможен досрочный сброс").waitFor();
  page.once("dialog", (d) => d.accept());
  await page.getByText("Подтвердить сброс").click();
  await page.getByText("Возможен досрочный сброс").waitFor({ state: "hidden" });
  const v = await api("view");
  assert.equal(v.Rows.length, 2);
  assert.equal(v.First.Used, 2);
  await send(2, 1, 1000);
  await api("reset", { Action: "ignore", Period: v.ID });
  const corrected = await api("view");
  assert.equal(corrected.Pending, null);
  assert.equal(corrected.First.Used, 1);
  assert.equal(corrected.PeriodFirst.Used, 2);
  assert.equal(corrected.Rows.length, 3);
  await api("model", {
    Name: "gpt-6.3-astra",
    Model: { input_tokens: 10000, Percent: 25, Source: "test" },
  });
  await page.reload();
  await page.locator(".device").first().waitFor();
  assert.equal(await page.locator(".device.over").count(), 1);
  assert.match(
    await page.locator(".device").first().innerText(),
    /Осталось 0 п. п./,
  );
  await send(3, 4, 5000, 2000, 8);
  await page.reload();
  const summary = page.locator(".totals h3");
  await summary.first().waitFor();
  assert.deepEqual(await summary.allTextContents(), [
    "90,05%",
    "2 п. п.",
    "-88,05 п. п.",
  ]);
  await page.getByText("Подробная статистика").click();
  await grouping.selectOption("Чат");
  assert.equal(
    (await page.locator("tfoot td").nth(5).innerText()).replace(/\s/g, ""),
    "36020",
  );
  await page.locator(".stats").screenshot({ path: "../bin/statistics.png" });
  await page.getByText("Настройки").click();
  await page.getByText("Модели", { exact: true }).click();
  await page.getByText("Проверить замер").click();
  for (const [field, expected] of Object.entries({
    i: 36000,
    c: 10000,
    o: 20,
    p: 2,
  }))
    assert.equal(
      await page.locator(`[name=${field}]`).inputValue(),
      String(expected),
    );
  await page.getByText("Пересчитать текущий период").click();
  await page.getByText(/Pro · весь период/).waitFor();
  const calibrated = await api("view");
  assert.ok(
    Math.abs(calibrated.Rows.reduce((s, r) => s + r.Cost, 0) - 2) < 1e-9,
  );
  assert.equal(calibrated.First.Used, 1);
  await api("reset", {
    Action: "manual",
    Period: calibrated.ID,
    At: calibrated.Now,
  });
  await page.reload();
  await page.getByText("Настройки").click();
  await page.getByText("Период", { exact: true }).click();
  await page.locator("select[name=device]").selectOption("0");
  await page.getByText("Запросить восстановление").click();
  await page.getByText("Восстановить события").waitFor({ timeout: 5000 });
  await page.getByText("Отменить запрос").click({ timeout: 5000 });
  await page.getByText("Запросить восстановление").waitFor({ timeout: 5000 });
  await page.locator("select[name=device]").selectOption("1");
  await page.getByText("Запросить восстановление").click();
  await page.getByText("Проверить ответ").waitFor({ timeout: 5000 });
  const stage = await api("send", {
    Token: keys[0],
    Packet: { Tag: "a".repeat(64) },
  });
  await api("recover", {
    Token: keys[0],
    Packet: {
      Tag: "a".repeat(64),
      RecoveryID: stage.Request,
      Unverified: 1,
      Events: [
        {
          ID: "recovered",
          At: stage.Until - 1,
          Model: "gpt-6.3-astra",
          input_tokens: 1000,
          Reading: { Used: 0, End: end },
        },
      ],
    },
  });
  await page.getByText("Проверить ответ").click();
  await page
    .getByText("Включить события с неподтверждённой авторизацией")
    .waitFor({ timeout: 5000 });
  assert.ok(await page.getByText("Восстановить события").isDisabled());
  await assert.rejects(
    api("recovery", {
      Action: "apply",
      Token: stage.Request,
      Period: (await api("view")).ID,
    }),
    /400/,
  );
  await page.getByRole("checkbox", { name: /Включить события/ }).check();
  await page.getByText("Восстановить события").click({ timeout: 5000 });
  await page
    .getByText("Восстановить события")
    .waitFor({ state: "hidden", timeout: 5000 });
  assert.equal((await api("view")).Start, stage.From);
  await api("revoke", { Device: 1 });
  await assert.rejects(send(0, 4, 50), /send401/);
  console.log("Browser smoke OK");
} finally {
  await browser?.close();
  if (server.exitCode === null) {
    const exited = once(server, "exit");
    server.kill();
    await exited;
  }
  rmSync(dir, { recursive: true, force: true });
}
