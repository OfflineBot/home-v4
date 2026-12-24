import { useEffect, useState } from "react";
import { formatDay, zonedStamp } from "./calendar";

export type EventMark = "normal" | "important" | "hidden";

export const eventMarks: { value: EventMark; label: string }[] = [
  { value: "normal", label: "Normal" },
  { value: "important", label: "Important" },
  { value: "hidden", label: "Hidden" },
];

export type CalendarCategory = {
  id: string;
  name: string;
  color: string;
  source?: string;
  hidden: boolean;
  // false for a category someone else shares with this user
  owned?: boolean;
  can_edit?: boolean;
  shared_by?: string;
  shares?: CategoryShare[];
};

export type CategoryShare = { user: string; can_edit: boolean };

export type CalendarEvent = {
  id: string;
  source: "custom" | "timetable";
  title: string;
  start: string;
  end: string;
  // the first of categoryIds, kept for places that show one color
  categoryId: string;
  categoryIds: string[];
  room: string;
  description: string;
  mark: EventMark;
  canEdit?: boolean;
  sharedBy?: string;
  teacher?: string;
  kind?: string;
  online?: boolean;
  cancelled?: boolean;
};

export type EventRepeat = "" | "weekly";

export const minRepeatWeeks = 2;
export const maxRepeatWeeks = 52;

export type EventDraft = Omit<CalendarEvent, "id"> & {
  id?: string;
  // only read when the event is new: a weekly event is written out as one
  // entry per week, which the server groups back together by title and time
  repeat?: EventRepeat;
  repeatWeeks?: number;
};

export type CategoryDraft = Omit<CalendarCategory, "id"> & { id?: string };

export type PlacedEvent = {
  event: CalendarEvent;
  lane: number;
  lanes: number;
};

type CalendarItem = {
  id: string;
  source: string;
  category_id: string;
  category_ids?: string[];
  can_edit?: boolean;
  shared_by?: string;
  title: string;
  start: string;
  end: string;
  room: string;
  description: string;
  mark: EventMark;
  teacher?: string;
  type?: string;
  is_online: boolean;
  is_cancelled: boolean;
};

const endpoint = "/calendar/api";

const errorMessages: Record<string, string> = {
  invalid_event: "Check the title, date and times.",
  invalid_category: "The name or the color is not valid.",
  invalid_mark: "This mark is not valid.",
  invalid_repeat: `Repeat between ${minRepeatWeeks} and ${maxRepeatWeeks} weeks.`,
  protected: "The DHBW timetable category cannot be deleted or shared.",
  forbidden: "You can only view this entry.",
  unknown_user: "There is no user with this name.",
  not_found: "This entry no longer exists.",
};

export class CalendarError extends Error {
  constructor(code: string, status: number) {
    super(errorMessages[code] ?? `Failed (${status})`);
  }
}

function fromItem(item: CalendarItem): CalendarEvent {
  return {
    id: item.id,
    source: item.source === "custom" ? "custom" : "timetable",
    title: item.title,
    start: zonedStamp(new Date(item.start)),
    end: zonedStamp(new Date(item.end)),
    categoryId: item.category_id,
    categoryIds: item.category_ids?.length ? item.category_ids : [item.category_id],
    canEdit: item.can_edit ?? item.source === "custom",
    sharedBy: item.shared_by,
    room: item.room,
    description: item.description,
    mark: item.mark,
    teacher: item.teacher,
    kind: item.type,
    online: item.is_online,
    cancelled: item.is_cancelled,
  };
}

async function send<T>(body: Record<string, unknown>) {
  let res: Response;
  try {
    res = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
  } catch {
    throw new CalendarError("unreachable", 0);
  }

  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new CalendarError(data.error ?? "failed", res.status);
  return data as T;
}

