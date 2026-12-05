# What an EPUB's stylesheet says

This document is about the stylesheets inside EPUB books. It covers what the standard lets a stylesheet say, what the stylesheets real tools write do say, and which of it changes what a reader should see. It is the source for #190 (hand a book's stylesheet on to the front end in a normal form, and let the terminal show what it can) and for the "another voice" looks of #191. It is kept up over time, under #221: when a new kind of stylesheet turns up, it is added here.

Everything here was read on 2026-12-04 unless a line says otherwise. Each claim about a standard or a program names where it was read; a claim that could not be checked says so where it stands. No text of any book is quoted. Stylesheets are quoted only where their licence allows it, with the licence beside the quote; the others are described in words.

The document has five parts and a closing section: the standard; clean stylesheets from five named sources; sloppy and wrong kinds; the table of what stylesheets ask for; what the reader takes today; and what a normal form would have to be able to say.

# 1. The standard

## EPUB 3.3

The CSS requirements for a reading program are in *EPUB Reading Systems 3.3* (W3C Recommendation, 17 October 2024), section 6.3 *Cascading Style Sheets (CSS)*, <https://www.w3.org/TR/epub-rs-33/#sec-css>. The requirements on a book's stylesheet are in *EPUB 3.3* (W3C Recommendation, 13 January 2026), section 6.3.1 *Cascading Style Sheets (CSS)*, <https://www.w3.org/TR/epub-33/#sec-css>.

**When the requirements apply.** Reading Systems 3.3, 6.3: "If a reading system has a viewport, it MUST support the visual rendering of XHTML content documents via CSS". EPUB 3.3 defines the viewport as "The region of an EPUB reading system in which an EPUB publication is rendered visually to a user." A terminal shows the book visually, so by these words termreader has a viewport and the requirements below are addressed to it. termreader does not meet them and cannot: they ask for the whole of CSS. The owner's decision under *Decided* in [GOAL.md](GOAL.md) ("we make no guaruntees") is the project's answer to that.

**Which CSS.** Reading Systems 3.3, 6.3, of a reading system that supports CSS:

* "MUST support the official definition of CSS as described in the [csssnapshot]." The snapshot is <https://www.w3.org/TR/CSS/>, so there is no EPUB profile of CSS any more; EPUB 3.3 says so in its non-normative introduction (6.3.1.1): "with the minor exceptions defined in this section, EPUB defers to the W3C to define CSS."
* "SHOULD support all applicable modules in [csssnapshot] that have reached at least Candidate Recommendation status [w3cprocess] (and are widely implemented)."
* "MUST support [truetype], [opentype], [woff], and [woff2] font resources referenced from @font-face rules".
* "SHOULD support all prefixed properties defined in CSS Style Sheets — Prefixed properties [epub-33]." Those are eleven `-epub-` properties, listed in EPUB 3.3 appendix E: `-epub-hyphens`, `-epub-line-break`, `-epub-text-align-last`, `-epub-text-combine-horizontal`, `-epub-text-emphasis-color`, `-epub-text-emphasis-position`, `-epub-text-emphasis-style`, `-epub-text-orientation`, `-epub-text-underline-position`, `-epub-word-break`, `-epub-writing-mode`. Each "behave[s] exactly as their unprefixed equivalents" (EPUB 3.3, 6.3.1.3).

**The book's stylesheet against the reader's and the user's.** Reading Systems 3.3, 6.3, of the same reading system:

* "SHOULD apply EPUB creator style sheets as written to EPUB content documents."
* "SHOULD NOT override the EPUB creator's style sheets, but SHOULD do so in a way that preserves the Cascade when necessary: through a user agent style sheet, or [html] style attributes."
* "MAY override parts of the EPUB creator's style sheet because of user interaction."
* "a reading system's user agent style sheet SHOULD support the [html] suggested default rendering."

