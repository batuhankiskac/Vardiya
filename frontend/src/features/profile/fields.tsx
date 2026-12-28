import { useEffect, useRef, useState, type ReactNode } from "react";
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";
import { Button } from "../../components/ui/button";
import { DecimalInput } from "../../components/ui/decimal-input";
import { Input } from "../../components/ui/input";
import { fmtRegion, useT } from "../../i18n";
import { cn } from "../../lib/cn";

/** Small building blocks of the structured profile editor. */

/** The home country as a two-letter code or a name, with the country a code stands for. */
export function CountryField({ label, hint, value, onChange, className }: { label: string; hint?: string; value: string; onChange: (v: string) => void; className?: string }) {
  const code = value.trim().toUpperCase();
  const name = code.length === 2 ? fmtRegion(code) : "";
  return (
    <Field className={className} label={label} hint={[name !== code && name, hint].filter(Boolean).join(" · ") || undefined}>
      <Input value={value} placeholder="TR" spellCheck={false} onChange={(e) => onChange(e.target.value)} />
    </Field>
  );
}

export function Field({ label, hint, children, className }: { label: string; hint?: string; children: ReactNode; className?: string }) {
  return (
    <label className={cn("flex min-w-0 flex-col gap-1", className)}>
      <span className="text-[12px] text-muted">{label}</span>
      {children}
      {hint && <span className="text-[12px] text-subtle">{hint}</span>}
    </label>
  );
}

export function TextArea({ className, ...props }: React.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      className={cn(
        "w-full resize-y rounded-sm border border-grid-strong/70 bg-field px-2 py-1.5 text-[13px] text-fg select-text",
        "placeholder:text-subtle focus:border-lacivert",
        className,
      )}
      {...props}
    />
  );
}

/** Comma separated list input; commits on blur so typing a comma never eats text. */
export function TagsInput({ value, onChange, placeholder }: { value: string[] | null; onChange: (v: string[]) => void; placeholder?: string }) {
  const joined = (value ?? []).join(", ");
  const [text, setText] = useState(joined);
  // The list follows every key, so Save sees it at once; the typed text ("a, " on
  // the way to "a, b") stays until the field is left.
  useEffect(() => setText((cur) => (splitTags(cur).join(", ") === joined ? cur : joined)), [joined]);
  return (
    <Input
      value={text}
      placeholder={placeholder}
      spellCheck={false}
      onChange={(e) => {
        setText(e.target.value);
        const next = splitTags(e.target.value);
        if (next.join(", ") !== joined) onChange(next);
      }}
      onKeyDown={(e) => {
        // Enter ends an entry like the comma does.
        if (e.key !== "Enter" || e.nativeEvent.isComposing || !text.trim() || text.trimEnd().endsWith(",")) return;
        e.preventDefault();
        setText(text.trimEnd() + ", ");
      }}
      onBlur={() => setText(joined)}
    />
  );
}

