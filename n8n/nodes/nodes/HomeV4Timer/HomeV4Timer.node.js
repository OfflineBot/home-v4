// Waiting for a moment is the one thing a workflow should not need an
// expression for: a number of minutes, or a time on the 24-hour clock.
const unitMs = { minutes: 60 * 1000, hours: 60 * 60 * 1000, days: 24 * 60 * 60 * 1000 };

// a poll that comes in after a gap this long means the workflow was off in
// between, so a countdown starts over instead of firing at once
const staleMs = 10 * 60 * 1000;
const firstPollMs = 90 * 1000;

function clockOf(value) {
  const parts = /^(\d{1,2}):(\d{2})$/.exec(String(value).trim());
  if (!parts) return null;

  const hours = Number(parts[1]);
  const minutes = Number(parts[2]);
  if (hours > 23 || minutes > 59) return null;

  return { hours, minutes };
}

function atClock(clock, dayOffset) {
  const when = new Date();
  when.setDate(when.getDate() + dayOffset);
  when.setHours(clock.hours, clock.minutes, 0, 0);
  return when.getTime();
}

class HomeV4Timer {
  constructor() {
    this.description = {
      displayName: "Home: Timer",
      name: "homeV4Timer",
      icon: "file:timer.svg",
      group: ["trigger"],
      version: 1,
      description: "Starts the workflow in a while, at a time of day or on a date. Times are the 24-hour clock",
      subtitle: '={{$parameter["start"] === "in" ? "in " + $parameter["amount"] + " " + $parameter["unit"] : $parameter["start"] === "at" ? "at " + $parameter["time"] : "on a date"}}',
      defaults: { name: "Timer" },
      polling: true,
      inputs: [],
      outputs: ["main"],
      properties: [
        {
          displayName: "Start",
          name: "start",
          type: "options",
          noDataExpression: true,
          options: [
            { name: "In a While", value: "in", description: "Counts from the moment the workflow is switched on" },
            { name: "At a Time", value: "at", description: "A time on the 24-hour clock, today, tomorrow or every day" },
            { name: "On a Date", value: "on", description: "One date and time, once" },
          ],
          default: "in",
        },
        {
          displayName: "Amount",
          name: "amount",
          type: "number",
          typeOptions: { minValue: 1, maxValue: 1440 },
          default: 10,
          displayOptions: { show: { start: ["in"] } },
        },
        {
          displayName: "Unit",
          name: "unit",
          type: "options",
          options: [
            { name: "Minutes", value: "minutes" },
            { name: "Hours", value: "hours" },
            { name: "Days", value: "days" },
          ],
          default: "minutes",
          displayOptions: { show: { start: ["in"] } },
        },
        {
          displayName: "Time",
          name: "time",
          type: "string",
          default: "11:00",
          placeholder: "HH:MM",
          description: "On the 24-hour clock, so 23:30 is half past eleven at night",
          displayOptions: { show: { start: ["at"] } },
        },
        {
          displayName: "Day",
          name: "day",
          type: "options",
          options: [
            { name: "Next Time It Comes Round", value: "next", description: "Today when the time is still ahead, tomorrow otherwise" },
            { name: "Tomorrow", value: "tomorrow" },
            { name: "Every Day", value: "every" },
          ],
          default: "next",
          displayOptions: { show: { start: ["at"] } },
        },
        {
          displayName: "Date and Time",
          name: "when",
          type: "dateTime",
          default: "",
          displayOptions: { show: { start: ["on"] } },
        },
      ],
    };
  }

  async poll() {
    const start = this.getNodeParameter("start");
    const now = Date.now();
    const state = this.getWorkflowStaticData("node");
    const since = typeof state.lastPoll === "number" && now - state.lastPoll < staleMs
      ? state.lastPoll
      : now - firstPollMs;
    const fresh = state.lastPoll === undefined || now - state.lastPoll > staleMs;

    let at;
    let every = false;

    if (start === "in") {
      const amount = Number(this.getNodeParameter("amount"));
      const unit = String(this.getNodeParameter("unit"));
      const key = `${amount}:${unit}`;

      // the countdown is anchored once: when it was armed, and with which
      // setting, so editing the node starts it over
      if (fresh || state.key !== key) {
        state.key = key;
        state.armedAt = now;
      }
      at = Number(state.armedAt) + amount * unitMs[unit];
    } else if (start === "at") {
      const clock = clockOf(this.getNodeParameter("time"));
      if (!clock) throw new Error("The time needs to read HH:MM on the 24-hour clock, for example 11:00 or 23:30");

      const day = String(this.getNodeParameter("day"));
      every = day === "every";
      at = atClock(clock, day === "tomorrow" ? 1 : 0);
      if (day === "next" && at <= since) at = atClock(clock, 1);
    } else {
      at = Date.parse(String(this.getNodeParameter("when")));
      if (!Number.isFinite(at)) throw new Error("Pick a date and time");
    }

    state.lastPoll = now;

    if (this.getMode() === "manual") {
      return [[{ json: { fires_at: new Date(at).toISOString(), in_seconds: Math.round((at - now) / 1000) } }]];
    }

    // only the moment that fell between the last look and this one counts, so
    // a date long past does not fire when the workflow is switched on
    if (at > since && at <= now) {
      return [[{ json: { fired_at: new Date(now).toISOString(), planned_at: new Date(at).toISOString(), repeats: every } }]];
    }

    return null;
  }
}

module.exports = { HomeV4Timer };
