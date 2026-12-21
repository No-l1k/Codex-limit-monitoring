import { createRoot } from "react-dom/client";
import { useState, useEffect } from "react";
import {
  ChartNoAxesColumn,
  Settings,
  Monitor,
  RefreshCw,
  LogOut,
  ChevronRight,
  ChevronDown,
  ArrowLeft,
  KeyRound,
  Copy,
  Check,
  CalendarClock,
  Plus,
  Download,
} from "lucide-react";
import { Button } from "./button";
import "./style.css";
import { DAY, dailyUsage, pace, forecast, midnight } from "./daily";

type Sample = { Used: number; End: number; At: number };
type Tokens = {
  input_tokens: number;
  cached_input_tokens: number;
  output_tokens: number;
};
type Model = Tokens & { Percent: number; Source: string };
type Row = Tokens & {
  Device: number;
  Cost: number;
  Unknown: boolean;
  Model: string;
  Session: string;
  Project: string;
  Gap: boolean;
  At: number;
};
type Device = {
  CounterVersion: number;
  Removed: number;
  ID: number;
  Connected: boolean;
  Name: string;
  Issue: string;
};
type View = {
  Recovery: {
    Device: number;
    From: number;
    Until: number;
    Expires: number;
    Request: string;
    Ready: boolean;
    Unverified: number;
    Issue: string;
    AvailableFrom: number;
    Count: number;
    Tokens: number;
    Cost: number;
    First: Sample | null;
    Last: Sample | null;
    Uncertain: boolean;
  } | null;
  ID: number;
  Owner: boolean;
  Start: number;
  Last: Sample | null;
  First: Sample | null;
  PeriodFirst: Sample | null;
  BeforeToday: Sample | null;
  Now: number;
  BaseAt: number;
  Pending: { Before: Sample; After: Sample } | null;
  Rows: Row[];
  Devices: Device[];
  Models: Record<string, Model>;
  Links: number[];
};
type Mutate = (op: string, data?: object) => Promise<string | undefined>;
const n = (x: number) =>
  x.toLocaleString("ru-RU", {
    maximumFractionDigits: Math.abs(x) < 0.01 ? 5 : 2,
  });
const pct = (x: number) => n(x) + "%";
const when = (t: number) =>
  new Date(t).toLocaleString("ru-RU", {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    timeZone: "Europe/Moscow",
  });
const msk = (t: number) => new Date(t + 10800000).toISOString().slice(0, 23);
const sum = (rs: Row[]) =>
  Number(rs.reduce((s, r) => s + r.Cost, 0).toFixed(10));
const colors = ["#9cb9ff", "#bca3f8", "#72cfb7", "#e8b679"];
const total = (rs: Row[]) =>
  rs.reduce(
    (a, r) => ({
      input_tokens: a.input_tokens + r.input_tokens,
      cached_input_tokens: a.cached_input_tokens + r.cached_input_tokens,
      output_tokens: a.output_tokens + r.output_tokens,
    }),
    { input_tokens: 0, cached_input_tokens: 0, output_tokens: 0 },
  );
