# Vardiya UI pass — design plan

## Subject, audience, job
Vardiya ("shift") is a desktop tool for a Turkish CS student hunting internships and new-grad jobs. One user, daily use, dense data
(hundreds of postings, scores, deadlines). Primary job: in a few minutes each day, see what is new and worth acting on, act, and know
what is due. The current UI is the generic "SaaS card kit" on near-black with a purple accent: identical rounded cards, same borders,
middle-dot meta strings, a monospace-ish feel. It works but has no identity.

## Concept: the shift roster
Shift work runs on a roster (vardiya çizelgesi): a grid of time against people, a hi-vis vest, a punch clock. Vardiya borrows that
vocabulary: time runs left to right, things sit on a grid, and the one bright colour is the hi-vis yellow, used only for "this needs you"
(match strength, the now-line, keyboard focus). Everything else is quiet ink on cool paper (light) or ink-blue night shift (dark).

## Colour tokens (both themes, follow system, existing toggle stays)
| token | light | dark | use |
|---|---|---|---|
| paper (bg) | #ECEEF1 | #141A23 | app background (blue-tinted, never neutral #111) |
| sheet (surface) | #F8F9FA | #1B2330 | panels, list, detail |
| ink (text) | #1B2433 | #E4E8EE | text; muted = ink at 62% |
| grid (rules) | #CDD2DA | #2A3341 | grid lines, borders, row separators |
| lacivert (action) | #2B4C7E | #8DB0E6 | links, primary buttons, selected nav |
| hi-vis (signal) | #F2C230 | #F2C230 | match bar fill, now-line, focus ring; never body text on light |
| ok / risk | #2F7D5B / #B3412F | #5DBB8E / #E07A68 | status only |
Contrast: ink on paper/sheet ≥ 12:1; hi-vis only as fill/outline next to ink text (text on yellow = #1B2433).
Not terracotta, not acid green, not cream.

## Type
One family: **Schibsted Grotesk** (variable 400–800, Latin Extended so İ ı ş ğ ç ö ü are designed, bundled locally via
@fontsource-variable/schibsted-grotesk — no CDN, it is a desktop app). Tabular figures (`font-variant-numeric: tabular-nums`) for
scores, counts, dates. No monospace for labels.
Scale (px): 12 meta · 13 body-dense (lists) · 15 body (detail text, line-height 1.55, max ~72ch) · 18 section · 24 screen title · 34 the
one big figure on Bugün. Weights: 400 body, 600 labels/buttons, 750 titles. Sentence case everywhere; no ALL-CAPS labels, no eyebrow
labels above headings, no "A · B · C" meta strings (use spacing/columns or a small grid of label/value instead), no "→" on buttons.

## Layout
```
┌────┬──────────────────────────────────────────────────────────┐
│rail│ Screen title (24)            actions (right aligned)       │
│    ├───────────────┬──────────────────────────────────────────┤
│ ●  │ list (13px,    │ detail sheet (15px, 72ch)                 │
│ ○  │ rows on grid,  │  title / company                          │
│ ○  │ left edge =    │  ▮▮▮▮▮▯▯▯ match bar (hi-vis, segmented)    │
│    │ match bar)     │  facts as label/value grid                │
└────┴───────────────┴──────────────────────────────────────────┘
```
- Sidebar becomes a narrower rail (icon + label, ~180px, collapsible to icons). Selected item: lacivert text + a 3px hi-vis tick on the
  left edge (the punch-card notch). Version/footer text quiet, no middle dots.
- **Bugün = the day's roster**, not a stack of cards: rows grouped under plain headings ("Yeni ve uygun", "Bu hafta son gün",
  "Açılacak programlar", "Otomatik pilot"), each row = time/date column (tabular) | what | action. The single big figure (34px) is the
  count of new fitting jobs; nothing else gets that size.
- Inbox list rows: no card boxes; separated by grid rules; a 4px vertical match bar at the row's left edge, filled with hi-vis in
  proportion to score (empty outline if unscored). Facets/filters in a toolbar, not in boxed cards.
- Takip kanban: columns are roster lanes separated by vertical grid lines, column header = name + count; job tiles are flat sheet
  blocks with a 2px radius, no shadow.
- Programlar Gantt: month grid on grid colour, estimated windows hatched, verified solid lacivert, today = hi-vis now-line.
- Radius hierarchy: 2px inputs/badges/tiles, 6px panels/dialogs, 0 on rows. Shadows only on popovers, dialogs, the palette.
- Left-aligned text throughout; numbers right-aligned in columns.

## Principles
1. The hi-vis yellow means "needs you". If something yellow does not need the user, it is the wrong colour.
2. Grid over boxes: structure comes from rules and alignment, not from wrapping everything in cards.
3. One memorable thing: the segmented match bar (list edge + detail). Everything else is quiet.
4. Motion only on response: the detail match bar fills once when a job opens (200 ms, off under prefers-reduced-motion); dialogs/palette
   fade+scale 120 ms. No entrance animations on sections, no hover lifts.
5. Words: plain Turkish, sentence case, verbs on buttons ("Başvuru hazırla", "Kaydet"), empty states say what to do next, errors say
   what happened and how to fix it, never apologise.
6. Quality floor: visible keyboard focus (2px hi-vis outline + 1px ink inner), both themes, min window 1024×680 usable, Cmd/Ctrl+K and
   number shortcuts unchanged, Turkish glyphs checked (İstanbul, Şişecam, Ağustos).

## Review against defaults
- Card kit → replaced by grid rows/lanes (changed).
- Near-black + single bright accent → dark theme is blue-tinted ink with a yellow that carries meaning, and the light theme is primary
  quality, not an afterthought; kept, justified by the hi-vis vest/roster subject.
- Middle-dot meta strings, caps eyebrows, mono labels → explicitly banned above (current UI has them; remove).
