import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { PipelineProgress, PipelineService, model } from "./api";
import { useLatestRequest } from "./useLatestRequest";

const idle: model.PipelineProgress = {
  active: false,
  pending: 0,
  running: 0,
  done: 0,
  failed: 0,
  total: 0,
  lastError: "",
  current: "",
  retrying: 0,
  stoppable: 0,
  stopped: false,
};

/** Live state of the extraction queue ("pipeline:progress" event). */
export function usePipelineProgress(): model.PipelineProgress {
  const [progress, setProgress] = useState<model.PipelineProgress>(idle);
  const req = useLatestRequest();
  useEffect(() => {
    // The seed claims a turn: an event that arrives while it is in flight
    // invalidates it, so a stale snapshot never overwrites newer event data.
    const isSeed = req.begin();
    PipelineService.Progress()
      .then((p) => isSeed() && setProgress(p))
      .catch(() => {}); // the event feed keeps the state live; a failed seed is not fatal
    const off = Events.On(PipelineProgress, (ev) => {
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