function splitTags(text: string): string[] {
  return text
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

/** Number input that keeps "" while empty (so clearing a field is possible). Without a step it takes whole numbers: Go refuses 2.5 for those fields. */
export function NumberInput({ value, onChange, step, min, max, placeholder }: { value: number; onChange: (v: number) => void; step?: number; min?: number; max?: number; placeholder?: string }) {
  // The typed text is kept as is: "3.0" on the way to "3.05" is the number 3, and
  // writing that back would eat the decimals.
  const [text, setText] = useState(value ? String(value) : "");
  useEffect(() => setText((cur) => (Number(cur) === value ? cur : value ? String(value) : "")), [value]);
  if (step !== undefined) {
    return (
      <DecimalInput
        value={text}
        placeholder={placeholder}
        onChange={(v) => {
          setText(v);
          onChange(Number(v) || 0);
        }}
      />
    );
  }
  return (
    <Input
      type="number"
      value={text}
      min={min}
      max={max}
      placeholder={placeholder}
      onChange={(e) => {
        const typed = e.target.value === "" ? 0 : Number(e.target.value);
        const n = Math.round(typed);
        setText(n === typed ? e.target.value : String(n));
        onChange(n);
      }}
    />
  );
}

/**
 * A move to the first or last place disables the pressed arrow and a deletion
 * removes the pressed button: the keyboard focus would fall to the page. It goes
 * to the other arrow, or to the entry that took the place of the deleted one.
 */
export function keepFocus(bar: HTMLElement) {
  const section = bar.closest("section, [data-entries]");
  const bars = [...(section?.querySelectorAll<HTMLElement>("[data-toolbar]") ?? [])];
  const at = bars.indexOf(bar);
  requestAnimationFrame(() => {
    if (document.activeElement && document.activeElement !== document.body) return;
    if (bar.isConnected) return bar.querySelector<HTMLButtonElement>("button:enabled")?.focus();
    const next = [...bars.slice(at + 1), ...bars.slice(0, Math.max(at, 0)).reverse()].find((b) => b.isConnected);
    (next?.querySelector<HTMLButtonElement>("button:last-child") ?? section?.querySelector<HTMLButtonElement>(":scope > button"))?.focus();
  });
}

export function Toolbar({ index, count, onMove, onRemove }: { index: number; count: number; onMove: (delta: number) => void; onRemove: () => void }) {
  const t = useT();
  const bar = useRef<HTMLSpanElement>(null);
  const move = (delta: number) => {
    if (bar.current) keepFocus(bar.current);
    onMove(delta);
  };
  const remove = () => {
    if (bar.current) keepFocus(bar.current);
    onRemove();
  };
  return (
    <span ref={bar} data-toolbar className="flex shrink-0 items-center">
      <Button size="icon" variant="ghost" className="h-6 w-6" disabled={index === 0} onClick={() => move(-1)} title={t("profile.fields.moveUp")}>
        <ArrowUp size={13} />
      </Button>
      <Button size="icon" variant="ghost" className="h-6 w-6" disabled={index >= count - 1} onClick={() => move(1)} title={t("profile.fields.moveDown")}>
        <ArrowDown size={13} />
      </Button>
      <Button size="icon" variant="ghost" className="h-6 w-6 hover:text-danger" onClick={remove} title={t("common.delete")}>
        <Trash2 size={13} />
      </Button>
    </span>
  );
}

export function IdTag({ id }: { id: string }) {
  const t = useT();
  if (!id) return <span className="text-[12px] text-subtle">{t("profile.fields.newRecord")}</span>;
  return <code className="selectable rounded-xs bg-hover px-1 text-[12px] text-muted">{id}</code>;
}

/** Reorder helper: returns a copy of list with the item moved by delta. */
export function moved<T>(list: T[], i: number, delta: number): T[] {
  const j = i + delta;
  if (j < 0 || j >= list.length) return list;
  const next = list.slice();
  [next[i], next[j]] = [next[j], next[i]];
  return next;
}

interface CardListProps<T> {
  title: string;
  items: T[];
  onChange: (items: T[]) => void;
  empty: () => T;
  addLabel: string;
  heading: (item: T) => string;
  idOf: (item: T) => string;
  render: (item: T, update: (patch: Partial<T>) => void) => ReactNode;
}

/** A list of cards with add / remove / reorder; the generic spine of every section. */
export function CardList<T>({ title, items, onChange, empty, addLabel, heading, idOf, render }: CardListProps<T>) {
  const t = useT();
  return (
    <section className="mt-5 first:mt-0">
      <h2 className="mb-2 text-[18px] font-bold">{title}</h2>
      <div className="space-y-3">
        {items.length === 0 && <p className="text-[13px] text-muted">{t("profile.fields.empty")}</p>}
        {items.map((it, i) => (
          <div key={idOf(it) || `new-${i}`} className="border-t border-grid">
            <div className="flex items-center gap-2 py-1.5">
              <span className="min-w-0 flex-1 truncate text-[13px] font-semibold">{heading(it) || t("profile.fields.unnamed")}</span>
              <IdTag id={idOf(it)} />
              <Toolbar index={i} count={items.length} onMove={(d) => onChange(moved(items, i, d))} onRemove={() => onChange(items.filter((_, k) => k !== i))} />
            </div>
            <div className="pb-3">{render(it, (patch) => onChange(items.map((x, k) => (k === i ? { ...x, ...patch } : x))))}</div>
          </div>
        ))}
      </div>
      <Button size="sm" variant="outline" className="mt-2" onClick={() => onChange([...items, empty()])}>
        <Plus size={12} />
        {addLabel}
      </Button>
    </section>
  );
}