So a setting of the reader that wins over the book (as #190 decides for colours, justification and margins) is allowed when the user chose it, and the standard asks that it be done through the cascade, not by editing the book's rules.

**What a book's stylesheet may hold.** EPUB 3.3, 6.3.1.2: a CSS style sheet "MAY include any CSS properties", except that "It MUST NOT include the direction property" and "It MUST NOT include the unicode-bidi property"; it "MUST be encoded in UTF-8 or UTF-16 [unicode], with UTF-8 as the RECOMMENDED encoding." The note beside it gives the reason those two are forbidden: "reading systems might not implement, or might switch off, CSS processing." That is the standard expecting a reader that shows a book with no CSS at all, which is what termreader did before #172.

**What a reader may ignore.** Reading Systems 3.3 has no sentence that lists CSS a reader may leave out; not found. It points at the CSS specifications, and those say what to do with what a program does not understand (below, *CSS itself*).

## EPUB 3.0.1, where it differs

*EPUB Content Documents 3.0.1* (IDPF Recommended Specification, 26 June 2014), section 3 *EPUB Style Sheets*, <https://idpf.org/epub/301/spec/epub-contentdocs.html>. Older books were made to it, so its words are what their makers expected.

* It had a profile with CSS 2.1 as its base (3.3.1): "The style baseline of the EPUB 3 CSS Profile is Cascading Style Sheets Level 2 Revision 1 [CSS2.1]."
* A reader with a viewport "should support" the profile (3.2), and "must handle any unsupported constructs as defined in [CSS2.1]."
* It said plainly that a reader may ignore styles (note in 3.2): "Reading Systems have varying capabilities with regards to CSS rendering support, so may ignore some or all style information of an EPUB Style Sheet."
* `position: fixed` "is not part of the EPUB 3 CSS Profile" and `absolute` "should be used only with" pre-paginated documents (3.3.1).

## EPUB 2 (OPS 2.0.1)

*Open Publication Structure (OPS) 2.0.1* (IDPF Recommended Specification, 4 September 2010), <https://idpf.org/epub/20/spec/OPS_2.0.1_draft.htm>. Its licence forbids changed copies; the sentences below are quoted for reference only.

* It defined its own subset of CSS 2 (1.3.5): "not all CSS 2 properties are included", and "These, taken together, constitute the OPS CSS 2.0 required subset." "A conforming Reading System must render all OPS CSS 2.0 required subset properties", and "any unsupported properties must be gracefully degraded per the CSS 2.0 specification."
* It allowed a simpler rendering in so many words (1.3.5): "some Reading Systems will use monochrome displays. ... In such cases, the CSS settings are allowed, and keep their meanings; but a conforming Reading System may gracefully degrade to a simpler rendering." On colours (3.2.5): "Reading Systems are not required to distinguish all these colors for rendering".
* Three places to find styles (1.3.5): "by style attributes on specific XHTML elements (deprecated); and by style elements within the XHTML head element; and by an external style sheet identified on link elements in the XHTML head element; and by an external style sheet identified via the processing instruction xml-stylesheet". "The relative priority of the first three cases is as defined for XHTML 1.1 and CSS 2."
* Selectors (3.1): "Reading Systems must support all CSS2 selectors., including pseudo-elements and pseudo-classes." Element names, attribute names and attribute values in selectors are case-sensitive (3.0).
* Its property table has a column "Alternate display", the fallbacks a reader may use. Two of its notes matter for a terminal: "[11] Reading Systems need not distinguish italic and oblique from each other." and "[3] Reading Systems may map to one of the keyword values listed for this property." It adds two `display` values of its own, `oeb-page-head` and `oeb-page-foot` (note [6]), for running heads and feet.

## CSS itself

The CSS rules a reading program follows when it meets what it does not understand, and the cascade, are CSS's own. The words below are CSS 2.1 (W3C Recommendation, 7 June 2011), the version EPUB 2 and 3.0.1 pointed at; the CSS snapshot EPUB 3.3 points at keeps the same rules in newer modules, which were not read for this pass.

* <https://www.w3.org/TR/CSS21/syndata.html>, 4.2 *Rules for handling parsing errors*: "User agents must ignore a declaration with an unknown property." "User agents must ignore a declaration with an illegal value." An unknown at-rule is ignored "up to the end of the block that contains the invalid at-keyword, or up to and including the next semicolon (;), or up to and including the next block ({...}), whichever comes first." At the end of a stylesheet, "User agents must close all open constructs".
* Same page, 4.1.7: "When a user agent cannot parse the selector (i.e., it is not valid CSS 2.1), it must ignore the selector and the following declaration block (if any) as well." The selector there is everything before the brace, so one bad selector in a list drops the whole rule.
* Same page, 4.1.2.1: property names that begin with `-` or `_` "are reserved for vendor-specific extensions", and "typical CSS implementations may not recognize such properties and may ignore them".
* Same page, 4.1.5: "CSS 2.1 user agents must ignore any '@import' rule that occurs inside a block or after any non-ignored statement other than an @charset or an @import rule."
* <https://www.w3.org/TR/CSS21/cascade.html>, 6.4.1 *Cascading order*: declarations are sorted by origin and importance, lowest first: "user agent declarations", "user normal declarations", "author normal declarations", "author important declarations", "user important declarations"; then by specificity, then by order, and "Declarations in imported style sheets are considered to be before any declarations in the style sheet itself." The same section: "User agents must give the user the ability to turn off the influence of specific author style sheets". That is the standard's version of a setting that gives the text only.

# 2. Clean examples

Five sources whose stylesheets can be read from public, openly licensed material. Each is pinned to the commit it was read at. Selectors and property names are facts about a file and are named freely; longer quotes are taken only from the CC0 source.

## Pandoc's EPUB stylesheet

* **Where**: `data/epub.css` in <https://github.com/jgm/pandoc>, commit `4547bb9ffeaeabe6d367721d1bff8f4b87b24300`. Pandoc writes it into every EPUB it makes unless the user gives another.
* **Licence**: GPL-2.0-or-later. The file is outside `data/templates`, the one directory the repository's `COPYRIGHT` file dual-licenses under BSD as well, so it is described here, not quoted.
* **Selectors**: elements above all (a long reset list of every HTML element, then `p`, `h1`–`h6`, `blockquote`, `code`, `hr`, tables); element with class (`span.smallcaps`, `div.column`, `div.hanging-indent`, `ul.task-list`, `h1.title`, `p.author`, `p.date`, `a.footnote-ref`); two classes at once (`.display.math`); child (`li > ol`); descendant (`pre code`, `em em`); id (`nav#toc ol`); attribute (`input[type="checkbox"]`); `:root`.
* **At-rules**: `@page`, and one `@media screen` holding two `!important` declarations.
* **Properties**: margins and padding, `font-size`, `font-family`, `font-weight`, `font-style`, `font-variant`, `text-align`, `text-indent`, `line-height`, `color` and `background-color`, borders on table parts, `page-break-*`, `vertical-align`, `white-space`, `list-style`, `quotes`, `hyphens`, `widows` and `orphans`, `color-scheme`.
* **How it marks things**: emphasis by the tags themselves, with nesting flipping the slant: `em` is italic, `em em` is upright again, three deep italic again. Small capitals by a class (`span.smallcaps`). Block quotes by a left margin on the element. A scene break is an `hr` drawn as a one-pixel line by its background colour, with no border. Headings are bold, set left, and an `h1` starts a new page. No box, no letter, no hidden text, no class for another voice.
* **Worth noting**: every colour is given twice in one rule, first as a plain colour and then again with `light-dark()`, a newer function. The comment in the file says why: a program that does not understand the second value drops that declaration and keeps the first. A reader that takes the last declaration without checking that it can use its value gets the wrong one.

## Standard Ebooks

* **Where**: the templates in `se/data/templates/` of <https://github.com/standardebooks/tools>, commit `89e80494e1382c4dae7eaf5c92a0a1f31da5927b`: `core.css`, `se.css`, `local.css` (empty but for its header), and `compatibility.css` (added to the EPUB 2 compatible files). And the `src/epub/css/local.css` of five books, each in its own repository under <https://github.com/standardebooks>: `bram-stoker_dracula` at `56fe98b00b4c322929effc9c9ec2bdf601743f5d`, `mary-shelley_frankenstein` at `9566fb298e3d9b99a730a6226a63462b1d8dc963`, `h-g-wells_the-war-of-the-worlds` at `696b09da16c4e9dffecf59de7a306b421f79b27c`, `lewis-carroll_alices-adventures-in-wonderland` at `22e95777836f210049106f953983af7fc13cf40a`, `jane-austen_pride-and-prejudice` at `a77a2dbbc0d11a17d6c68c581f17e26a65bd8168`. Only the stylesheets were fetched.
* **Licence**: the templates are "released under the CC0 1.0 Universal Public Domain Dedication" (the tools repository's `LICENSE.md`); each book's contributors "dedicate their contributions to the worldwide public domain via the terms in the CC0 1.0 Universal Public Domain Dedication" (the book's `LICENSE.md`, read for Dracula). So the quotes below are free to take.
* **Selectors**: elements, and above all **attribute selectors on `epub:type`** in a declared namespace: every file opens with `@namespace epub "http://www.idpf.org/2007/ops";` and selects with `[epub|type~="z3998:letter"]` and the like. Then descendant, child (`hgroup > *`), sibling (`h2 + p`, `hr + p`), `:has()`, `:first-child`, `:last-child`, `:nth-last-child()`, `:nth-of-type()`, `:not()`, `::before`, `::marker`, and ids in book-specific rules (`#chapter-27 > blockquote:nth-of-type(5) > ...`, in Dracula). Classes are few: `p.continued`, `p.headline`, `span.i1`, `.telegram`, `ol.inline`.
* **At-rules**: `@charset`, `@namespace`, `@media` with `prefers-color-scheme`, and `@supports`, also nested inside `@media`.
* **Properties**: margins, `text-indent`, `text-align`, `font-variant` and `font-variant-numeric`, `font-style`, `font-weight`, `hyphens` and `-epub-hyphens`, `break-after` and `break-inside`, `border-top`, `display` (including `flex`), `position`, `content`, `text-transform`, `vh` units.
* **How it marks things**:
  * Emphasis by the tags `<i>` and `<em>`, with italic inside italic set upright (CC0, `core.css`): `i > i, em > i, i > em{ font-style: normal; }`.
  * **Bold is not bold**: `<b>` and `<strong>` are set in small capitals at normal weight (CC0, `core.css`): `b, strong{ font-variant: small-caps; font-weight: normal; }`. Headings are small capitals and centred.
  * Another voice by small capitals on a class: Dracula's `local.css` has `.telegram{ font-variant: all-small-caps; }` (CC0). An epigraph is italic with its inner `<i>` upright.
  * A scene break is an `hr` drawn as a top border a quarter of the width (`border: none; border-top: 1px solid; width: 25%`); between two diary entries Dracula draws the same line with `::before`.
  * A block quote by margins (`blockquote{ margin: 1em 2.5em; }`); a letter by `epub:type` (`z3998:letter`, `z3998:salutation`, `z3998:valediction`, `z3998:signature`, `se:letter.dateline`), with the dateline and the valediction set right and the signature in small capitals. A newspaper headline (`p.headline`) is set larger; one Dracula passage is centred and in capitals by an id-and-position selector.
  * Verse lines are hanging indents (`padding-left: 1em; text-indent: -1em`) with the `<br>` after each line hidden by `display: none`.
  * **Hidden text, two ways.** `se.css` moves the title page's heading and paragraphs off the screen with `left: -999em; position: absolute;`, so they are there for a screen reader and not seen. `compatibility.css` hides the same elements with `display: none` for one old reading program and then shows them again inside `@supports(font-size: 0)`, with `display: block`.
  * No box, no colour.

## WebToEpub

The browser extension that makes an EPUB from a web serial's pages; the owner's books of this kind come from it (#172).

* **Where**: <https://github.com/dteviot/WebToEpub>, commit `5726374cf9a9b9819b2e4970b84fa3477ad7f378`. The stylesheet it writes into every book is built in `plugin/js/EpubMetaInfo.js` (`getDefaultStyleSheet`); a user may replace it in the extension's options (`plugin/js/UserPreferences.js`, the `styleSheet` preference). What it does to a page's markup on the way is in `plugin/js/Util.js` and `plugin/js/Parser.js`; what it does to Royal Road's pages in `plugin/js/parsers/RoyalRoadParser.js`. The code was read for what it does only.
* **Licence**: GPL-3.0 (the repository's `LICENSE.md`). Described, not quoted.
* **The stylesheet**: about 90 lines. Selectors: elements (`h1, h2`, `h3`–`h6`, `ol, ul`, `body`, `img`, `hr`, `table, th, td`); element with class (`div.svg_outer`, `div.svg_inner`, `img.inline`); class (`.thumbcaption`, `.webToEpub-author-note`); link pseudo-classes (`a:link`, `a:visited`, `a:hover`, `a:active`). No at-rules. Properties: `text-align`, margins in `%`, padding, `display`, `font-size`, image sizes, `color` and `background-color` on `hr` and links, `text-decoration`, `border` and `border-collapse`.
* **How it marks things**:
  * A **box**: the author's note gets the class `webToEpub-author-note` (`Parser.js`), and the stylesheet gives that class a one-pixel solid border and padding. Every table and cell gets a border too. This is the rule #172 reads.
  * **Emphasis, underline and strike-through mostly arrive as inline `style` attributes on a `<span>`**, not as tags. `Util.js` (`prepForConvertToXhtml`) replaces every `<u>` with a `<span style="text-decoration: underline;">`, every `<s>` with a `<span style="text-decoration: line-through;">`, and every `<center>` with a `<p style="text-align: center">`. Whatever `style` attributes the site's page had stay on the elements (only `width` and `height` are taken off images).
  * **Another voice keeps its colour**: `setStyleToDefault` finds the colour and the font size most of the chapter's text is in and removes those two from the inline styles that repeat them; any other colour or size written inline on the page stays. So a radio message the site set in its own colour arrives as a `<span style="color: ...">`, and a thought set by an inline `font-style: italic` stays that.
  * Headings are centred. A scene break is the site's `hr`, given a black colour and background and a height of two pixels.
  * **Hidden text on the site does not reach the book** for Royal Road: the site hides inserted paragraphs with `display: none`, set by rules in a `<style>` element of the page on randomly named classes. `RoyalRoadParser.js` reads those rules in the page, removes every element they hide, and takes the random classes (`cn` followed by 41 letters and digits) off the rest. So such a book has neither the hidden paragraphs nor the classes.
  * No small capitals, no letter, no block quote rule.

## FanFicFare

Another program that makes EPUBs from web serials and fan-fiction sites, used on its own and inside a converter.

* **Where**: <https://github.com/JimmXinu/FanFicFare>, commit `639a1fefbd9fbd9c04b109715f9e360620fe9369`, file `fanficfare/defaults.ini`. The stylesheet is the `output_css` setting in its `[epub]` section; six sites add to it with `add_to_output_css` (`fanfictalk.com`, `ficbook.net`, `fiction.live`, `lcfanfic.com`, `syosetu.com`, `www.royalroad.com`).
* **Licence**: the repository's `LICENSE` puts the `fanficfare` code under the Apache License and the plugin under GPL-3.0. Described, not quoted.
* **The stylesheet**: elements (`body`, `pre`, `h1`–`h6`), and short one-property classes: `.center`, `.cover`, `.CI` (centred, no margins), `.full` and `.quarter` (widths), `.smcap` (small capitals), `.u` (underline), `.bold`, `.big` and `.small` (font size). `body` has a white background colour, justified text, a margin in `%`, and the vendor property `adobe-hyphenate: none`. One site adds `* { margin: 0; padding: 0 }`.
* **How it marks things**:
  * A **box**: for Royal Road, `.author-note-portlet` gets a one-pixel border and padding, and so do tables; other sites' notes have no box. The class differs from WebToEpub's for the same site's notes.
  * Underline, large and small text by a class on a `<span>`: `replace_tags_with_spans: u,big,small` turns `<u>` into `<span class="u">` and so on, and the comment beside it says the stylesheet "should contain the class .u, .big, etc for the spans to be useful".
  * **Classes kept, styles dropped**: by default every attribute but `href`, `name`, `class`, `id`, `colspan`, `rowspan` and `data-orighref` is removed (`keep_html_attrs`), so a site's inline colours and styles are lost, and the site's classes stay on the elements with no rule for them in the book's stylesheet. Two sites keep `style` (`add_to_keep_html_attrs:,style` in the sections of `fanfictalk.com` and `fiction.live`).
  * No scene break rule, no letter, no hidden text.

## The W3C/IDPF EPUB 3 samples

* **Where**: <https://github.com/IDPF/epub3-samples>, commit `7651e2002b631e6577fadf7e9e0692fa6efb8746`: 88 stylesheets in 30 or so sample books. Only the `.css` files were fetched.
* **Licence**: "Unless specified otherwise in the sample table ... all samples are licensed under CC-BY-SA 3.0" (the repository's `README.md`). The per-sample table was not read, so nothing is quoted from them.
* **What they are**: samples of the standard's features, made by its editors and publishers, not books from one tool. They lean towards what is rare in novels: Japanese vertical writing, ruby, fixed layout, media queries, embedded and obfuscated fonts, audio. They are the largest group of files in the counts below, and the counts give the number of sources as well for that reason.
* **What they hold that the others do not**: `@import` (12 files; the *wasteland* samples import a fonts stylesheet and a night stylesheet imports the day one); `@font-face` (19 files, 71 rules; every one of the 71 font addresses they name is in the repository, checked against its file list); `float` and `clear` (22 files); `position: absolute` and `relative`; `rgb()` colours (24 files); `pt` lengths (16 files); `visibility: hidden` (2 files); `display: oeb-page-head` (1 file); `-epub-writing-mode`, `-epub-text-combine`, `-epub-text-emphasis-*`; `@media print`, `@media aural`, `@media` on orientation; and one file that begins with a byte order mark (`30/internallinks/OEBPS/styles/style.css`).

## Sources not reached in this pass

* **Sigil**: its tree at commit `3608d366731b42be1915ce68a0b018ab4b53a29d` (<https://github.com/Sigil-Ebook/Sigil>) holds no stylesheet for books; its only `.css` files are three for its own dark scroll bars. Whether it writes a default stylesheet into a new book from its source code was not checked.
* **A word processor's EPUB export**: not checked.

# 3. Examples that "work"

The sloppy and wrong kinds, each with what is wrong, where it was seen, and what other reading programs do with it. "Other programs" means what was opened for this pass:

* **CSS 2.1** for what a browser engine does: reading programs built on one (most of those on phones and desktops) follow the CSS rules quoted in part 1. The rules were read; no browser was run.
* **crengine**, the engine of KOReader and CoolReader: `crengine/src/lvstsheet.cpp` in <https://github.com/koreader/crengine> at `a459d926862ca92ce4701d2c1ecfb7244d2a2a68` (GPL-2.0), read for what it does. Its property table lists the properties it takes, with vendor forms beside them.
* **FBReader**, its old open source: `fbreader/src/formats/css/StyleSheetParser.cpp` and `StyleSheetTable.cpp` in <https://github.com/geometer/FBReader> at `9e608db14372ae580beae4976eec7241fa069e75` (GPL-2.0, copyright 2004–2010), read for what it does. The FBReader the owner uses today is a later program; what it does was not checked.
* **calibre**, from its user manual only (<https://manual.calibre-ebook.com/conversion.html>, *Look & feel*); none of its code or stylesheets was opened.

Anything else is "not checked".

## Kinds this repository has already met

* **A class used and never defined.** Wrong: the markup names a class no stylesheet has a rule for. Seen: FanFicFare keeps every class of a site's page by default and defines only its own few (above); #172 and #221 record it as met. Other programs: by CSS, a class with no rule changes nothing; that is not an error. The reader today: no box, unless the class is one of the two author's-note classes (`noteClasses` in `internal/epub/style.go`).
* **A stylesheet linked with a query string** (`style.css?v=2`). Wrong: the archive holds `style.css`; a query names no other file in a zip. Seen: #160, fixed by #214. The reader today finds the file without the query, after looking for a file whose name holds the `?` (`findRef` in `internal/epub/epub.go`). Other programs: not checked.
* **A stylesheet meant for print** (`<link ... media="print">`, or `@media print { ... }` inside one). Wrong only for a reader that takes it: CSS 2.1, 6.4.1, applies a declaration only if "the target medium matches the media list on all @media rules containing the declaration and on all links on the path through which the style sheet was reached." Seen: `@media print` in one sample file (`jlreq-in-japanese`); a print link in #160. The reader today does not read a link's `media` (the link test in `start`, `internal/epub/html.go`, looks at `rel` only), so a print stylesheet is read as if it were for the screen; it passes over everything inside `@media`, of any medium (`parseStyleSheet` in `internal/epub/style.go`). crengine checks media conditions on `@import` (its comment on `css_at_import`).
* **A stylesheet over the size limit.** Seen: #189 and #214 built hostile ones. The reader today passes over a stylesheet over 1 MiB as one that cannot be read (`maxStyleSize`), stops reading stylesheets past 16 MiB for one book (`maxStyleTotal`), and stops matching after a budget of work (`maxStyleWork`, all three in `internal/epub/style.go`). Other programs: not checked.
* **Rules the reader cannot parse.** CSS 2.1 says what each kind becomes (part 1): an unknown property or a bad value drops that declaration, a bad selector drops the rule, an unknown at-rule drops itself, and an unclosed stylesheet is closed. The reader today passes over what it cannot make sense of, honours quotes and nested braces when it looks for the end of a block, and closes an unclosed block at the end (`block`, `stripComments`). It differs from CSS in one place: it splits a selector list at its commas and keeps the parts it can read (`parseStyleSheet`), where CSS drops the whole rule when one selector in the list is bad. FBReader's old parser goes into a broken state at a brace it does not expect, which takes a nested block such as `@media { p { } }` (read from `StyleSheetParser.cpp`).

## Kinds the sources show

* **`@import`.** Not wrong in itself; a reader that does not follow it loses the rules of the imported file. Seen: 12 sample files. The reader today passes over every at-rule without a block, `@import` among them, so imported rules make no box. crengine follows `@import` at the start of a stylesheet and ignores one later, as CSS 2.1 says.
* **`@font-face` with a missing font.** Not found: every font the samples name is present. Pandoc and the web-serial tools write no `@font-face`. A terminal has no use for fonts either way; the case matters only as a rule the parser must step over.
* **`!important` everywhere.** Seen: 126 declarations in 14 files of three sources; Standard Ebooks uses it to keep a footnote reference upright (`font-style: normal !important`) and to force an image background, pandoc inside its one `@media screen`. By CSS 2.1 an important declaration wins over normal ones. The reader today passes over every declaration marked `!important`, so a border given with it makes no box where a browser makes one. crengine reads `!important` (`parse_important`).
* **Inline `style` against a class.** By CSS an inline style wins over a class rule (OPS 2.0.1: "The relative priority ... is as defined for XHTML 1.1 and CSS 2"). Seen: WebToEpub writes inline styles for underline, strike-through and centring, and keeps the site's inline colours, beside its class rules. The reader today reads the `style` attribute after every rule, for borders, and for `display: none` (`isHidden` in `internal/epub/html.go`).
* **A property in a vendor form.** Seen in 24 files of two sources: `-epub-hyphens`, `-epub-writing-mode` and the other `-epub-` forms the standard keeps, and `-moz-pre-wrap`, `-o-pre-wrap`, `-pre-wrap` in the samples; FanFicFare writes `adobe-hyphenate`. By CSS, a reader that does not know the form drops the declaration. crengine takes several vendor forms as the same property as the plain one (`-webkit-hyphens`, `adobe-hyphenate` and `-epub-hyphens` for `hyphens`; `-epub-text-decoration`).
* **Colours given five ways.** Seen: named colours (35 files, three sources), `#rgb` (14 files), `#rrggbb` (29 files, four sources), `rgb()` and `rgba()` (24 files), `light-dark()` (pandoc). `hsl()` was not found. OPS 2.0.1 lets a reader not distinguish them all.
* **Units a terminal has no meaning for.** Seen: `em` (66 files, all five sources), `%` (59 files), `px` (53 files, all five), `pt` (16 files), `vh` (4 files, Standard Ebooks), `rem` and `pc` (one file each). `ex`, `cm`, `mm` and `in` were not found. OPS 2.0.1 lets a reader map a length to a keyword (note [3]).
* **`display: none` used to hide or to show.** Seen: 50 declarations in 2 sources. To hide: the `<br>` after each verse line in Standard Ebooks; in the samples, classes named for it (`.hidden`, `.hide`, `.nodisp`), page-break markers (`[epub|type='pagebreak']`), the landmarks and page list of a navigation document, deleted text (`del`), and, in the bilingual *haruko* samples, the paragraphs of one language, with a stylesheet for each language that hides the other. To show again: Standard Ebooks hides the title page's text for one old program and shows it again inside `@supports`. A reader that takes `display: none` and skips `@supports` hides text the book meant to show. The reader today takes `display: none` only from an inline `style` attribute, where it leaves the element out.
* **Hidden by position.** Seen: Standard Ebooks puts text off the screen with `position: absolute; left: -999em`. A reader that ignores position shows it; a browser does not.
* **Text meaning carried only by a font or a colour.** Seen: Standard Ebooks' `.telegram` (small capitals only), and its `<b>` set in small capitals at normal weight; WebToEpub's inline colours for another voice. A program that drops the property loses the difference. The reader today shows `<b>` bold from the tag (#191), which in a Standard Ebooks book is not what the stylesheet asks for.
* **Several classes on one element.** Seen in markup: WebToEpub's author's note carries several classes (#172). Seen in stylesheets: pandoc's `.display.math`. The reader today matches an element with any number of classes to rules that name one or more of them (`classSet`, `matches`).
* **A `<style>` element in the page head.** Allowed by OPS 2.0.1 (1.3.5). Seen: in the pages Royal Road serves, where it hides paragraphs; WebToEpub removes what it hides. Not seen in a book in this pass: the sources write linked stylesheets. The reader today skips the whole of a `<style>` element (`style` among the skipped tags in `internal/epub/html.go`), so its rules are not read.
* **A byte order mark or a wrong charset.** Seen: one sample stylesheet begins with a UTF-8 byte order mark; 57 files begin with `@charset "utf-8"` (Standard Ebooks and the samples). No stylesheet in another charset was found. The reader today removes a UTF-8 byte order mark and replaces bytes that are not UTF-8 (`styleSheets` in `internal/epub/epub.go`), and passes over `@charset` as an at-rule. EPUB 3.3 allows UTF-16 as well; a UTF-16 stylesheet would not be read: not tested.
* **A declaration given twice, the second in a newer form.** Seen: pandoc's colours (part 2). By CSS a reader that cannot use the second value drops it and keeps the first. The reader today reads borders only and does not meet it there.
* **A selector a reader cannot match**: `:has()`, `:nth-of-type()`, namespaced attribute selectors (`[epub|type~="..."]`), `::before` with `content`. Seen: Standard Ebooks throughout. A reader that matches only classes takes nothing from a Standard Ebooks book, whose letters, signatures and epigraphs are all chosen by `epub:type`.

calibre's manual describes two settings of its converter that act on such stylesheets, which say what one large program found it needed: "Extra CSS", which "is applied with very high priority and so should override most CSS present in the input document itself", and "Filter style information", which "allows you to remove all CSS properties of the specified types from the document. For example, you can use it to remove all colors or fonts."

# 4. What stylesheets ask for, and what a terminal can show

**How the counts were made.** The corpus is the 105 stylesheets named in part 2: pandoc (1), Standard Ebooks (8: three templates and five books), WebToEpub (1, taken out of the JavaScript string it is built from), FanFicFare (7: `output_css` and the six site additions), the samples (88). A small script read each file as text, removed comments, walked the rules (into `@media`, `@supports` and similar blocks), split selector lists at commas, and counted, for each property, the files and the sources with at least one declaration of it. The script and the downloaded files are not part of this repository; the files can be fetched again from the addresses and commits in part 2. "Sources" is out of five; "files" is out of 105, of which 88 are samples. The samples lean towards rare features, so a property used in many files of one source only (`float`, `font-family`) is less common in novels than its file count says.

The two columns at the right are kept apart. **Told to a front end** is what a book asks for, in words neutral to any front end; it is the raw material for #190's normal form. **A terminal** is what this program can show of it.

| Property and values found | Sources / files | What it means for the text | Told to a front end | A terminal |
| --- | --- | --- | --- | --- |
| `font-style`: `italic`, `normal`, `inherit` | 3 / 28 | a slanted run or block; `normal` sets italic inside italic upright (pandoc, Standard Ebooks) | this run is italic / this run is upright | italic, or another look where italic is not shown (#191) |
| `font-weight`: `bold`, `normal`, numbers 300 to 700 | 4 / 34 | a heavier run; `normal` takes bold away, even from `<b>` (Standard Ebooks) | this run is bold, weight N / this run is not bold | bold |
| `text-decoration`: `underline`, `line-through`, `none`, `overline` | 3 / 42 | a line under or through a run; `none` mostly on links | this run is underlined / struck through / overlined | underline, strike; overline has no cell form |
| `font-variant`: `small-caps`, `all-small-caps` | 4 / 18 | small capitals; a heading, a signature, bold in Standard Ebooks, a telegram | this run is in small capitals | capitals, or another look; no small capitals in a cell |
| `text-transform`: `uppercase`, `lowercase`, `none` | 2 / 6 | the letters changed, not the look | this run is shown in capitals / in small letters | the letters changed |
| `color`: named, `#rgb`, `#rrggbb`, `rgb()`, `light-dark()` | 3 / 52 (and inline in WebToEpub books) | the text's colour; in a web serial, often another voice | this run is in the book's colour X (both values where two are given) | a terminal colour, or a spare look (#190 takes no book colours in its first round) |
| `background-color`, `background` | 4 / 45 | a coloured ground behind a run or block, or the page | this block or run has the background colour X | a background colour, or nothing |
| `font-family`: named fonts, `monospace`, `serif` | 2 / 44 | a face; `monospace` marks code | this run is in a fixed-width face / in face X | dim for fixed-width (#191); a named face nothing |
| `font-size`: `em`, `%`, `pt`, keywords, `larger`, `smaller` | 5 / 62 | bigger or smaller text: headings, small print, footnotes | this run is N times the size around it | nothing, or bold for much larger |
| `text-align`: `center`, `left`, `right`, `justify`, `initial`, `start`, `end` | 5 / 48 | where a block's lines sit | this block is centred / set right / justified / set left | rows centred, set right, justified |
| `text-indent`: `0`, `1em`, negative for a hanging indent | 4 / 34 | the first line in or out; `0` after a heading or a break | the first line of this block is indented by N / hangs by N | cells of indent, rounded |
| `margin`, `margin-*`, `padding`, `padding-*` | 5 / 54 (`margin-top` 5 / 43) | space above, below and beside a block: block quotes, letters, space between paragraphs | this block has space N above, below, left, right | empty rows and cells, rounded; the reader's own spacing wins (#187) |
| `border`, `border-top`, `border-bottom`, `border-left`, `border-right`, `border-style` | 5 / 31 (`border`) | a frame round a block (a note), a line above or beside it (a scene break, a quotation), table rules | this block is set apart with a border on these sides, style S | a box (#172), or a line of characters on that side |
| `display`: `none`, `block`, `inline-block`, `inline`, `flex`, `table-*`, `oeb-page-head` | 4 / 55 (`none` 2 / 39) | `none` leaves the element out; the rest change how boxes flow | this element is not shown / is a block / is inline | left out; the rest mostly nothing |
| `visibility`: `hidden` | 1 / 2 | the element takes its space but is not seen | this element is invisible and keeps its space | empty rows, or left out |
| `position`: `absolute`, `relative` with `left`, `top` | 2 / 14 | placed out of the flow; with `left: -999em` hidden for the eye (Standard Ebooks) | this element is placed out of the flow, at X | nothing, or left out when it is off the page |
| `white-space`: `pre-wrap`, `nowrap`, `pre`, vendor forms | 4 / 14 | lines and spaces kept as written | this block keeps its line breaks and spaces | lines kept |
| `page-break-before`, `page-break-after`, `break-before` | 2 / 7 | a new page before or after: chapters, a title page | a new page starts before / after this block | an empty row or the start of a screen |
| `vertical-align`: `super`, `sub`, `top`, `middle` | 3 / 15 | superscript and subscript: footnote marks | this run is raised / lowered | nothing (#191 leaves them plain) |
| `list-style-type`: `none`, `decimal`, roman, alpha, `disc` | 2 / 28 | how list items are numbered or marked | this list is numbered in style S / unmarked | the numbers or marks in text |
| `content` (with `::before`, `::after`) | 2 / 15 | text or a line the stylesheet adds: Standard Ebooks draws scene-break lines this way, and empties a `q`'s quotation marks | before this block a line of width N is drawn / text T is added | a line of characters; added text shown or not |
| `float`, `clear` | 1 / 22 | a block set to one side: pictures, side notes | this block floats left / right | nothing |
| `width`, `max-width`, `height` | 5 / 29 (`width`) | sizes of pictures, tables, a scene-break line | this block is N wide | nothing, except a narrow line |
| `line-height`, `letter-spacing`, `hyphens` and vendor forms, `widows`, `orphans`, `quotes` | 3 / 32 (`line-height`) | spacing and breaking within lines | (passed on as found) | nothing |

The counts of every property, not only those above, came out of the same script: 172 different properties in all.

# 5. What the reader takes today

All in `internal/epub`, on `master` at `c8884b0`.

This part records how the reader read a stylesheet for the box below at that commit. The screen now takes the looks of stretches of text from a book's styles as well as the box (the README's **readerBookStyles**); what the reader reads of a stylesheet now, `termreader -styles BOOK` prints (the README's *What a book asks its text to look like*).

* **One thing, a box.** A block (`div`, `p`, `section`, `blockquote`, `aside` and the other elements of `boxTags` in `style.go`) whose stylesheet gives it a border on all four sides is shown in a box. So is a block with the class `webToEpub-author-note` or `author-note`, with or without a stylesheet (`noteClasses`).
* **What it reads to decide that.** The stylesheets a document links with a `<link rel="stylesheet">` that is not `alternate` (`start` in `html.go`); rules whose selector is classes alone or after an element name (`.note`, `div.note`, `div.a.b`); in them `border`, `border-top`, `border-right`, `border-bottom` and `border-left`; and an inline `style` attribute, after every rule. Ids, descendant and child selectors, attributes, pseudo-classes, at-rules and everything in them, `!important` declarations, `<style>` elements and inheritance are not read (the comment at the top of `style.go`).
* **The cascade, that far.** Each side takes the last declaration for it, in order of specificity (classes before an element name) and then of order; a stylesheet linked twice counts at its last link; the inline style comes last.
* **Within a budget.** A stylesheet over 1 MiB is passed over (`maxStyleSize`); stylesheets past 16 MiB for one book are passed over (`maxStyleTotal`); matching stops after 2^26 steps of work for the book, after which only the note classes make a box (`maxStyleWork`).
* **One more thing, outside the stylesheet.** An element whose inline `style` says `display:none`, or that has a `hidden` attribute, is left out of the text (`isHidden` in `html.go`).
* **Reading a stylesheet's file.** A UTF-8 byte order mark is removed and bytes that are not UTF-8 are replaced (`styleSheets` in `epub.go`); a link with a query finds the file without it (`findRef`); a link's `media` is not read.

# What a normal form would have to say

Not a design: #190 designs the normal form, and the owner sees it before it is built. This is what the table and the kinds above say it must be able to carry, and the questions they raise.

## What it must be able to say

* **For a run of text**: italic or upright; a weight, bold or not bold; underlined, struck through, overlined; small capitals; capitals or small letters by transform; raised or lowered; a colour, and where the book gives two (a light and a dark), both; a background colour; a fixed-width face or a named one; a relative size.
* **For a block**: alignment; first-line indent, which may be negative; space on each side; a border on each side, with its style; left out (`display: none`), invisible keeping its space (`visibility: hidden`), or placed off the page; lines kept as written; a new page before or after; a list's numbering.
* **Things a stylesheet adds**: a line or text drawn before or after an element (`::before`), which is how Standard Ebooks draws some scene breaks.
* **Undoing as well as doing**: `font-style: normal` inside italic, `font-weight: normal` on `<b>`, `text-decoration: none`, `border: none` after a border. A form that can only say "italic" and not "not italic" cannot carry the commonest Standard Ebooks rules.
* **The tag and the style together**: `<b>` with a stylesheet that makes it small capitals is not bold. Today the tags give the looks of #191 and the stylesheet gives the box; one of them has to win per property, and the cascade says the stylesheet does.
* **Where a style came from**, if a front end is to keep "another voice" apart (#191): the same class, or the same inline colour, every time, so that a front end can give each distinct style its own spare look.

## Questions it raises

* **Selectors: how much is needed.** Classes alone cover the web-serial tools: WebToEpub and FanFicFare write class, element and element-with-class rules and nothing else (part 2). Standard Ebooks needs attribute selectors on `epub:type` in a namespace, descendant and child combinators, and siblings; pandoc needs descendant selectors for its nested emphasis. The samples use every kind. A first form could cover the web-serial tools and pandoc with elements, classes and descendant selectors; Standard Ebooks' books need attributes and combinators to be read at all.
* **Specificity and order.** Needed wherever a later or more specific rule undoes an earlier one, which is every source. The reader already does it for borders.
* **`!important`.** Rare outside Standard Ebooks and the samples, but passed over today, which turns a forced value into no value; reading it is one more step of the same sort.
* **Inheritance.** `font-style: italic` on a block (an epigraph, a letter) reaches its paragraphs only by inheritance, and `font-style: normal` on an inner `<i>` only makes sense against an inherited italic. The run properties (slant, weight, variant, colour, transform) inherit; the block ones (margin, border, display) do not. The smallest honest version is to inherit the run properties from block to block and run to run, and nothing else.
* **`@media` and `@supports`.** Passing over everything inside them, as the reader does now, drops Standard Ebooks' dark-mode rules and its "show again" rules alike. Taking `@media screen` and `all`, leaving out `print` and `aural`, and taking `@supports` only when the condition is one the reader can answer, would follow the standard; how far to go is open.
* **`@import` and `<style>` elements.** Both are where some books keep rules; neither is read today.
* **A rule that cannot be parsed.** CSS's rules are exact (part 1), and following them is what makes pandoc's fallback colours work. Where the reader keeps the readable parts of a selector list, CSS drops the rule; the question is whether to follow CSS there too.
* **Values.** Colours come in five forms, and lengths in seven units; the form has to say a colour and a length in one way of its own, or pass the text on and leave each front end to read it.
* **Budget.** Every step above (more selectors, inheritance, more properties) costs work per element, and a stylesheet is content from anywhere. The bounds of #189 and #214 (size per stylesheet, size per book, steps of work per book) carry over; the work per element grows with each kind of selector taken, and the bound has to be measured again with each.
* **What a front end is told when nothing was read**: whether "this book's stylesheet was passed over (too large, out of budget, unreadable)" is something a front end is told, so that #190's "a way to see what was taken" can say it.

# Sources

All read on 2026-12-04.

* EPUB Reading Systems 3.3, W3C Recommendation 17 October 2024: <https://www.w3.org/TR/epub-rs-33/>, 6.3 *Cascading Style Sheets (CSS)*.
* EPUB 3.3, W3C Recommendation 13 January 2026: <https://www.w3.org/TR/epub-33/>, the definition of viewport, 6.3.1 *Cascading Style Sheets (CSS)*, appendix E *Prefixed CSS properties*.
* EPUB Content Documents 3.0.1, IDPF Recommended Specification 26 June 2014: <https://idpf.org/epub/301/spec/epub-contentdocs.html>, 3 *EPUB Style Sheets*.
* Open Publication Structure (OPS) 2.0.1, IDPF Recommended Specification 4 September 2010: <https://idpf.org/epub/20/spec/OPS_2.0.1_draft.htm>, 1.3.5 *Relationship to CSS*, 3 *OPS Style Sheets*, 3.1, 3.2.5, 3.3 and its notes.
* CSS 2.1, W3C Recommendation 7 June 2011: <https://www.w3.org/TR/CSS21/syndata.html> (4.1.2.1, 4.1.5, 4.1.7, 4.2) and <https://www.w3.org/TR/CSS21/cascade.html> (6.4.1, 6.4.2).
* Pandoc, `data/epub.css` and `COPYRIGHT`: <https://github.com/jgm/pandoc/tree/4547bb9ffeaeabe6d367721d1bff8f4b87b24300>.
* Standard Ebooks tools, `se/data/templates/` and `LICENSE.md`: <https://github.com/standardebooks/tools/tree/89e80494e1382c4dae7eaf5c92a0a1f31da5927b>; and the five books' `src/epub/css/local.css` at the commits named in part 2, under <https://github.com/standardebooks>.
* WebToEpub, `plugin/js/EpubMetaInfo.js`, `UserPreferences.js`, `Util.js`, `Parser.js`, `parsers/RoyalRoadParser.js`, `LICENSE.md`: <https://github.com/dteviot/WebToEpub/tree/5726374cf9a9b9819b2e4970b84fa3477ad7f378>.
* FanFicFare, `fanficfare/defaults.ini` and `LICENSE`: <https://github.com/JimmXinu/FanFicFare/tree/639a1fefbd9fbd9c04b109715f9e360620fe9369>.
* EPUB 3 samples, the 88 `.css` files and `README.md`: <https://github.com/IDPF/epub3-samples/tree/7651e2002b631e6577fadf7e9e0692fa6efb8746>.
* Sigil, its file list: <https://github.com/Sigil-Ebook/Sigil/tree/3608d366731b42be1915ce68a0b018ab4b53a29d>.
* crengine, `crengine/src/lvstsheet.cpp`: <https://github.com/koreader/crengine/tree/a459d926862ca92ce4701d2c1ecfb7244d2a2a68>.
* FBReader (old open source), `fbreader/src/formats/css/`: <https://github.com/geometer/FBReader/tree/9e608db14372ae580beae4976eec7241fa069e75>.
* calibre User Manual, *E-book conversion*, *Look & feel*: <https://manual.calibre-ebook.com/conversion.html>.
