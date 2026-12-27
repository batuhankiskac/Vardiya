import { model } from "../../lib/api";

/** "Save" is a triage mark: a job the user is preparing or applied to is past it. */
export const canSave = (s: string) => ([model.UserState.StateNew, model.UserState.StateSaved, model.UserState.StateHidden] as string[]).includes(s);
