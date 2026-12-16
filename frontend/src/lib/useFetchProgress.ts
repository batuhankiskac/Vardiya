import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { CollectProgress, SourceService, model } from "./api";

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
  useEffect(() => {
    let alive = true;
    SourceService.Progress().then((p) => alive && setProgress(p));
    const off = Events.On(CollectProgress, (ev) => setProgress(ev.data));
    return () => {
      alive = false;
      off();
    };
  }, []);
  return progress;
}
