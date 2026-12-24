import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { MatchProgress, MatchService, model } from "./api";
import { useLatestRequest } from "./useLatestRequest";

const idle: model.MatchProgress = {
  active: false,
  phase: "",
  total: 0,
  done: 0,
  reranked: 0,
  toRerank: 0,
  failed: 0,
  current: "",
  lastError: "",
  summary: "",
};

/** Live state of a matching run ("match:progress" event). */
export function useMatchProgress(): model.MatchProgress {
  const [progress, setProgress] = useState<model.MatchProgress>(idle);
  const req = useLatestRequest();
  useEffect(() => {
    // The seed claims a turn: an event that arrives while it is in flight
    // invalidates it, so a stale snapshot never overwrites newer event data.
    const isSeed = req.begin();
    MatchService.Progress()
      .then((p) => isSeed() && setProgress(p))
      .catch(() => {}); // the event feed keeps the state live; a failed seed is not fatal
    const off = Events.On(MatchProgress, (ev) => {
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
