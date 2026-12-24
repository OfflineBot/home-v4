import type { ReactNode } from "react";
import { Link } from "react-router";
import { Icon } from "../icons";
import { primaryButtonClass } from "../setting-row";
import {
  calendarHref,
  calendarViews,
  isoWeek,
  periodTitle,
  shortPeriodTitle,
  shiftDate,
  type CalendarView,
} from "../../lib/calendar";

export const controlClass =
  "grid h-9 shrink-0 place-items-center rounded-md border border-ui-border bg-ui-field text-sm text-ui-fg outline-none transition-colors hover:bg-ui-hover focus-visible:ring-2 focus-visible:ring-ui-ring motion-reduce:transition-none";

type CalendarToolbarProps = {
  view: CalendarView;
  date: Date;
  filter: ReactNode;
  onCreate: () => void;
};

export function CalendarToolbar({
  view,
  date,
  filter,
  onCreate,
}: CalendarToolbarProps) {
  // Two fixed rows on a phone, one row from md on. Nothing in it depends on
  // how long the title is, so paging through weeks never moves a button.
  return (
    <div className="flex flex-col gap-2 md:flex-row md:items-center md:gap-3">
      <div className="hidden min-w-0 items-baseline gap-2.5 md:mr-auto md:flex">
        <h2 className="truncate text-lg font-semibold text-ui-fg tabular-nums">
          {periodTitle(view, date)}
        </h2>
        {view === "week" && (
          <span className="shrink-0 text-sm text-ui-fg-muted tabular-nums">
            Week {isoWeek(date)}
          </span>
        )}
      </div>

      <div className="flex min-w-0 items-center gap-1.5">
        <Link
          to={calendarHref(view, shiftDate(view, date, -1))}
          preventScrollReset
          aria-label={`Previous ${view}`}
          className={`${controlClass} w-9`}
        >
          <Icon name="chevron" className="size-4 rotate-180" />
        </Link>
        <Link
          to={calendarHref(view)}
          preventScrollReset
          className={`${controlClass} px-3`}
        >
          Today
        </Link>
        <Link
          to={calendarHref(view, shiftDate(view, date, 1))}
          preventScrollReset
          aria-label={`Next ${view}`}
          className={`${controlClass} w-9`}
        >
          <Icon name="chevron" className="size-4" />
        </Link>
        <h2 className="ml-auto min-w-0 truncate text-base font-semibold text-ui-fg tabular-nums md:hidden">
          {shortPeriodTitle(view, date)}
        </h2>
      </div>

      <div className="flex items-center gap-1.5">
        <nav
          aria-label="Calendar view"
          className="inline-flex rounded-md border border-ui-border bg-ui-field p-0.5"
        >
          {calendarViews.map((item) => {
            const active = item.value === view;

            return (
              <Link
                key={item.value}
                to={calendarHref(item.value, date)}
                preventScrollReset
                aria-current={active ? "page" : undefined}
                className={`grid h-8 place-items-center rounded px-3 text-sm outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ui-ring motion-reduce:transition-none ${
                  active
                    ? "bg-[color-mix(in_oklab,var(--accent)_18%,transparent)] font-medium text-[var(--accent-fg)]"
                    : "text-ui-fg-muted hover:text-ui-fg"
                }`}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="ml-auto flex items-center gap-1.5 md:ml-0">
          {filter}

          <button
            type="button"
            onClick={onCreate}
            aria-label="New event"
            className={`${primaryButtonClass} inline-flex items-center gap-1.5 max-md:w-9 max-md:justify-center max-md:px-0`}
          >
            <Icon name="plus" className="size-4" />
            <span className="max-md:hidden">New event</span>
          </button>
        </div>
      </div>
    </div>
  );
}
