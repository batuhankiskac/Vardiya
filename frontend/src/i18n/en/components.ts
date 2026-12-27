import type { Messages } from "../types";
import type trComponents from "../tr/components";

export default {
  palette: {
    title: "Command palette",
    placeholder: "Search commands, screens or jobs…",
    empty: "No matches. Try another word, or type two letters of a job title.",
    run: "run",
    navigate: "move",
    group: { screens: "Screens", actions: "Actions", views: "Views", jobs: "Jobs" },
  },
  match: { approx: "Approximate fit", score: "Match score" },
  shortcuts: {
    title: "Keyboard shortcuts",
    general: "General",
    palette: "Command palette",
    thisList: "This shortcut list",
    switchScreen: "Switch screens (in menu order)",
    closeWindow: "Close a dialog or the palette",
    inbox: "Inbox",
    nextJob: "Next job",
    prevJob: "Previous job",
    search: "Search",
    save: "Save / unsave",
    hide: "Hide / restore",
    openInBrowser: "Open the job in the browser",
    paletteGroup: "Command palette",
    moveResults: "Move through results",
    runSelected: "Run the selected item",
    close: "Close",
  },
  status: {
    fetchingYouthall: "Fetching Youthall {done}/{total}",
    fetching: "Fetching jobs {done}/{total}",
    extracting: "Extracting {done}/{total}",
    extractDone: "Extraction finished: {done} done",
    errors: { one: "{count} error", other: "{count} errors" },
    scoring: "Scoring {done}/{total}",
    matching: "Matching…",
    ready: "Ready",
  },
  typstInstall: {
    intro: "Saving the CV as a PDF needs a free tool called Typst.",
    button: "Install the PDF tool (about {size} MB)",
    busy: "Installing…",
    manual: "Install it yourself instead",
  },
} satisfies Messages<typeof trComponents>;
