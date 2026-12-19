import { useEffect } from "react";
import { Events } from "@wailsio/runtime";
import { RemindOpen, type RemindOpenData } from "../../lib/api";

/** Opens the job a clicked reminder notification is about ("remind:open" event, emitted by Go). */
export function useRemindOpen(onOpen: (job: RemindOpenData) => void): void {
  useEffect(() => {
    const off = Events.On(RemindOpen, (ev) => onOpen(ev.data));
    return () => off();
  }, [onOpen]);
}
