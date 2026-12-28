# Vardiya UI pass — design plan

## Subject, audience, job
Vardiya ("shift") is a desktop tool for anyone in Turkey searching for a job, in any profession and at any career stage. One user per install, daily use, dense data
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
@fontsource-variable/schibsted-grotesk — no CDN, it is a desktop app). Its ₺ is the old Italian lira sign, so that one glyph comes from Inter (`src/assets/fonts/lira.woff2`). Tabular figures (`font-variant-numeric: tabular-nums`) for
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

## Decisions during build
- **Surface mapping.** The working area (lists, detail, settings) is *sheet*; *paper* is the recessed ground: rail, toolbars,
  filter column, status bar, palette footer. Old role names (`bg`, `panel`, `accent`, `danger`…) stay as aliases of the roster
  tokens in `@theme`, so every utility reads one palette; new code uses `paper/sheet/ink/grid/lacivert/hivis/ok/risk`.
- **Extra tokens the plan left open.** `ink-muted` is a solid ~70% ink (#545C6A light, #9BA2AD dark) instead of 62% so muted meta
  text stays ≥ 4.5:1 on paper; `ink-subtle` (#6A7280 / #858D9A) is only for low-value meta (≥ 4.2:1 on paper, ≥ 4.5:1 on sheet).
  `warn` (#8C5E00 / #E0B451) carries "attention" text (stale profile, closing soon) so hi-vis never becomes text. `grid-strong`
  (#9AA2AE / #4A5568) outlines inputs and checkboxes, because grid on sheet is too faint for a control boundary. `field` (white /
  paper-dark) is the input fill.
- **Contrast checked:** ink on paper/sheet ≥ 12:1 both themes; lacivert on sheet 8.2:1 (light) / 7.1:1 (dark); white on lacivert
  8.6:1, dark ink on dark lacivert 7.9:1; risk on sheet 5.4:1; ok on sheet 4.8:1 light (on paper 4.3:1, kept as the plan's value,
  used for short status words only); hi-vis only as fill with ink text (#1B2433 on #F2C230 ≈ 10:1).
- **Focus** lives in `@layer base` (2px hi-vis outline, 1px ink ring via box-shadow) so the palette's own field can opt out;
  kit components no longer carry their own focus rings. Native checkboxes take `accent-color: lacivert`.
- **Tabular figures** are per element (`td/th/dd` and `tabular-nums`), not on body: Schibsted's tabular punctuation spaced out
  prose ("0 . 5").
- **Hi-vis is used for:** the match bars, the rail/palette/punch notch, the Gantt now-line and its "Bugün" tag, the focus ring,
  the "+N new" count on saved views, and flag counts on the package tabs (things to review). Nothing else.
- **Match bar:** list rows get a 4px vertical bar of 5 segments filling from the bottom (dashed outline when unscored, 50% when
  stale); the detail sheet gets a 10-segment bar that reveals with a 200ms clip-path fill, keyed by job id, off under reduced
  motion. Unscored jobs show an empty dashed bar with "Henüz puanlanmadı". The score badge colours were dropped in favour of
  the number in ink next to the bar.
- **Inbox filters** stay a facet column (too many facets with counts for a toolbar) but it folds: a "Filtreler" toggle in the list
  toolbar, remembered in localStorage, folded by default under 1280px so the detail sheet keeps room at 1024×680. The list column
  is `clamp(320px, 32vw, 420px)`.
- **Rail** collapses to icons (52px) with a toggle at the bottom, remembered in localStorage.
- **Crowded headers** (Programlar, Profil, package screen) split into a title row and a paper toolbar row underneath.
- **Tabs** are a shared kit component (`ui/tabs.tsx`): ink label over a 2px lacivert rule; inline variant for header switches.
- **Settings** groups keep form panels only where a form is being edited (provider form: 6px paper panel); everything else is
  ruled rows.
- **Copy:** "Başvuruldu" button became "Başvurdum", "Hazır" became "Hazır olarak işaretle"; e-mail source labels read
  "LinkedIn (e-posta)"; empty states and load errors name the fix. The "→" left in the TranslateDialog (base → translation) and
  the keyword-filter hint, and the "›" in tracking history, are data glyphs, not button decoration.
- **Not changed:** behaviour, bindings, Go code; the window minimum in Go is still 960×600 (the layout was checked at 1024×680).

### Review fixes (real data, 2,294 jobs)
- Tabular figures only via `.num` on pure integers (scores, lane/source counts). Schibsted's `tnum` widens `.` `,` `:`, so it never applies to text, dates or locale numbers.
- Staleness ("Eski"), "Öneri", "Düzenlendi" and "Abonelik" badges are neutral/outline. `--warn` moved to orange-brown (#a0520f / #d99a5e) so it never reads as hi-vis.
- Inbox: one action row (Ayrıştır, Listeyi ayrıştır, Eşleştir, Seçiliyi puanla, "Ekle" menu for URL / e-posta). Toggles sit on a second line. "Yeni ilanları otomatik ayrıştır" moved to Ayarlar > Genel.
- List age is compact ("12 sa", "3 gün", "5 ay") with the full date as a tooltip. The match edge runs the full row height over a faint track.
- Hi-vis data fills get a thin ink edge in the light theme (`.hivis-fill`) to reach 3:1 against paper.
- **Badge contrast (ui-board pass).** Kind badges get a 1px hairline in their own hue plus a fill so "Staj", "Yeni mezun", "Uzaktan" read in dark: accent = lacivert on lacivert-soft 6.8:1 light / 5.8:1 dark; neutral = ink on hover; outline = muted with a full `grid-strong` border; danger/warning text on their 12% tint ≥ 4.5:1 (risk 4.5/4.5, warn 4.6/5.4). Success text is `ok` mixed 70% with ink (plain `ok` on its tint was 4.07:1 light) → 5.8:1 light / 6.6:1 dark. Badge height 18→20px.
- **Muted text.** Dark `ink-subtle` #858D9A measured 5.2:1 on paper and 4.7:1 on sheet, so it stays (rail footer, status bar fine). The light value #6A7280 was only 4.2:1 on paper, lifted to #626A78 (4.7:1 paper, 5.2:1 sheet).
- **Takip board.** Lanes share width equally (min 180px); when 6 lanes cannot fit, empty lanes fold to a 40px vertical strip (count + name) and open on drag-over or click. Horizontal scroll only when even that does not fit. Without IMAP the e-mail panel is one quiet line; the weekly row is tighter.
- **Status bar.** The "Ayrıştırma bitti" message returns to "Hazır" after 8 s; runs with failures stay visible.
