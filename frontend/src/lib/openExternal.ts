import { SystemService } from "./api";
import { errText } from "./errors";
import { toast } from "./toast";

/** Opens a link in the system browser and says so when that fails. */
export function openExternal(url: string): void {
  if (url) SystemService.OpenURL(url).catch((e) => toast(errText(e), "error"));
}
