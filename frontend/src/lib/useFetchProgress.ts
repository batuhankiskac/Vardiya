import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { CollectProgress, SourceService, model } from "./api";
import { useLatestRequest } from "./useLatestRequest";

const idle: model.FetchProgress = {
  running: false,
  total: 0,
  done: 0,
  failed: 0,
  current: "",
  jobsSeen: 0,
  newJobs: 0,
  lastError: "",
  startedAt: "",
  finishedAt: "",
};

/**
 * Live state of the collector. Seeds from SourceService.Progress (a run may
 * already be going, e.g. the first-launch fetch) and then follows the
 * "collect:progress" event.
 */
export function useFetchProgress(): model.FetchProgress {
  const [progress, setProgress] = useState<model.FetchProgress>(idle);
  const req = useLatestRequest();
  useEffect(() => {
    // The seed claims a turn: an event that arrives while it is in flight
    // invalidates it, so a stale snapshot never overwrites newer event data.
    const isSeed = req.begin();
    SourceService.Progress()
      .then((p) => isSeed() && setProgress(p))
      .catch(() => {}); // the event feed keeps the state live; a failed seed is not fatal
    const off = Events.On(CollectProgress, (ev) => {
      req.invalidate();
      setProgress(ev.data);
    });
    return () => {
      req.invalidate();
      off();
    };
  }, [req]);
  return progress;
}
