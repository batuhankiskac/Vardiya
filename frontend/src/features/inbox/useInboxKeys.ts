import { useEffect, type RefObject } from "react";
import { JobService, model } from "../../lib/api";
import { topDialog } from "../../components/ui/dialog";
import { isTyping } from "../../lib/dom";
import { canSave } from "./state";
import { openExternal } from "../../lib/openExternal";

interface Args {
  active: boolean;
  move: (delta: number) => void;
  selected: model.JobSummary | null;
  setState: (id: number, state: model.UserState | null) => void;
  searchRef: RefObject<HTMLInputElement>;
}

/** The inbox's keyboard shortcuts, bound while the screen is shown. */
export function useInboxKeys({ active, move, selected, setState, searchRef }: Args) {
  useEffect(() => {
    if (!active) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      // An open dialog covers the list: its keys must not hide, save or open the job below.
      if (topDialog()) return;
      if (isTyping(e)) {
        if (e.key === "Escape" || (e.key === "Enter" && e.target === searchRef.current)) {
          (e.target as HTMLElement).blur();
        }
        // Arrow keys still move through results while searching.
        if (e.target === searchRef.current && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
          e.preventDefault();
          move(e.key === "ArrowDown" ? 1 : -1);
        }
        return;
      }
      switch (e.key) {
        case "j":
        case "ArrowDown":
          e.preventDefault();
          move(1);
          break;
        case "k":
        case "ArrowUp":
          e.preventDefault();
          move(-1);
          break;
        case "/":
          e.preventDefault();
          searchRef.current?.focus();
          searchRef.current?.select();
          break;
        case "s":
          if (!e.repeat && selected && canSave(selected.userState)) setState(selected.id, selected.userState === "saved" ? model.UserState.StateNew : model.UserState.StateSaved);
          break;
        case "h":
          if (!e.repeat && selected) setState(selected.id, selected.userState === "hidden" ? null : model.UserState.StateHidden);
          break;
        case "o":
        case "Enter":
          // Enter on a focused control is meant for that control.
          if (e.key === "Enter" && (e.target as HTMLElement).closest?.("button, a, input, summary, [role=button]")) break;
          if (selected) JobService.GetJob(selected.id).then((j) => openExternal(j.url));
          break;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [active, move, selected, setState]);
}
