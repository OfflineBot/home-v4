import { useCallback, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import type { Route } from "./+types/lights";
import { Block, Stack } from "../components/block";
import { Icon } from "../components/icons";
import { AllLightsCard, LightCard } from "../components/lights/light-card";
import { SleepTimer } from "../components/lights/sleep-timer";
import { useLights } from "../components/lights/use-lights";
import { Page } from "../components/page";
import { buttonClass, primaryButtonClass } from "../components/setting-row";
import { Toast } from "../components/toast";
import {
  applyGraceMs,
  lightsApi,
  type Light,
  type SleepTimerEntry,
} from "../lib/light";
import { listLights } from "../lib/light.server";
import { navColor } from "../lib/nav";
import { requireToken } from "../lib/session";

export function meta() {
  return [{ title: "Lights" }];
}

export async function loader({ request }: Route.LoaderArgs) {
  const token = await requireToken(request);
  return { lights: await listLights(token) };
}

function LightsBoard({ lights }: { lights: Light[] }) {
  const [failure, setFailure] = useState({ message: "", attempt: 0 });
  const [timers, setTimers] = useState<SleepTimerEntry[]>([]);
  const { entries, apply, load } = useLights(lights, (message) =>
    setFailure((current) => ({ message, attempt: current.attempt + 1 })),
  );
  const list = lights.map((light) => entries[light.id]).filter(Boolean);
  const reachable = list.filter(
    (entry) => entry.status === "ready" && entry.state,
  );
  const asking = list.some((entry) => entry.status === "loading");
  const latest = useRef(entries);
  latest.current = entries;

  // The devices are asked in the background, so the buttons do not wait for
  // them: a press while nobody has answered yet holds on for a moment and
  // then switches whatever is there. Only once every light has refused does
  // the button go grey.
  async function switchAll(on: boolean) {
    const until = Date.now() + applyGraceMs;

    for (;;) {
      const ready = lights
        .map((light) => latest.current[light.id])
        .filter((entry) => entry?.status === "ready" && entry.state);

      if (ready.length > 0) {
        for (const entry of ready) apply(entry.light.id, { on });
        return;
      }
      if (Date.now() >= until) {
        setFailure((current) => ({
          message: "No light answered.",
          attempt: current.attempt + 1,
        }));
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  const readSleep = useCallback(async () => {
    const status = await lightsApi.sceneStatus();
    setTimers(status?.timers ?? []);
  }, []);

  useEffect(() => {
    void readSleep();
  }, [readSleep]);

  return (
    <Page
      title="Lights"
      icon="lights"
      color={navColor("lights")}
      actions={
        <>
          <button
            type="button"
            disabled={!asking && reachable.length === 0}
            onClick={() => void switchAll(false)}
            className={`${buttonClass} inline-flex items-center gap-1.5`}
          >
            <Icon name="power" className="size-4" />
            All off
          </button>
          <button
            type="button"
            disabled={!asking && reachable.length === 0}
            onClick={() => void switchAll(true)}
            className={`${primaryButtonClass} inline-flex items-center gap-1.5`}
          >
            <Icon name="lights" className="size-4" />
            All on
          </button>
        </>
      }
    >
      <Stack>
        <SleepTimer
          timers={timers}
          onFailure={(message) =>
            setFailure((current) => ({
              message,
              attempt: current.attempt + 1,
            }))
          }
          onChanged={readSleep}
        />
        {list.length > 1 && <AllLightsCard entries={list} onApply={apply} />}
        {list.map((entry) => (
          <LightCard
            key={entry.light.id}
            entry={entry}
            onApply={(change) => apply(entry.light.id, change)}
            onRetry={() => void load(entry.light)}
          />
        ))}
      </Stack>
      <Toast
        key={failure.attempt}
        message={failure.attempt > 0 ? failure.message : null}
      />
    </Page>
  );
}

export default function Lights({ loaderData }: Route.ComponentProps) {
  const { lights } = loaderData;

  if (lights.length === 0) {
    return (
      <Page title="Lights" icon="lights" color={navColor("lights")}>
        <Stack>
          <Block>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <p className="text-sm text-ui-fg-muted">No light yet.</p>
              <Link
                to="/settings/connections"
                className={`${buttonClass} inline-flex items-center`}
              >
                Open connections
              </Link>
            </div>
          </Block>
        </Stack>
      </Page>
    );
  }

  return (
    <LightsBoard
      key={lights.map((light) => light.id).join(",")}
      lights={lights}
    />
  );
}
