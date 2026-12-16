// Vardiya one-column CV template (original work, part of this repository).
//
// Rules that keep the PDF ATS-friendly: one column, real text, standard
// section headings (supplied by the caller in the right language), no tables,
// no icon fonts, contact details in the page body (not in a header/footer),
// dates right-aligned on the same text line as the title. All content comes
// from data.json; nothing here invents text.
//
// Ligatures are switched off on purpose: with the Turkish locale the "fi"
// ligature was read back as "fii" by PDF text extractors ("filtreleme" ->
// "fiiltreleme"), which is exactly what an ATS would index.
#let d = json("data.json")
// Go encodes nil slices as null.
#let arr(x) = if x == none { () } else { x }

#set page(paper: "a4", margin: (x: 1.7cm, top: 1.4cm, bottom: 1.3cm))
#set text(font: "Libertinus Serif", size: d.fontSize * 1pt, lang: d.lang, hyphenate: false, features: (liga: 0, clig: 0))
#set par(justify: false, leading: 0.5em, spacing: 0.5em)
#set list(marker: [•], indent: 0.2em, body-indent: 0.55em, spacing: 0.38em)

#show heading.where(level: 1): it => block(above: 0.85em, below: 0.45em, sticky: true)[
  #text(size: 1.1em, weight: "bold")[#it.body]
  #v(-0.55em)
  #line(length: 100%, stroke: 0.6pt)
]

#align(center)[
  #text(size: 1.9em, weight: "bold")[#d.name]
]
#if arr(d.contact).len() > 0 [
  #align(center)[
    #arr(d.contact).enumerate().map(((i, c)) => {
      let t = if c.url != "" { link(c.url)[#c.text] } else { [#c.text] }
      if i == 0 { t } else { [ | #t] }
    }).join()
  ]
]

#for sec in d.sections [
  #heading(level: 1)[#sec.heading]
  #for e in arr(sec.entries) [
    #block(above: 0.55em, below: 0.2em)[
      #text(weight: "bold")[#e.title]#if e.subtitle != "" [, #e.subtitle]#" "#h(1fr)#e.dates
      #if e.meta != "" [
        #linebreak()
        #emph[#e.meta]
      ]
      #if arr(e.bullets).len() > 0 [
        #v(0.2em)
        #list(..arr(e.bullets).map(b => [#b]))
      ]
    ]
  ]
  #for l in arr(sec.lines) [
    #block(above: 0.25em, below: 0.25em)[
      #if l.label != "" [#text(weight: "bold")[#l.label:] ]#l.text
    ]
  ]
  #if sec.text != "" [
    #sec.text
  ]
]
