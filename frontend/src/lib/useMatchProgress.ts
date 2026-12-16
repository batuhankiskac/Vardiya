import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { MatchProgress, MatchService, model } from "./api";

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
  useEffect(() => {
    let alive = true;
    MatchService.Progress().then((p) => alive && setProgress(p));
    const off = Events.On(MatchProgress, (ev) => setProgress(ev.data));
    return () => {
      alive = false;
      off();
    };
  }, []);
  return progress;
}
