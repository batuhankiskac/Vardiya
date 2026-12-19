/** Word-level diff between the master fact text and the CV bullet. */
export interface DiffPart {
  text: string;
  kind: "same" | "add" | "del";
}

export function wordDiff(a: string, b: string): DiffPart[] {
  const x = a.split(/\s+/).filter(Boolean);
  const y = b.split(/\s+/).filter(Boolean);
  const n = x.length;
  const m = y.length;
  // Longest common subsequence table (bullets are short).
  const t: number[][] = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      t[i][j] = norm(x[i]) === norm(y[j]) ? t[i + 1][j + 1] + 1 : Math.max(t[i + 1][j], t[i][j + 1]);
    }
  }
  const out: DiffPart[] = [];
  const push = (text: string, kind: DiffPart["kind"]) => {
    const last = out[out.length - 1];
    if (last && last.kind === kind) last.text += " " + text;
    else out.push({ text, kind });
  };
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (norm(x[i]) === norm(y[j])) {
      push(y[j], "same");
      i++;
      j++;
    } else if (t[i + 1][j] >= t[i][j + 1]) {
      push(x[i++], "del");
    } else {
      push(y[j++], "add");
    }
  }
  while (i < n) push(x[i++], "del");
  while (j < m) push(y[j++], "add");
  return out;
}

// Posting/profile text is mostly Turkish: fold case with Turkish rules regardless of the UI language.
const norm = (s: string) => s.toLocaleLowerCase("tr").replace(/[.,;:!?]+$/g, "");
