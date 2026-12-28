/** User states of a job that has been applied to. */
const applied = ["applied", "interview", "offer", "rejected"];
const notYet = ["new", "saved", "preparing"];

/**
 * The status to show for a package. It has its own, but the job may have been
 * moved in the tracker or by an answer in the mailbox: "Draft" on a job the user
 * has applied to, or "Applied" on one that was taken back, contradicts that.
 */
export function shownStatus(status: string, userState?: string): string {
  if (userState && applied.includes(userState)) return "applied";
  if (status === "applied" && userState && notYet.includes(userState)) return "ready";
  return status;
}
