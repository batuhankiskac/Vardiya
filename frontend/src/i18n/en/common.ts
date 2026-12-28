import type { Messages } from "../types";
import type trCommon from "../tr/common";

export default {
  sortBy: "Sort by",
  whichJobs: "Which jobs",
  kind: "Type",
  remindMe: "When to remind",
  add: "Add",
  apply: "Apply",
  cancel: "Cancel",
  close: "Close",
  continue: "Continue",
  copy: "Copy",
  copied: "Copied",
  delete: "Delete",
  loading: "Loading…",
  open: "Open",
  save: "Save",
  saved: "Saved",
  time: {
    justNow: "just now",
    seconds: "{n} s",
  },
  age: {
    now: "now",
    minutes: "{n} min",
    hours: "{n} h",
    days: "{n} d",
    months: "{n} mo",
    years: "{n} y",
  },
  toast: {
    clipped: "Added from the browser: {title}",
    clippedAgain: "Already in the pool, updated: {title}",
    fetchDone: { one: "Fetch finished: {count} new job", other: "Fetch finished: {count} new jobs" },
    fetchFailedSources: { one: ", {count} source failed", other: ", {count} sources failed" },
    errorsSuffix: { one: ", {count} error", other: ", {count} errors" },
    extractStopped: { one: "Extraction stopped, {count} done", other: "Extraction stopped, {count} done" },
    extractDone: { one: "Extraction finished: {count} job", other: "Extraction finished: {count} jobs" },
    matchDone: "Matching finished",
  },
} satisfies Messages<typeof trCommon>;
