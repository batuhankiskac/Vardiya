import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { PipelineProgress, PipelineService, model } from "./api";

const idle: model.PipelineProgress = {
  active: false,
  pending: 0,
  running: 0,
  done: 0,
  failed: 0,
  total: 0,
  lastError: "",
  current: "",
};

/** Live state of the extraction queue ("pipeline:progress" event). */
export function usePipelineProgress(): model.PipelineProgress {
  const [progress, setProgress] = useState<model.PipelineProgress>(idle);
  useEffect(() => {
    let alive = true;
    PipelineService.Progress().then((p) => alive && setProgress(p));
    const off = Events.On(PipelineProgress, (ev) => setProgress(ev.data));
    return () => {
      alive = false;
      off();
    };
  }, []);
  return progress;
}
