import { Stat } from "../block";
import {
  averageGrade,
  earnedECTS,
  formatAverage,
  formatECTS,
  type Grade,
} from "../../lib/grades";

export function GradeSummary({ modules }: { modules: Grade[] }) {
  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4">
      <Stat label="Average grade" value={formatAverage(averageGrade(modules))} />
      <Stat label="ECTS" value={formatECTS(earnedECTS(modules))} />
      <Stat label="Modules" value={String(modules.length)} />
    </div>
  );
}
