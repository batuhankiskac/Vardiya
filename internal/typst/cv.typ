// Vardiya one-column CV template (original work, part of this repository).
//
// Two looks share one structure: "classic" (centred name, black rules) and
// "modern" (left-aligned name, subtle accent rule and accent section titles).
// Both are ATS-friendly: one column, real text, standard section headings
// (supplied by the caller in the right language), no tables, no icon fonts,
// contact details in the page body (not in a header/footer), dates
// right-aligned on the same text line as the title. All content comes from
// data.json; nothing here invents text.
//
// Density (-1 compact, 0 normal, 1 spacious) scales margins, leading and the
// gaps between entries; the Go renderer picks the roomiest density/font size
// that still fits one page.
//
// Ligatures are switched off on purpose: with the Turkish locale the "fi"
// ligature was read back as "fii" by PDF text extractors ("filtreleme" ->
// "fiiltreleme"), which is exactly what an ATS would index.
#let d = json("data.json")
// Go encodes nil slices as null.
#let arr(x) = if x == none { () } else { x }

#let modern = d.template == "modern"
#let dens = d.density
#let pick(a, b, c) = if dens < 0 { a } else if dens == 0 { b } else { c }
#let accent = rgb("#1f4e79")

#let lead = pick(0.48em, 0.56em, 0.66em)
#let entry-gap = pick(0.42em, 0.65em, 0.95em)
#let sec-gap = pick(0.7em, 1.0em, 1.4em)
#let bullet-gap = pick(0.24em, 0.36em, 0.52em)
#let line-gap = pick(0.55em, 0.8em, 1.1em)

#set page(paper: "a4", margin: (
  x: pick(1.5cm, 1.7cm, 1.9cm),
  top: pick(1.2cm, 1.4cm, 1.7cm),
  bottom: pick(1.1cm, 1.3cm, 1.6cm),
))
#set text(font: "Libertinus Serif", size: d.fontSize * 1pt, lang: d.lang, hyphenate: false, features: (liga: 0, clig: 0))
#set par(justify: false, leading: lead, spacing: lead)
#set list(marker: [•], indent: 0.2em, body-indent: 0.55em, spacing: bullet-gap)

#show heading.where(level: 1): it => block(above: sec-gap, below: 0.5em, sticky: true)[
  #if modern [
    #text(size: 1.08em, weight: "bold", fill: accent, tracking: 0.03em)[#it.body]
    #v(-0.5em)
    #line(length: 100%, stroke: 0.7pt + accent)
  ] else [
    #text(size: 1.1em, weight: "bold")[#it.body]
    #v(-0.55em)
    #line(length: 100%, stroke: 0.6pt)
  ]
]

#let contact-line = if arr(d.contact).len() > 0 {
  arr(d.contact).enumerate().map(((i, c)) => {
    let t = if c.url != "" { link(c.url)[#c.text] } else { [#c.text] }
    // Lines break between two items only: an address torn at its hyphen is no address. One
    // wider than the line would run off the page in a box.
    let t = context if measure(t).width < 15cm { box(t) } else { t }
    if i == 0 { t } else { [ | #t] }
  }).join()
}

#if modern [
  #text(size: 2.1em, weight: "bold", fill: accent)[#d.name]
  #v(-0.15em)
  #line(length: 3.2cm, stroke: 1.8pt + accent)
  #v(-0.2em)
  #contact-line
] else [
  #align(center)[
    #text(size: 1.9em, weight: "bold")[#d.name]
  ]
  #if contact-line != none [
    #align(center)[#contact-line]
  ]
]

// Optional profile paragraph (older data.json files have no "summary" key).
#let summary = d.at("summary", default: none)
#if summary != none and summary != "" [
  #block(above: pick(0.6em, 0.8em, 1.0em), below: 0pt)[#summary]
]

#for sec in d.sections [
  #heading(level: 1)[#sec.heading]
  #for e in arr(sec.entries) [
    #block(above: entry-gap, below: 0.15em)[
      #text(weight: "bold")[#e.title]#if e.subtitle != "" [, #e.subtitle]#" "#h(1fr)#box(e.dates) // boxed: after a right-to-left name the year would move
      #if e.meta != "" [
        #linebreak()
        #emph[#e.meta]
      ]
      #if arr(e.bullets).len() > 0 [
        #v(0.22em)
        #list(..arr(e.bullets).map(b => [#b]))
      ]
    ]
  ]
  #for l in arr(sec.lines) [
    #block(above: line-gap, below: 0pt)[
      #if l.label != "" [#text(weight: "bold")[#l.label:] ]#l.text
    ]
  ]
  #if sec.text != "" [
    #sec.text
  ]
]
