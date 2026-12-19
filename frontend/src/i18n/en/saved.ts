import type { Messages } from "../types";
import type trSaved from "../tr/saved";

export default {
  nav: {
    rename: "Rename",
    renameTitle: "Rename view",
    newSince: { one: "{count} new job since you last looked", other: "{count} new jobs since you last looked" },
  },
  name: {
    placeholder: "E.g. Ankara sales jobs",
  },
  delete: {
    title: "Delete view",
    confirm: "Delete the view “{name}”? Jobs are not deleted, only the saved filter goes.",
  },
} satisfies Messages<typeof trSaved>;
