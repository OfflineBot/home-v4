import { useEffect, useState } from "react";
import { Block } from "../block";
import { Icon } from "../icons";
import { buttonClass, inputClass, primaryButtonClass } from "../setting-row";
import {
  lightsApi,
  maxSleepMinutes,
  minSleepMinutes,
  shellyModes,
  type ShellyMode,
  type SleepTimerEntry,
} from "../../lib/light";

function remainingLabel(seconds: number) {
  if (seconds < 3600) {
    const minutes = Math.floor(seconds / 60);
    return `${minutes}:${String(seconds % 60).padStart(2, "0")}`;
  }

  const minutes = Math.ceil(seconds / 60);
  const rest = minutes % 60;
  const hours = Math.floor(minutes / 60);
  return rest === 0 ? `${hours} h` : `${hours} h ${rest} min`;
}

// the devices count down on their own, so the page only has to tick along
// between the status reads instead of asking every second
function useCountdown(timers: SleepTimerEntry[]) {
  const [seen, setSeen] = useState(timers);
  const [since, setSince] = useState(() => Date.now());
  const [, setTick] = useState(0);

  if (seen !== timers) {
    setSeen(timers);
    setSince(Date.now());
  }

  const running = timers.length > 0;

  useEffect(() => {
    if (!running) return;
    const handle = setInterval(() => setTick((value) => value + 1), 1000);
    return () => clearInterval(handle);
  }, [running]);

  return (seconds: number) =>
    Math.max(0, seconds - Math.floor((Date.now() - since) / 1000));
}

type SleepTimerProps = {
  timers: SleepTimerEntry[];
  onFailure: (message: string) => void;
  onChanged: () => void;
};

// The countdown lives on the devices, not here: a wled strip fades itself out
// with its nightlight, a plug drops out on its own timer. Closing the page or
// restarting the server cannot leave the room lit.
export function SleepTimer({ timers, onFailure, onChanged }: SleepTimerProps) {
  const [minutes, setMinutes] = useState("30");
  const [fade, setFade] = useState(true);
  const [shelly, setShelly] = useState<ShellyMode>("after");
  const [busy, setBusy] = useState(false);
  const left = useCountdown(timers);

  const wanted = Number(minutes);
  const valid =
    Number.isInteger(wanted) &&
    wanted >= minSleepMinutes &&
    wanted <= maxSleepMinutes;

  async function run(next: number | null, lights?: number[]) {
    setBusy(true);
    try {
      const result = await lightsApi.sleep(next, fade, shelly, lights);
      if (next !== null && result.armed === 0) {
        onFailure("No light is on.");
      }
      if (result.failed.length > 0) {
        onFailure(
          result.failed.length === 1
            ? "One light did not take the timer."
            : `${result.failed.length} lights did not take the timer.`,
        );
      }
      onChanged();
    } catch {
      onFailure("The lights could not be reached.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Block title="Sleep timer">
      {timers.length > 0 && (
        <ul className="mb-3 flex flex-col gap-2">
          {timers.map((timer) => (
            <li
              key={timer.lights.join("-")}
              className="flex items-center gap-3 rounded-lg border border-ui-border-soft bg-ui-surface px-3 py-2"
            >
              <Icon
                name="clock"
                className="size-4 shrink-0 text-[var(--accent)]"
              />
              <span className="min-w-0 flex-1 truncate text-sm text-ui-fg">
                {timer.name}
              </span>
              <span className="text-base text-ui-fg tabular-nums">
                {remainingLabel(left(timer.sleep_in))}
              </span>
              <button
                type="button"
                disabled={busy}
                onClick={() => run(null, timer.lights)}
                className={`${buttonClass} h-8 px-3`}
              >
                Stop
              </button>
            </li>
          ))}
        </ul>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <input
          type="number"
          inputMode="numeric"
          aria-label="Minutes"
          min={minSleepMinutes}
          max={maxSleepMinutes}
          value={minutes}
          onChange={(event) => setMinutes(event.target.value)}
          className={`${inputClass} h-10 w-16 tabular-nums`}
        />
        <span className="text-sm text-ui-fg-muted">min</span>

        <button
          type="button"
          aria-pressed={fade}
          onClick={() => setFade(!fade)}
          className={`${buttonClass} h-10 px-3 ${
            fade ? "border-[var(--accent)] text-[var(--accent-fg)]" : ""
          }`}
        >
          Fade
        </button>

        <span className="flex items-center gap-1 rounded-md border border-ui-border bg-ui-field p-1">
          <span className="px-1 text-xs text-ui-fg-muted">Shelly</span>
          {shellyModes.map((mode) => (
            <button
              key={mode.value}
              type="button"
              aria-pressed={shelly === mode.value}
              onClick={() => setShelly(mode.value)}
              className={`h-8 cursor-pointer rounded px-2.5 text-sm transition-colors ${
                shelly === mode.value
                  ? "bg-ui-raised font-medium text-[var(--accent-fg)]"
                  : "text-ui-fg-muted hover:text-ui-fg"
              }`}
            >
              {mode.label}
            </button>
          ))}
        </span>

        <button
          type="button"
          disabled={busy || !valid}
          onClick={() => run(wanted)}
          className={`${primaryButtonClass} ml-auto inline-flex h-10 items-center gap-1.5`}
        >
          <Icon name="power" className="size-4" />
          {busy ? "Arming…" : timers.length > 0 ? "Replace" : "Start"}
        </button>
      </div>
    </Block>
  );
}
