import { useEffect, useState } from "react";
import { JobService } from "../../lib/api";
import { defaultFilter } from "../saved/viewFilter";

/** Whether the unfiltered pool has jobs; asked only while askPool is true. */
export function usePoolHasJobs(askPool: boolean) {
  const [poolHasJobs, setPoolHasJobs] = useState(false);
  useEffect(() => {
    if (!askPool) return;
    let alive = true;
    JobService.ListJobs(defaultFilter(), { offset: 0, limit: 1 })
      .then((r) => alive && setPoolHasJobs(r.total > 0))
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [askPool]);
  return poolHasJobs;
}