export const calendarApi = {
  async events(from: Date, to: Date) {
    const params = new URLSearchParams({ from: formatDay(from), to: formatDay(to) });

    try {
      const res = await fetch(`${endpoint}?${params}`);
      if (!res.ok) return [];
      const data = (await res.json()) as { events?: CalendarItem[] };
      return (data.events ?? []).map(fromItem);
    } catch {
      return [];
    }
  },

  async saveEvent(draft: EventDraft) {
    const item = await send<CalendarItem>({
      intent: "save-event",
      event: {
        id: draft.id ?? "",
        category_id: draft.categoryIds[0] ?? draft.categoryId,
        category_ids: draft.categoryIds,
        title: draft.title,
        start: draft.start,
        end: draft.end,
        room: draft.room,
        description: draft.description,
        mark: draft.mark,
        repeat: draft.repeat ?? "",
        repeat_weeks: draft.repeatWeeks ?? 0,
      },
    });
    return fromItem(item);
  },

  deleteEvent(id: string, series = false) {
    return send({ intent: "delete-event", id, series });
  },

  setMark(event: CalendarEvent, mark: EventMark) {
    return send({ intent: "mark-event", id: event.id, mark });
  },

  saveCategory(draft: CategoryDraft) {
    return send<CalendarCategory>({
      intent: "save-category",
      category: {
        id: draft.id ?? "",
        name: draft.name,
        color: draft.color,
        hidden: draft.hidden,
      },
    });
  },

  deleteCategory(id: string) {
    return send({ intent: "delete-category", id });
  },

  shareCategory(id: string, user: string, canEdit: boolean) {
    return send<CalendarCategory>({ intent: "share-category", id, user, can_edit: canEdit });
  },

  unshareCategory(id: string, user: string) {
    return send<CalendarCategory>({ intent: "unshare-category", id, user });
  },
};

const cache = new Map<string, CalendarEvent[]>();

export function invalidateEvents() {
  cache.clear();
}

export function useCalendarEvents(from: Date, to: Date, revision: number) {
  const range = `${formatDay(from)}/${formatDay(to)}`;
  const key = `${range}@${revision}`;
  const [loaded, setLoaded] = useState<{
    range: string;
    events: CalendarEvent[];
  } | null>(null);

  useEffect(() => {
    const cached = cache.get(key);
    if (cached) {
      setLoaded({ range, events: cached });
      return;
    }

    let active = true;
    calendarApi.events(from, to).then((events) => {
      cache.set(key, events);
      if (active) setLoaded({ range, events });
    });
    return () => {
      active = false;
    };
  }, [key]);

  const cached = cache.get(key);
  if (cached) return cached;
  return loaded?.range === range ? loaded.events : null;
}

export function minutesOf(value: string) {
  const [hours, minutes] = value.slice(11, 16).split(":").map(Number);
  return hours * 60 + minutes;
}

export function eventsOn(
  events: CalendarEvent[],
  day: Date,
  categories: Map<string, CalendarCategory>,
  showHidden: boolean,
) {
  const key = formatDay(day);
  return events
    .filter(
      (event) =>
        event.start.startsWith(key) &&
        event.categoryIds.some((id) => categories.has(id)) &&
        (showHidden || event.mark !== "hidden"),
    )
    .sort((a, b) => a.start.localeCompare(b.start));
}

export function layoutDay(events: CalendarEvent[]) {
  const placed: PlacedEvent[] = [];
  let cluster: PlacedEvent[] = [];
  let clusterEnd = "";
  const laneEnds: string[] = [];

  function closeCluster() {
    for (const item of cluster) item.lanes = laneEnds.length;
    cluster = [];
    laneEnds.length = 0;
  }

  for (const event of events) {
    if (cluster.length > 0 && event.start >= clusterEnd) closeCluster();

    let lane = laneEnds.findIndex((end) => end <= event.start);
    if (lane === -1) {
      lane = laneEnds.length;
      laneEnds.push(event.end);
    } else {
      laneEnds[lane] = event.end;
    }

    const item = { event, lane, lanes: 1 };
    cluster.push(item);
    placed.push(item);
    if (cluster.length === 1 || event.end > clusterEnd) clusterEnd = event.end;
  }
  closeCluster();

  return placed;
}

// eventColor is the color of the first category of the event that is shown.
export function eventColor(
  event: CalendarEvent,
  categories: Map<string, CalendarCategory>,
) {
  for (const id of event.categoryIds) {
    const category = categories.get(id);
    if (category) return category.color;
  }
  return "overlay2";
}
