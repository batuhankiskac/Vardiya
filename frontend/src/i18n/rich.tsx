import { Fragment, type ReactNode } from "react";
import { interpolate, rawMessage, type MessageKey } from "./index";

/**
 * t() for messages that embed elements (bold counts, links, inline code):
 * the message keeps `{name}` placeholders and the caller passes nodes.
 * String/number values are interpolated as in t(); element values are
 * spliced in. Pass `count` to choose the plural form when the count itself
 * is rendered as an element.
 * @example tRich("onboarding.fetch.newJobs", { n: <span className="num">{fmtNumber(n)}</span> }, n)
 */
export function tRich(key: MessageKey, nodes: Record<string, ReactNode>, count?: number): ReactNode {
  const plain: Record<string, string | number> = {};
  for (const [k, v] of Object.entries(nodes)) if (typeof v === "string" || typeof v === "number") plain[k] = v;
  if (count !== undefined && !("count" in nodes)) plain.count = count;
  const n = count ?? (typeof nodes.count === "number" ? nodes.count : 0);
  const msg = interpolate(rawMessage(key, n), plain);
  return msg.split(/(\{\w+\})/g).map((p, i) => {
    const m = /^\{(\w+)\}$/.exec(p);
    return <Fragment key={i}>{m && m[1] in nodes ? nodes[m[1]] : p}</Fragment>;
  });
}
