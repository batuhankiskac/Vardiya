// English dictionary. Each namespace file is checked against its Turkish twin with `satisfies Messages<...>`.
import type { Messages } from "../types";
import type { Dict } from "../tr";
import common from "./common";
import app from "./app";
import components from "./components";
import labels from "./labels";
import settings from "./settings";
import onboarding from "./onboarding";
import applications from "./applications";
import inbox from "./inbox";
import insights from "./insights";
import profile from "./profile";
import programs from "./programs";
import saved from "./saved";
import sources from "./sources";
import today from "./today";
import tracker from "./tracker";

export const en = {
  common,
  app,
  components,
  labels,
  settings,
  onboarding,
  applications,
  inbox,
  insights,
  profile,
  programs,
  saved,
  sources,
  today,
  tracker,
} satisfies Messages<Dict>;