const known = (r: Row) => r.input_tokens + r.output_tokens > 0;
const uniq = (values: string[]) => Array.from(new Set(values)).sort();
const access = location.hash.slice(1);
const invite = access.startsWith("install=") ? access.slice(8) : "";
if (access && !invite) history.replaceState(null, "", location.pathname);
async function api(action: string, body: object = {}) {
  const response = await fetch("/api/v1/" + action, {
    method: "POST",
    headers: { "X-Limit": "1", "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error((await response.text()).trim());
  if (action === "download") return response.blob();
  return response.json();
}
function Install() {
  const [info, setInfo] = useState<{ Name: string; Expires: number }>();
  const [status, setStatus] = useState(""),
    [expired, setExpired] = useState(false);
  function failed(e: Error) {
    if (e.message === "Нет доступа") setExpired(true);
    else setStatus("Не удалось связаться с сервером. Обновите страницу.");
  }
  useEffect(() => {
    api("invite", { Token: invite }).then(setInfo).catch(failed);
  }, []);
  useEffect(() => {
    if (!info) return;
    const id = setTimeout(
      () => setExpired(true),
      Math.max(0, info.Expires - Date.now()),
    );
    return () => clearTimeout(id);
  }, [info]);
  async function download() {
    setStatus("Загрузка…");
    try {
      const blob = await api("download", { Token: invite });
      const a = document.createElement("a");
      const url = URL.createObjectURL(blob);
      a.href = url;
      a.download = "LimitMonitor-Setup.exe";
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 60000);
      setStatus("Откройте LimitMonitor-Setup.exe из загрузок.");
    } catch (e) {
      failed(e as Error);
    }
  }
  return (
    <>
      <header>
        <nav>
          <b>
            <span className="brand">
              <ChartNoAxesColumn size={18} />
            </span>
            Limit Monitor
          </b>
          <small>Windows 10 / 11 · x64</small>
        </nav>
      </header>
      <main>
        <section className="install-card">
          <Monitor size={32} color="#76d5b9" />
          {expired ? (
            <>
              <h1>Ссылка недействительна</h1>
              <p>
                Она уже использована, заменена или истекла. Попросите владельца
                прислать новую.
              </p>
            </>
          ) : info ? (
            <>
              <small>Подключение компьютера</small>
              <h1>{info.Name}</h1>
              <p>
                Агент передаёт на {location.host} статистику токенов, названия
                проектов и процент недельного лимита. Переписка остаётся на
                компьютере.
              </p>
              <Button
                className="primary w-full"
                disabled={status === "Загрузка…"}
                onClick={download}
              >
                <Download />
                Скачать для Windows
              </Button>
              <p role="status">
                {status ||
                  "Завершите подключение до " + when(info.Expires) + " МСК."}
              </p>
              <ol className="list-decimal pl-5">
                <li>Войдите в нужный аккаунт Pro.</li>
                <li>
                  Запустите установщик, выберите папку и подтвердите
                  подключение.
                </li>
                <li>После запуска агента начните новый чат.</li>
              </ol>
            </>
          ) : (
            <p>{status || "Проверяем приглашение…"}</p>
          )}
        </section>
      </main>
    </>
  );
}
function App() {
  const [v, set] = useState<View>(),
    [err, error] = useState(""),
    [page, show] = useState(""),
    [busy, spin] = useState(false);
  const run: Mutate = async (op, data = {}) => {
    spin(true);
    try {
      const result = await api(op, data);
      if (op === "logout") {
        location.replace("/");
        return;
      }
      set(op === "view" ? result : await api("view"));
      error("");
      return typeof result === "string" ? result : "ok";
    } catch (e) {
      if (e instanceof Error) {
        error(e.message);
        if (e.message === "Нет доступа") set(undefined);
      }
    } finally {
      spin(false);
    }
  };
  useEffect(() => {
    void run(access ? "login" : "view", { Token: access });
  }, []);
  useEffect(() => {
    if (!v) return;
    const id = setInterval(() => run("view"), 60000);
    return () => clearInterval(id);
  }, [v]);
  return (
    <>
      <header>
        <nav>
          <b>
            <span className="brand">
              <ChartNoAxesColumn size={18} />
            </span>
            Limit Monitor
          </b>
          {v && (
            <div className="flex gap-2">
              <Button
                title="Обновить"
                disabled={busy}
                onClick={() => run("view")}
              >
                <RefreshCw className={busy ? "animate-spin" : ""} />
              </Button>
              {v.Owner && (
                <Button onClick={() => show(page ? "" : "Устройства")}>
                  {page ? (
                    <>
                      <ArrowLeft />
                      Обзор
                    </>
                  ) : (
                    <>
                      <Settings />
                      Настройки
                    </>
                  )}
                </Button>
              )}
              <Button title="Выйти" onClick={() => run("logout")}>
                <LogOut />
              </Button>
            </div>
          )}
        </nav>
      </header>
      <main>
        {err && v && <aside role="alert">{err}</aside>}
        {!v ? (
          <section className="login">
            <KeyRound />
            <h2>{busy ? "Подключение…" : "Доступ по ссылке"}</h2>
            <p>
              {err && err !== "Нет доступа"
                ? err
                : "Откройте персональную ссылку, которую выдал владелец панели."}
            </p>
          </section>
        ) : page && v.Owner ? (
          <SettingsPage {...{ v, run, page, show }} />
        ) : (
          <Dashboard {...{ v, run }} />
        )}
      </main>
    </>
  );
}
function Recovery({ v, run }: { v: View; run: Mutate }) {
  const r = v.Recovery;
  const [accepted, setAccepted] = useState("");
  if (v.Pending || v.Start <= v.Now - 14 * DAY) return null;
  return (
    <div className="mt-6">
      <h3>Восстановить после сброса</h3>
      {r ? (
        <aside>
          Источник —{" "}
          {r.Device === 0
            ? "архив VPS, все ПК"
            : v.Devices.find((d) => d.ID === r.Device)?.Name}
          . С {when(r.From)} до {when(r.Until)} МСК.
          <p>
            Запрос действует до {when(r.Expires)} МСК. Текущая статистика
            сохранена.
          </p>
          {r.AvailableFrom > r.From && (
            <p>
              Агент может подтвердить учёт только с {when(r.AvailableFrom)} МСК.
              Более ранние записи недоступны.
            </p>
          )}
          {r.Ready ? (
            <>
              <p>
                {n(r.Count)} событий · {n(r.Tokens)} токенов · оценка{" "}
                {pct(r.Cost)}
              </p>
              {r.First && r.Last && (
                <p>
                  Аккаунт с {when(r.First.At)} по {when(r.Last.At)} МСК ·{" "}
                  {pct(r.First.Used)} → {pct(r.Last.Used)}. Плановый сброс по
                  первому показанию {when(r.First.End)} МСК.
                </p>
              )}
              {r.Uncertain && (
                <p>
                  Возможна другая неделя, пропуск или неполная оценка. Проверьте
                  границы перед восстановлением.
                </p>
              )}
              {r.Unverified > 0 && (
                <div className="my-4">
                  <p>
                    У {n(r.Unverified)} событий совпадают создатель чата и тариф
                    Pro, но в момент работы мог быть открыт другой аккаунт.
                    Проверьте показания и дату сброса.
                  </p>
                  <label className="flex items-center gap-2">
                    <input
                      style={{ width: "auto" }}
                      type="checkbox"
                      checked={accepted === r.Request}
                      onChange={(e) =>
                        setAccepted(e.target.checked ? r.Request : "")
                      }
                    />
                    Включить события с неподтверждённой авторизацией
                  </label>
                </div>
              )}
              <Button
                disabled={r.Unverified > 0 && accepted !== r.Request}
                className="primary"
                onClick={() =>
                  run("recovery", {
                    Action: "apply",
                    AcceptUnverified: accepted === r.Request,
                    Period: v.ID,
                    Token: r.Request,
                  })
                }
              >
                Восстановить события
              </Button>{" "}
            </>
          ) : r.Issue ? (
            <p>
              {r.Issue === "noArchive"
                ? "В архиве за эти даты записей нет. Отмените запрос и выберите нужный ПК."
                : r.Issue === "large"
                  ? "Слишком много событий. Запросите меньший интервал."
                  : r.Issue === "logs"
                    ? "Ошибка чтения журналов."
                    : r.Issue === "boundary"
                      ? "За этот интервал нельзя подтвердить аккаунт или активный учёт."
                      : "За выбранный интервал доступных событий нет."}
            </p>
          ) : (
            <>
              <p>
                Ждём синхронизации. Обновлённый агент ответит автоматически,
                если ПК включён, учёт активен и открыт привязанный Pro.
              </p>
              <Button onClick={() => run("view")}>Проверить ответ</Button>{" "}
            </>
          )}
          <Button
            onClick={() =>
              run("recovery", {
                Action: "cancel",
                Period: v.ID,
                Token: r.Request,
              })
            }
          >
            Отменить запрос
          </Button>
        </aside>
      ) : (
        <>
          <p>
            Архив VPS хранит события за последние 14 суток после обновления.
            Если сброс произошёл раньше установки обновления, выберите
            конкретный ПК. Его агент проверит журналы при синхронизации. Перед
            восстановлением проверьте, что записи относятся к одному периоду
            лимита.
          </p>
          <form
            className="flex items-end gap-3 flex-wrap"
            onSubmit={async (e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              await run("recovery", {
                Period: v.ID,
                Action: "request",
                Device: Number(form.get("device")),
                At: Date.parse(form.get("from") + "+03:00"),
              });
            }}
          >
            <label>
              Источник
              <select name="device" required defaultValue="">
                <option disabled value="">
                  Выберите источник
                </option>
                <option value="0">Архив VPS · все ПК</option>
                {v.Devices.filter((d) => d.Connected).map((d) => (
                  <option key={d.ID} value={d.ID}>
                    {d.Name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Восстановить с, МСК
              <input
                name="from"
                type="datetime-local"
                required
                step="0.001"
                min={msk(v.Now - 14 * DAY)}
                max={msk(v.Start - 1)}
                defaultValue={msk(
                  Math.max(midnight(v.Start) - DAY, v.Now - 14 * DAY + 60000),
                )}
              />
            </label>
            <Button>Запросить восстановление</Button>
          </form>
        </>
      )}
    </div>
  );
}
function Reset({ v, run }: { v: View; run: Mutate }) {
  const p = v.Pending;
  return (
    <form
      className="flex items-end gap-3 flex-wrap"
      onSubmit={async (e) => {
        e.preventDefault();
        const at = Date.parse(
          new FormData(e.currentTarget).get("at") + "+03:00",
        );
        if (
          confirm(
            `Исключить из расчёта события до ${when(at)} МСК? Будет исключено ${v.Rows.filter((r) => r.At < at).length} записей. Если это корректировка показаний, отмените действие. В архиве останутся события за последние 14 суток.`,
          )
        )
          await run("reset", {
            Period: v.ID,
            Action: p ? "confirm" : "manual",
            At: at,
          });
      }}
    >
      <label>
        Начало периода, МСК
        <input
          required
          name="at"
          type="datetime-local"
          step="0.001"
          min={msk((p?.Before.At ?? v.Start) + 1)}
          defaultValue={msk(p?.After.At ?? Date.now())}
        />
      </label>
      <Button className="primary">
        {p ? "Подтвердить сброс" : "Сбросить статистику"}
      </Button>
      {p && (
        <Button
          type="button"
          onClick={() => run("reset", { Action: "ignore", Period: v.ID })}
        >
          Это корректировка
        </Button>
      )}
    </form>
  );
}
function periodGrowth({ PeriodFirst: first, Last: last, Pending }: View) {
  return first && last && !Pending
    ? Number((last.Used - first.Used).toFixed(10))
    : null;
}
function Forecast({
  rate,
  remaining,
  now,
  end,
  account = false,
}: {
  rate: number | null;
  remaining: number;
  now: number;
  end: number;
  account?: boolean;
}) {
  const result = forecast(rate, remaining, now, end);
  if (!result) return null;
  const { left, exhausted } = result;
  return (
    <span
      className={
        exhausted !== null
          ? "danger"
          : left < (account ? 5 : 1.25)
            ? "caution"
            : "good"
      }
    >
      {remaining <= 0
        ? account
          ? "Лимит исчерпан"
          : "Бюджет исчерпан"
        : exhausted !== null
          ? (account ? "Лимит" : "Бюджет") +
            " примерно до " +
            when(exhausted) +
            " МСК"
          : "К сбросу останется ≈ " + n(left) + " п. п."}
    </span>
  );
}
const perDay = (value: number | null) =>
  value === null ? "—" : pct(value) + "/сут";
function DailyChart({
  data,
  devices,
  end,
  partial,
}: {
  data: ReturnType<typeof dailyUsage>;
  devices: Device[];
  end: number;
  partial: boolean;
}) {
  const [id, choose] = useState(0);
  const [selected, select] = useState<number | null>(null);
  const { days } = data;
  const active = days.find((b) => b.day === selected) ?? days[days.length - 1];
  const peak = Math.max(
    0.01,
    ...days.map((b) => Math.max(b.spent[id], end ? b.target[id] : 0)),
  );
  const date = (day: number) =>
    new Date(day).toLocaleDateString("ru-RU", {
      day: "numeric",
      month: "short",
      timeZone: "Europe/Moscow",
    });
  const visible = devices.filter((d) => !id || id === d.ID);
  return (
    <details className="daily-chart">
      <summary>
        <ChevronRight />
        Динамика расхода
      </summary>
      <div className="body">
        <div className="flex items-center justify-between gap-2 flex-wrap">
          <select
            aria-label="Компьютер на графике"
            value={id}
            onChange={(e) => choose(Number(e.target.value))}
          >
            <option value="0">Все ПК</option>
            {devices.map((d) => (
              <option key={d.ID} value={d.ID}>
                {d.Name}
              </option>
            ))}
          </select>
          {end > 0 && (
            <small>
              <i className="dash" />
              План на день
            </small>
          )}
        </div>
        {partial && <p>Оценка неполная. На графике только известный расход.</p>}
        <div className="overflow-auto">
          <div className="bars" style={{ minWidth: days.length * 78 }}>
            {days.map((b) => (
              <button
                type="button"
                key={b.day}
                aria-pressed={b === active}
                onMouseEnter={() => select(b.day)}
                onFocus={() => select(b.day)}
                onClick={() => select(b.day)}
              >
                <strong>{pct(b.spent[id])}</strong>
                <span className="plot">
                  {visible.map((d) => (
                    <span
                      key={d.ID}
                      style={{
                        height: (100 * b.spent[d.ID]) / peak + "%",
                        background: colors[d.ID - 1],
                      }}
                    />
                  ))}
                  {end > 0 && (
                    <i
                      className="dash"
                      style={{ bottom: (100 * b.target[id]) / peak + "%" }}
                    />
                  )}
                </span>
                {date(b.day)}
              </button>
            ))}
          </div>
        </div>
        <div className="day-info">
          <b>
            {date(active.day)} · {pct(active.spent[id])}
          </b>
          {end > 0 && <span>План {pct(active.target[id])}</span>}
          {visible.map((d) => (
            <span key={d.ID}>
              <i style={{ background: colors[d.ID - 1] }} />
              {d.Name} {pct(active.spent[d.ID])}
            </span>
          ))}
        </div>
        <p>
          Дни по Москве. План фиксируется на начало дня с учётом остатка и
          времени до сброса. Первый и последний дни учитываются по часам.
        </p>
      </div>
    </details>
  );
}
function Dashboard({ v, run }: { v: View; run: Mutate }) {
  const { PeriodFirst: f, Last: l, Pending: p, Rows: rs } = v;
  const incomplete =
    rs.some((r) => r.Unknown || r.Gap) || v.Devices.some((d) => d.Issue);
  const diff = periodGrowth(v);
  const estimate = sum(rs);
  const now = v.Now,
    end = !p && l && l.End > now ? l.End : 0;
  const start = rs[0]?.At ?? now;
  const data = dailyUsage(rs, start, now, end);
  const today = data.days[data.days.length - 1];
  const account =
    diff !== null && f && l ? pace(diff, 100 - l.Used, f.At, now, end) : null;
  const opening = v.BeforeToday ?? f;
  const ready = !!(
    end &&
    f &&
    l &&
    l.At - f.At >= DAY &&
    !incomplete &&
    v.Devices.every((d) => d.Connected)
  );
  const forecastHint = p
    ? "Прогноз приостановлен до решения о сбросе."
    : incomplete || v.Devices.some((d) => !d.Connected)
      ? "Для прогноза нужны данные всех четырёх ПК без пропусков."
      : "Прогноз появится после суток наблюдений.";
  return (
    <>
      <div className="heading">
        <h1>
          Недельный лимит <em>Pro</em>
        </h1>
        <small>
          {l ? "Показание · " + when(l.At) + " МСК" : "Ожидание данных"}
        </small>
      </div>
      {p && (
        <aside>
          <h3>Возможен досрочный сброс</h3>
          <p>
            {pct(p.Before.Used)} ({when(p.Before.At)}) → {pct(p.After.Used)} (
            {when(p.After.At)}). Сверка приостановлена.
          </p>
          {v.Owner && <Reset key={p.After.At} {...{ v, run }} />}
        </aside>
      )}
      <section className="hero">
        <div className="gauge">
          <svg viewBox="0 0 100 100">
            <circle cx="50" cy="50" r="44" />
            <circle
              cx="50"
              cy="50"
              r="44"
              pathLength="100"
              strokeDasharray={`${l?.Used || 0} 100`}
            />
          </svg>
          <strong>{l ? pct(l.Used) : "—"}</strong>
        </div>
        <div>
          <small>Использовано аккаунтом</small>
          <h2>{l ? <>Осталось {pct(100 - l.Used)}</> : "Нет данных"}</h2>
          <p>
            {l
              ? "Общий лимит четырёх компьютеров"
              : "Начните новый чат Pro после подключения агента"}
          </p>
        </div>
        <div className="reset">
          <small>
            <CalendarClock />
            Плановый сброс
          </small>
          <h3>{l ? when(l.End) + " МСК" : "—"}</h3>
        </div>
      </section>
      {account && l && opening && (
        <div className="account-pace">
          <b>По аккаунту</b>
          <span>
            Сегодня{" "}
            {l.At >= midnight(now)
              ? n(Number((l.Used - opening.Used).toFixed(10))) + " п. п."
              : "—"}
          </span>
          <span>Среднее {perDay(account.average)}</span>
          <span>Допустимо {perDay(account.allowed)}</span>
          {ready && (
            <Forecast
              account
              rate={account.average}
              remaining={100 - l.Used}
              now={now}
              end={end}
            />
          )}
        </div>
      )}
      <div className="heading">
        <h2>Компьютеры</h2>
        <small>Ориентир на каждый ПК · 25%</small>
      </div>
      <section>
        {v.Devices.map((d, i) => {
          const rows = rs.filter((r) => r.Device === d.ID),
            x = sum(rows),
            over = x > 25;
          const partial = rows.some((r) => r.Unknown || r.Gap) || d.Issue;
          const { average, allowed } = pace(x, 25 - x, start, now, end);
          const used = today.spent[d.ID],
            target = today.target[d.ID],
            balance = Number((target - used).toFixed(10));
          return (
            <div key={d.ID} className={"device " + (over ? "over" : "")}>
              <span className="icon" style={{ color: colors[i] }}>
                <Monitor />
              </span>
              <div>
                <b>{d.Name}</b>
                <p>
                  {partial
                    ? "Неполная оценка"
                    : !d.Connected && !rows.length
                      ? "Не подключён"
                      : over
                        ? "Сверх бюджета на " + n(x - 25) + " п. п."
                        : "Осталось " + n(25 - x) + " п. п."}
                </p>
              </div>
              <div className="track">
                <div
                  style={{
                    background: over ? "#ff8383" : colors[i],
                    width: Math.min(x * 4, 100) + "%",
                  }}
                />
              </div>
              <div className="value">
                {!rows.length && !d.Connected ? "—" : pct(x)}{" "}
                <small>/ 25%</small>
                {over && partial && <p>Сверх на {n(x - 25)} п. п.</p>}
              </div>
              {(d.Connected || rows.length > 0) && (
                <div className="daily-row">
                  <span>
                    Сегодня <b>{pct(used)}</b>
                    {!!end && !partial && <> из {pct(target)}</>}
                  </span>
                  {!!end && !partial && (
                    <span className={balance < 0 ? "danger" : ""}>
                      {balance < 0 ? "Сверх плана " : "Осталось сегодня "}
                      {n(Math.abs(balance))} п. п.
                    </span>
                  )}
                  {!partial && (
                    <>
                      <span>
                        Среднее <b>{perDay(average)}</b>
                      </span>
                      {!!end && (
                        <span>
                          Допустимо <b>{perDay(allowed)}</b>
                        </span>
                      )}
                      {ready && (
                        <Forecast
                          rate={average}
                          remaining={25 - x}
                          now={now}
                          end={end}
                        />
                      )}
                    </>
                  )}
                </div>
              )}
            </div>
          );
        })}
        <div className="totals">
          <div>
            <small>Оценка всех ПК</small>
            <h3>{pct(estimate)}</h3>
            {rs.length > 0 && (
              <p>
                Сегодня {pct(today.spent[0])} · среднее{" "}
                {perDay(
                  pace(estimate, 100 - estimate, start, now, end).average,
                )}
              </p>
            )}
          </div>
          <div>
            <small>Прирост по аккаунту</small>
            <h3>{diff === null ? "—" : n(diff) + " п. п."}</h3>
          </div>
          <div>
            <small title="Прирост по аккаунту минус оценка всех ПК">
              Разница за период
            </small>
            <h3>
              {diff === null
                ? "—"
                : n(Number((diff - estimate).toFixed(10))) + " п. п."}
            </h3>
          </div>
        </div>
      </section>
      <footer>
        {incomplete
          ? "Оценка неполная. Есть пропуски или модели без замера. "
          : ""}
        Период с {when(v.Start)} МСК.{" "}
        {f && l && !p && (
          <>
            Аккаунт с {when(f.At)} по {when(l.At)} МСК · {pct(f.Used)} →{" "}
            {pct(l.Used)}.{" "}
            {rs.some((r) => known(r) && (r.At < f.At || r.At > l.At)) &&
              "Есть токены вне интервала показаний аккаунта. "}
          </>
        )}
        {rs.length > 0 && (
          <>Среднее по ПК с {when(start)} МСК, включая текущий день. </>
        )}
        {ready ? "Прогноз приблизительный." : forecastHint} Бюджет не
        ограничивает работу.
      </footer>
      {rs.length > 0 && (
        <DailyChart
          key={v.ID}
          data={data}
          devices={v.Devices}
          end={end}
          partial={incomplete}
        />
      )}
      <details className="stats">
        <summary>
          <ChevronRight />
          Подробная статистика
        </summary>
        <Stats v={v} />
      </details>
    </>
  );
}
function Stats({ v }: { v: View }) {
  const [dev, D] = useState(""),
    [model, M] = useState(""),
    [proj, P] = useState(""),
    [group, G] = useState("Проект");
  const all = v.Rows.filter(known),
    rs = all.filter(
      (r) =>
        (!dev || r.Device === +dev) &&
        (!model || r.Model === model) &&
        (!proj || r.Project === proj),
    );
  const [sort, setSort] = useState<{
    column: keyof Summary;
    descending: boolean;
  } | null>(null);
  const groups = new Map<string, { name: string; rows: Row[] }>();
  for (const r of rs) {
    const device = v.Devices[r.Device - 1].Name;
    let key: string, name: string;
    switch (group) {
      case "ПК":
        key = String(r.Device);
        name = device;
        break;
      case "Чат":
        key = r.Session;
        name = device + " · " + r.Project + " · " + r.Session;
        break;
      case "Проект":
        key = r.Device + ":" + r.Project;
        name = device + " · " + r.Project;
        break;
      case "Модель":
        name = key = r.Model;
        break;
      default:
        name = key =
          msk(r.At)
            .slice(0, group === "День" ? 10 : 13)
            .replace("T", " ") + (group === "Час" ? ":00" : "");
    }
    if (!groups.has(key)) groups.set(key, { name, rows: [] });
    groups.get(key)!.rows.push(r);
  }
  function summarize(name: string, rows: Row[]) {
    const t = total(rows);
    return {
      name,
      events: rows.length,
      input: t.input_tokens,
      cached: t.cached_input_tokens,
      output: t.output_tokens,
      tokens: t.input_tokens + t.output_tokens,
      cost: rows.some((r) => r.Unknown) ? null : sum(rows),
    };
  }
  type Summary = ReturnType<typeof summarize>;
  const columns: [keyof Summary, string][] = [
    ["name", group],
    ["events", "События"],
    ["input", "Вход"],
    ["cached", "Из кеша"],
    ["output", "Выход"],
    ["tokens", "Токены"],
    ["cost", "Расход"],
  ];
  const column =
    sort?.column ??
    (group === "Чат" ? "tokens" : group === "ПК" ? "cost" : "name");
  const descending = sort?.descending ?? column !== "name";
  const rows = Array.from(groups, ([id, g]) => ({
    id,
    ...summarize(g.name, g.rows),
  }));
  const collator = new Intl.Collator("ru", { numeric: true });
  rows.sort((a, b) => {
    const x = a[column],
      y = b[column];
    if (x === null || y === null)
      return Number(x === null) - Number(y === null);
    const order =
      typeof x === "number" && typeof y === "number"
        ? x - y
        : collator.compare(a.name, b.name);
    return (descending ? -order : order) || collator.compare(a.name, b.name);
  });
  const visibleTotal = sum(rs);
  function line(t: Summary, key?: string) {
    return (
      <tr key={key}>
        <td title={t.name}>{t.name}</td>
        <td>{n(t.events)}</td>
        <td>{n(t.input)}</td>
        <td>{n(t.cached)}</td>
        <td>{n(t.output)}</td>
        <td className="font-medium">{n(t.tokens)}</td>
        <td>
          {t.cost === null ? (
            "Неполно"
          ) : (
            <>
              {pct(t.cost)}
              {key !== undefined && (
                <div className="mini">
                  <div
                    style={{
                      width:
                        Math.min(
                          100,
                          (t.cost / Math.max(visibleTotal, 1e-10)) * 100,
                        ) + "%",
                    }}
                  />
                </div>
              )}
            </>
          )}
        </td>
      </tr>
    );
  }
  return (
    <div className="body">
      <div className="flex gap-2 flex-wrap">
        <select value={dev} onChange={(e) => D(e.target.value)}>
          <option value="">Все ПК</option>
          {v.Devices.map((d) => (
            <option key={d.ID} value={d.ID}>
              {d.Name}
            </option>
          ))}
        </select>
        <select value={model} onChange={(e) => M(e.target.value)}>
          <option value="">Все модели</option>
          {uniq(all.map((r) => r.Model)).map((m) => (
            <option key={m}>{m}</option>
          ))}
        </select>
        <select value={proj} onChange={(e) => P(e.target.value)}>
          <option value="">Все проекты</option>
          {uniq(all.map((r) => r.Project)).map((m) => (
            <option key={m}>{m}</option>
          ))}
        </select>
        <select
          aria-label="Группировка"
          value={group}
          onChange={(e) => {
            G(e.target.value);
            setSort(null);
          }}
        >
          {["Проект", "Чат", "ПК", "Модель", "День", "Час"].map((m) => (
            <option key={m}>{m}</option>
          ))}
        </select>
      </div>
      <div className="overflow-auto">
        <table>
          <thead>
            <tr>
              {columns.map(([field, label]) => (
                <th
                  scope="col"
                  key={field}
                  aria-sort={
                    column === field
                      ? descending
                        ? "descending"
                        : "ascending"
                      : undefined
                  }
                >
                  <button
                    type="button"
                    onClick={() =>
                      setSort({
                        column: field,
                        descending:
                          column === field ? !descending : field !== "name",
                      })
                    }
                  >
                    {label}
                    <ChevronDown aria-hidden="true" />
                  </button>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>{rows.map((r) => line(r, r.id))}</tbody>
          <tfoot>{line(summarize("Итого", rs))}</tfoot>
        </table>
      </div>
      <p>
        Токены = вход + выход. Кеш уже входит во входные. Время по Москве.{" "}
        {group === "Чат" && "Чаты обозначены короткими кодами. "} События
        генерации могут относиться к одному ответу.
      </p>
    </div>
  );
}

function Share({ text }: { text: string }) {
  const [done, set] = useState(false);
  return (
    <div className="share">
      <code>{text}</code>
      <Button
        title="Копировать"
        onClick={async () => {
          await navigator.clipboard.writeText(text);
          set(true);
          setTimeout(() => set(false), 2000);
        }}
      >
        {done ? <Check /> : <Copy />}
      </Button>
    </div>
  );
}
function SettingsPage({
  v,
  run,
  page,
  show,
}: {
  v: View;
  run: Mutate;
  page: string;
  show: (s: string) => void;
}) {
  const [out, set] = useState("");
  return (
    <>
      <h1>Настройки</h1>
      <div className="flex gap-2 my-6">
        {["Устройства", "Модели", "Доступ", "Период"].map((t) => (
          <Button
            key={t}
            className={page === t ? "primary" : ""}
            onClick={() => {
              show(t);
              set("");
            }}
          >
            {t}
          </Button>
        ))}
      </div>
      {out && (
        <aside>
          {page === "Устройства"
            ? "Отправьте ссылку на нужный ПК. Установку нужно завершить за 15 минут. После подключения прежний ключ этого ПК перестанет действовать."
            : "Сохраните ссылку для просмотра. Повторно она не показывается."}
          <Share text={out} />
        </aside>
      )}
      <section className="body">
        {page === "Устройства" ? (
          <>
            <h2>Подключение компьютеров</h2>
            <aside>
              <a
                className="underline"
                href="/limit-agent.exe"
                download="LimitMonitor-Update.exe"
              >
                Скачать обновление агента для Windows
              </a>
              <p>
                Один раз запустите LimitMonitor-Update.exe на подключённом ПК.
                Выберите «Выход» в трее старого агента и подтвердите обновление.
                Дальше агент сам проверяет подписанные версии каждые 30 минут.
                Отключить автообновление можно в трее.
              </p>
            </aside>
            <p>
              Войдите в новый аккаунт Pro. После установки агента начните новый
              чат. До подключения других ПК проверьте показания первого.
            </p>
            {v.Devices.map((d) => (
              <div key={d.ID} className="setting">
                <form
                  className="flex gap-2 items-center"
                  onSubmit={(e) => {
                    e.preventDefault();
                    run("rename", {
                      Device: d.ID,
                      Name: new FormData(e.currentTarget).get("name"),
                    });
                  }}
                >
                  <Monitor style={{ color: colors[d.ID - 1] }} />
                  <input
                    required
                    name="name"
                    defaultValue={d.Name}
                    maxLength={40}
                  />
                  <Button>Сохранить</Button>
                </form>
                <div className="flex gap-2">
                  <Button
                    onClick={async () => {
                      const token = await run("code", { Device: d.ID });
                      if (token) set(location.origin + "/#install=" + token);
                    }}
                  >
                    {d.Connected ? "Ссылка для замены" : "Ссылка для установки"}
                  </Button>
                  <Button
                    onClick={async () => {
                      if (confirm("Отозвать ключ агента и код подключения?")) {
                        await run("revoke", { Device: d.ID });
                        set("");
                      }
                    }}
                  >
                    Отозвать
                  </Button>
                </div>
                {d.Connected && (
                  <small className="w-full">
                    {d.CounterVersion === 2
                      ? "Новый счётчик"
                      : "Ждём синхронизации нового агента"}{" "}
                    · Исключено повторных токенов за период —{" "}
                    {n(d.Removed || 0)}
                  </small>
                )}
                {d.Issue && <p className="w-full text-amber-300">{d.Issue}</p>}
              </div>
            ))}
          </>
        ) : page === "Модели" ? (
          <Models key={v.ID} {...{ v, run }} />
        ) : page === "Доступ" ? (
          <>
            <h2>Ссылки для просмотра</h2>
            <p>
              Посетители видят статистику всех ПК и названия проектов. Отзыв
              ссылки также завершает её сеансы.
            </p>
            <Button
              className="primary my-4"
              onClick={async () => set((await run("link")) || "")}
            >
              <Plus />
              Создать ссылку
            </Button>
            {v.Links.map((id) => (
              <div className="setting" key={id}>
                Ссылка № {id}
                <Button
                  onClick={async () => {
                    await run("unlink", { Link: id });
                    set("");
                  }}
                >
                  Отозвать
                </Button>
              </div>
            ))}
          </>
        ) : (
          <>
            <h2>Текущий период</h2>
            <p>
              Учёт с {when(v.Start)} МСК. При сбросе все более ранние события
              выйдут из расчёта. Архив хранится 14 суток с даты события. Эта
              операция не изменит лимит аккаунта.
            </p>
            <Recovery key={"restore" + v.ID} {...{ v, run }} />
            <h3 className="mt-6">Новый сброс</h3>
            <Reset key={v.ID} {...{ v, run }} />
          </>
        )}
      </section>
    </>
  );
}
function Models({ v, run }: { v: View; run: Mutate }) {
  const [edit, E] = useState<{
    name: string;
    m: Model;
    snapshot?: string;
  } | null>(null);
  const { PeriodFirst: f, Last: l } = v;
  const rs = v.Rows.filter(known);
  const tokens = total(rs);
  const models = uniq(rs.map((r) => r.Model));
  const devices = new Set(rs.map((r) => r.Device)).size;
  const growth = periodGrowth(v) ?? 0;
  const snapshot = JSON.stringify([tokens, models, f, l, v.BaseAt]);
  const reason = !rs.length
    ? "Пока нет токенов."
    : models.length !== 1
      ? "За период использовались разные модели. Расход нельзя приписать одной модели."
      : v.Rows.some((r) => r.Gap) || v.Devices.some((d) => d.Issue)
        ? "Есть пропуски или ошибки агентов. Проверьте полноту данных."
        : !f || !l || growth <= 0
          ? "Ждём роста расхода относительно первого показания периода."
          : rs.some((r) => r.At > l.At)
            ? "Есть токены после последнего показания. Ждём свежих данных о лимите."
            : "";
  return (
    <>
      <div className="flex justify-between">
        <h2>Калибровка моделей</h2>
        <Button
          disabled={!!v.Pending}
          onClick={() =>
            E({ name: "", m: { ...total([]), Percent: 0, Source: "Pro" } })
          }
        >
          <Plus />
          Добавить
        </Button>
      </div>
      <p>
        Замер Astra по Plus при множителе 10 — предварительная оценка. Вводите
        процент уже в пересчёте на Pro. Все типы токенов имеют одинаковый вес.
      </p>
      <p>
        При сохранении Astra оценка Sol обновляется с коэффициентом 0,5, если у
        Sol ещё нет замера или сохранена связанная оценка. Для независимого
        замера Sol измените источник.
      </p>
      {v.Devices.some((d) => d.Removed > 0) && (
        <p>
          Из истории исключено повторных токенов —{" "}
          {n(v.Devices.reduce((a, d) => a + d.Removed, 0))}. Проверьте замер
          Astra после синхронизации всех ПК. Автопересчёт возможен только при
          точном совпадении исходного замера с историей.
        </p>
      )}
      {v.Pending && (
        <aside>Сначала решите вопрос о сбросе на главной странице.</aside>
      )}
      {!v.Pending && (
        <aside>
          <b>Весь период с {when(v.Start)} МСК</b>
          <p>
            ПК с расходом — {devices} из 4 ·{" "}
            {n(tokens.input_tokens + tokens.output_tokens)} токенов
            {models.length === 1 && <> · {models[0]}</>}
          </p>
          {f && l && (
            <p>
              Аккаунт с {when(f.At)} по {when(l.At)} МСК · {pct(f.Used)} →{" "}
              {pct(l.Used)} · прирост {n(growth)} п. п.
            </p>
          )}
          {reason && <p>{reason}</p>}
          {v.BaseAt > v.Start && (
            <p>
              Была корректировка. Замер включает расход до неё. Проверьте
              показания за весь период.
            </p>
          )}
          {growth > 0 && growth < 5 && (
            <p>
              Прирост меньше 5 п. п. Округление может сильно исказить оценку.
            </p>
          )}
          <Button
            disabled={!!reason}
            onClick={() =>
              E({
                name: models[0],
                snapshot,
                m: {
                  ...tokens,
                  Percent: growth,
                  Source: "Pro · весь период",
                },
              })
            }
          >
            Проверить замер
          </Button>
        </aside>
      )}
      {edit?.snapshot &&
        !v.Pending &&
        (edit.snapshot !== snapshot || reason) && (
          <p>Данные изменились. Проверьте замер заново.</p>
        )}
      {edit &&
        !v.Pending &&
        (!edit.snapshot || (edit.snapshot === snapshot && !reason)) && (
          <form
            key={JSON.stringify(edit)}
            className="my-5"
            onSubmit={async (e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget),
                value = (k: string) => Number(form.get(k));
              if (
                await run("model", {
                  Period: v.ID,
                  Name: form.get("name"),
                  Model: {
                    input_tokens: value("i"),
                    cached_input_tokens: value("c"),
                    output_tokens: value("o"),
                    Percent: value("p"),
                    Source: form.get("source"),
                  },
                })
              )
                E(null);
            }}
          >
            <div className="grid grid-cols-3 gap-3 mb-4">
              <label>
                Модель
                <input
                  name="name"
                  required
                  readOnly={!!edit.name}
                  defaultValue={edit.name}
                />
              </label>
              <label>
                Источник
                <input
                  name="source"
                  required
                  defaultValue={edit.m.Source || "Pro"}
                />
              </label>
              <label>
                Расход Pro, %
                <input
                  type="number"
                  step="any"
                  min="0.000001"
                  max="100"
                  name="p"
                  required
                  defaultValue={edit.m.Percent || ""}
                />
              </label>
              <label>
                Входные
                <input
                  type="number"
                  name="i"
                  min="0"
                  required
                  defaultValue={edit.m.input_tokens}
                />
              </label>
              <label>
                Из них кеш
                <input
                  type="number"
                  name="c"
                  min="0"
                  required
                  defaultValue={edit.m.cached_input_tokens}
                />
              </label>
              <label>
                Выходные
                <input
                  type="number"
                  name="o"
                  min="0"
                  required
                  defaultValue={edit.m.output_tokens}
                />
              </label>
            </div>
            <Button className="primary">Пересчитать текущий период</Button>{" "}
            <Button type="button" onClick={() => E(null)}>
              Отмена
            </Button>
          </form>
        )}
      {Object.entries(v.Models).map(([name, m]) => (
        <div key={name} className="setting">
          <b>{name}</b>
          <small>
            {m.Percent
              ? `${n(m.input_tokens + m.output_tokens)} токенов ≈ ${pct(m.Percent)} · ${m.Source}`
              : "Нет оценки"}
          </small>
          <Button disabled={!!v.Pending} onClick={() => E({ name, m })}>
            Изменить
          </Button>
        </div>
      ))}
    </>
  );
}
createRoot(document.getElementById("root")!).render(
  invite ? <Install /> : <App />,
);
