import type { Messages } from "../types";
import type trApp from "../tr/app";

export default {
  nav: {
    today: "Today",
    inbox: "Inbox",
    applications: "Applications",
    tracker: "Tracker",
    programs: "Programs",
    insights: "Insights",
    profile: "Profile",
    sources: "Sources",
    settings: "Settings",
  },
  navLabel: "Screens",
  confirmWizard: "Your profile has unsaved changes. The setup wizard discards them. Continue?",
  themeToast: "Theme: {theme}",
  fetchStarted: "Fetching jobs…",
  profileLoadError: "Profile could not be loaded: {error}",
  palette: {
    goToScreen: "Go to screen",
    viewCount: { one: "{count} job", other: "{count} jobs" },
    viewCountNew: { one: "{count} job, {new} new", other: "{count} jobs, {new} new" },
  },
  keywords: {
    today: "today summary dashboard autopilot weekly bugün",
    inbox: "jobs postings inbox ilanlar",
    settings: "settings provider data backup language dil ayarlar",
  },
  actions: {
    fetch: { label: "Fetch all", hint: "Fetch jobs from every source", keywords: "fetch refresh update" },
    match: { label: "Match", hint: "Score the listed jobs against your profile", keywords: "score fit match" },
    extract: { label: "Extract", hint: "Extract the fields of the listed jobs", keywords: "extract parse" },
    url: { label: "Add by URL", hint: "Add a job by its address", keywords: "link url address add" },
    email: { label: "Add from email", hint: "Add jobs from job-alert emails (.eml/.mbox, IMAP)", keywords: "email mail alert linkedin kariyer indeed glassdoor youthall eml mbox imap" },
    save: { label: "Save filter as a view", hint: "Adds it to the side menu", keywords: "saved search smart view" },
    search: { label: "Search jobs", hint: "Go to the search box" },
    theme: { label: "Change theme", hint: "System / light / dark", keywords: "dark light theme" },
    backup: { label: "Back up and data settings", hint: "Settings, Data section", keywords: "export backup reset" },
    wizard: { label: "Open the setup wizard", keywords: "onboarding setup start" },
    help: { label: "Show keyboard shortcuts", keywords: "help shortcuts" },
  },
  rail: {
    fetching: "Fetching {done}/{total}",
    version: "Version",
    versionN: "Version {version}",
    localData: "Local data",
    expand: "Expand menu",
    collapse: "Collapse menu",
  },
} satisfies Messages<typeof trApp>;
