---
name: queue-go
description: The embedded dashboard of a queue package for Laravel for Go, in its own look, Gopher blue.
colors:
  gopher-blue: "#00add8"
  gopher-blue-dark: "#06566a"
  band-ink: "#04222b"
  band-ink-dark: "#e9f8fc"
  band-hover: "rgb(255 255 255 / 0.28)"
  band-hover-dark: "rgb(255 255 255 / 0.12)"
  band-chip: "rgb(4 34 43 / 0.12)"
  band-chip-dark: "rgb(0 0 0 / 0.25)"
  ground: "#f1f9fc"
  ground-dark: "#071c23"
  panel: "#ffffff"
  panel-dark: "#0d2a33"
  sunk: "#eaf6fa"
  sunk-dark: "#123641"
  line: "#cde8f0"
  line-dark: "#1c4654"
  line-soft: "#e4f3f7"
  line-soft-dark: "#153843"
  ink: "#142229"
  ink-dark: "#e6f5f9"
  ink-secondary: "#3b5059"
  ink-secondary-dark: "#bad3db"
  ink-muted: "#56707a"
  ink-muted-dark: "#8fb0bb"
  teal: "#00708a"
  teal-dark: "#5fd4ee"
  teal-deep: "#00586d"
  teal-deep-dark: "#8fe2f5"
  on-teal: "#ffffff"
  on-teal-dark: "#04222b"
  fill: "#00add8"
  fill-edge: "#00708a"
  fill-edge-dark: "#7fe0f5"
  slot-edge: "#a9d6e2"
  slot-edge-dark: "#2c6272"
  control-edge: "#5a95a6"
  control-edge-dark: "#4f93a6"
  blue-soft: "#d4f1f9"
  blue-soft-dark: "#0b4656"
  wait-yellow: "#fddd00"
  wait-yellow-ink: "#332c00"
  warn-ink: "#5b4e00"
  warn-ink-dark: "#fddd00"
  warn-soft: "#fff6b8"
  warn-soft-dark: "#3a3300"
  warn-line: "#e6cc3a"
  warn-line-dark: "#6b5e00"
  berry: "#b3264f"
  berry-dark: "#ff9db8"
  berry-soft: "#fce6ec"
  berry-soft-dark: "#43121f"
  berry-line: "#f0aec1"
  berry-line-dark: "#7a2440"
  ok-green: "#0b6b3a"
  ok-green-dark: "#84e3ad"
  ok-soft: "#dbf5e5"
  ok-soft-dark: "#0e3a26"
  ok-line: "#9fddb9"
  ok-line-dark: "#1f6b45"
  focus: "#04222b"
  focus-dark: "#fddd00"
typography:
  display:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "2.75rem"
    fontWeight: 800
    lineHeight: 1
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "1.375rem"
    fontWeight: 800
    lineHeight: 1.2
  title:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "1rem"
    fontWeight: 800
    lineHeight: 1.5
  figure:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "2rem"
    fontWeight: 800
    lineHeight: 1.2
    letterSpacing: "-0.03em"
    fontFeature: "tnum"
  body:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.5
  tab:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 700
    lineHeight: 1.5
  control:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 700
    lineHeight: 1.25
  label:
    fontFamily: "'Work Sans', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 700
    lineHeight: 1.5
    letterSpacing: "0.04em"
  mono:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace"
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: 1.5
rounded:
  slot: "7px"
  tab: "12px"
  panel: "16px"
  pill: "999px"
spacing:
  slot-gap: "4px"
  control-gap: "8px"
  tile-gap: "12px"
  panel-inset: "18px"
  gutter: "32px"
  section: "40px"
components:
  band:
    backgroundColor: "{colors.gopher-blue}"
    textColor: "{colors.band-ink}"
  tab:
    textColor: "{colors.band-ink}"
    typography: "{typography.tab}"
    rounded: "{rounded.tab}"
    padding: "10px 16px"
  tab-hover:
    backgroundColor: "{colors.band-hover}"
  tab-current:
    backgroundColor: "{colors.ground}"
    textColor: "{colors.ink}"
  state-chip:
    backgroundColor: "{colors.band-chip}"
    textColor: "{colors.band-ink}"
    rounded: "{rounded.pill}"
    padding: "5px 14px"
  state-chip-paused:
    backgroundColor: "{colors.wait-yellow}"
    textColor: "{colors.wait-yellow-ink}"
  button:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.teal}"
    typography: "{typography.control}"
    rounded: "{rounded.pill}"
    padding: "5px 14px"
  button-hover:
    backgroundColor: "{colors.sunk}"
    textColor: "{colors.teal-deep}"
  button-active:
    backgroundColor: "{colors.line}"
  button-primary:
    backgroundColor: "{colors.teal}"
    textColor: "{colors.on-teal}"
    typography: "{typography.control}"
    rounded: "{rounded.pill}"
    padding: "5px 14px"
  button-primary-hover:
    backgroundColor: "{colors.teal-deep}"
  button-danger:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.berry}"
    typography: "{typography.control}"
    rounded: "{rounded.pill}"
    padding: "5px 14px"
  button-danger-hover:
    backgroundColor: "{colors.berry-soft}"
  input:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    typography: "{typography.mono}"
    rounded: "{rounded.pill}"
    padding: "5px 14px"
  segment:
    textColor: "{colors.teal}"
    typography: "{typography.control}"
    rounded: "{rounded.pill}"
    padding: "3px 14px"
  segment-current:
    backgroundColor: "{colors.teal}"
    textColor: "{colors.on-teal}"
  badge:
    backgroundColor: "{colors.line-soft}"
    textColor: "{colors.ink-secondary}"
    rounded: "{rounded.pill}"
    padding: "1px 10px"
  badge-yellow:
    backgroundColor: "{colors.warn-soft}"
    textColor: "{colors.warn-ink}"
  badge-blue:
    backgroundColor: "{colors.blue-soft}"
    textColor: "{colors.teal-deep}"
  badge-green:
    backgroundColor: "{colors.ok-soft}"
    textColor: "{colors.ok-green}"
  badge-berry:
    backgroundColor: "{colors.berry-soft}"
    textColor: "{colors.berry}"
  panel:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    rounded: "{rounded.panel}"
  tile:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    typography: "{typography.figure}"
    rounded: "{rounded.panel}"
    padding: "14px 18px 16px"
  tile-hot:
    backgroundColor: "{colors.wait-yellow}"
    textColor: "{colors.wait-yellow-ink}"
  slot:
    rounded: "{rounded.slot}"
    size: "24px"
  slot-filled:
    backgroundColor: "{colors.fill}"
  notice-error:
    backgroundColor: "{colors.berry-soft}"
    textColor: "{colors.berry}"
    rounded: "{rounded.tab}"
    padding: "10px 18px"
---

# Design System: queue-go

## Overview

**Creative North Star: "Gopher blue"**

queue-go looks like it belongs to Go. A solid band of gopher blue runs across the top of every screen and carries the wordmark, the screens as tabs and the workers' status. The current tab takes the colour of the page below it, so the band and the page read as one object: a folder with its tab open. Under the band the page is a pale blue-white ground holding white panels edged in a 2px pale blue line. Shapes are friendly and round: pills for anything pressed or tagged, 16px corners for anything that holds content.

Type does the rest of the work. Work Sans, embedded with the dashboard, sets headings and figures at weight 800, and the system monospace sets every value that comes from the developer's code: job names, queues, connections, IDs, errors and data. Colour is spent on state, not decoration: blue and teal for the band, links, actions and work in progress; yellow for what is waiting or paused; berry for what failed. Light and dark both follow the system setting, and dark is the same world at night: a deep teal-ink ground with the band in deep teal.

The look was the owner's pick. It refuses the category default of grey cards with one accent, and it refuses SaaS marketing gloss: gradients, glass, glow, hero numbers and decorative illustration. Nothing is fetched from outside; the one font ships inside the package.

**Key Characteristics:**

- A solid gopher-blue band with the wordmark, tabs joined to the page, and the workers' status as a pill.
- White panels on a pale blue ground, separated by 2px lines and tone. No shadows.
- Work Sans at weight 800 for headings and figures; system monospace for values from code.
- Pills for buttons, inputs and badges; 16px corners for panels.
- Yellow means waiting or paused, berry means failed, blue means running.
- Worker capacity drawn as a row of slots that fill as jobs run.

## Colors

One hue family, blue to teal, carries the whole surface from band to ground to line; yellow and berry enter only to report state.

### Primary

- **Gopher Blue** (`gopher-blue`, `fill`): the header band in light, and the fill of a running slot and of every meter in both schemes. In dark the band drops to `gopher-blue-dark`; the fill stays the same bright blue.
- **Deep Teal** (`teal`, `teal-deep` for hover): links, button text and 2px button borders, the primary button's fill, the current segment, table and tile labels, and the line of a graph. In dark it inverts to a light teal (`teal-dark`), and text on a teal fill turns dark (`on-teal-dark`).
- **Band Ink** (`band-ink`): the wordmark, tabs and status text on the band, and the focus ring in light.

### Secondary

- **Wait Yellow** (`wait-yellow` with `wait-yellow-ink`): the tile for the longest wait while a job waits, the pill around the longest wait in the Queues table, and the status pill in the band when the workers are paused. Solid yellow is the same in both schemes. Its quieter family (`warn-soft`, `warn-ink`, `warn-line`) colours the yellow badge, the empty slots of a paused supervisor and the warning notice.

### Tertiary

- **Berry** (`berry`, `berry-soft`, `berry-line`): failure. The failed badge, error text in tables, the error notice, and the border and text of a destructive button.
- **Finished Green** (`ok-green`, `ok-soft`, `ok-line`): the completed, succeeded and finished badges and the success notice. Nothing else.

### Neutral

- **Ground** (`ground`): the page, and the current tab. **Panel** (`panel`): every surface that holds content, and the resting fill of buttons and inputs. **Sunk** (`sunk`): hover on a row, a plain button or a segment.
- **Line** (`line`): the 2px edge of panels and the baseline of a graph. **Soft Line** (`line-soft`): the 2px rule between rows, the neutral badge and the meter track.
- **Slot Edge** (`slot-edge`): the meter's border, the dashed edge of an empty state, the scrollbar. **Control Edge** (`control-edge`): the border of an empty slot and of a text input, which need 3:1 against the panel.
- **Ink** (`ink`), **Secondary Ink** (`ink-secondary`, the neutral badge's text), **Muted Ink** (`ink-muted`, notes, units, axis text, field labels).

### Named Rules

**The Yellow Waits Rule.** In the data, yellow means one thing: something is waiting or paused. The longest wait, a paused supervisor, a delayed or retrying job. Outside the data, yellow appears in exactly three places: the hyphen of the wordmark, text selection, and the focus ring in dark.

**The Five Hues Rule.** A status badge is neutral, yellow, blue, green or berry, and nothing else. Yellow for delayed, retrying and paused; blue for running; green for completed, succeeded and finished; berry for failed and missing models; neutral for the rest. A new status takes one of the five.

## Typography

**Display and Body Font:** Work Sans, variable 100 to 900, embedded as one latin woff2 file, with the system sans stack as fallback. It is round and plain at text sizes and turns emphatic at weight 800, which is where the dashboard's character comes from.

**Mono Font:** the system monospace (ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas). It is not embedded; it marks a value as coming from the developer's code.

### Hierarchy

- **Display** (800, 2.75rem from 64rem wide and 2rem below, line-height 1, -0.02em): the wordmark only, with its hyphen in yellow.
- **Headline** (800, 1.375rem, line-height 1.2, balanced wrapping): the title of each section. When the title is a name from code (a job, a metric entry) it is set in mono at the same size and weight.
- **Title** (800, 1rem): the caption of a graph.
- **Figure** (800, 2rem, line-height 1.2, -0.03em, tabular numerals): the reading in a tile. Its unit follows at 0.8125rem, weight 600, muted.
- **Body** (400, 0.875rem, line-height 1.5): everything else. Emphasis inside it is weight 600 or 700, never italics.
- **Tab** (700, 0.9375rem) and **Control** (700, 0.8125rem, line-height 1.25): tabs; buttons, segments.
- **Label** (700, 0.75rem, 0.04em, uppercase, teal): the name of a tile's figure and the head of a table column. It names a figure or a column and is never placed above a heading.
- **Mono** (400, 0.8125rem; 0.75rem with line-height 1.5 to 1.6 for error text and data blocks): job names, queues, connections, IDs, tags, errors, JSON.

### Named Rules

**The Heavy Or Mono Rule.** A heading or a figure is Work Sans at 800. A value that came from code is system monospace. Numbers that are compared down a column use tabular numerals.

## Layout

One centred column, at most 84rem wide, with 1rem of side padding that becomes 2rem from 40rem. The band and the page share this column, so the wordmark lines up with the content below it.

- **Band.** Wordmark, tabs and status sit on one baseline from 64rem. Below that the wordmark and status share the first row and the tabs take a full row beneath, scrolling sideways with no scrollbar; the current tab is scrolled into view.
- **Page.** 2rem of space under the band, then sections stacked 2.5rem apart. A section is a headline row (at least 2.25rem tall, actions at its right) with 0.75rem under it, then its panel.
- **Tiles.** Two columns, three from 48rem, six from 80rem, with a 0.75rem gap. From 48rem the note under a figure reserves two lines so the tiles in a row keep one height.
- **Dashboard.** From 80rem, Supervisors and Queues sit side by side (1.1fr to 1fr, 2rem apart); Failed jobs runs the full width below. Graphs pair up from 64rem.
- **Inside a panel.** 1.125rem of inline padding everywhere: table cells, list rows, tiles, notices. Rows are 0.625rem tall in padding and divided by a 2px soft line.
- **Narrow screens.** Under 40rem a table marked for stacking turns each row into a wrapped block: the name takes the full width and each number is prefixed with its column's name in muted ink. Other tables scroll sideways inside their panel.
- **Density.** Body text is 0.875rem and rows are compact; the surface is a tool read next to a terminal, so it stays dense inside round shapes.

## Elevation & Depth

Flat. There is no `box-shadow` anywhere in the stylesheet. Depth comes from three tones (ground, panel, sunk) and from the 2px line around every panel.

**Shadow Vocabulary:** none.

### Named Rules

**The No Shadow Rule.** A surface is separated by its 2px line and its tone. Hover changes a fill to `sunk` or a border to a deeper teal; nothing lifts.

## Shapes

- **Pill (999px):** buttons, the text input, the segmented control, badges, the status pill, the yellow highlight on a wait, meters.
- **Panel (16px):** panels, tiles, tables, graphs, the dashed empty state.
- **12px:** notices, and the top corners of a tab; a tab's bottom corners are square so it joins the page.
- **Slot (7px):** the 24px slot square.
- **Borders are 2px.** Panels, buttons, inputs, slots, notices and the rules between rows all use 2px; the status dot is a 2px ring. The line weight is part of the friendliness, and a 1px hairline reads as a different system.
- **Dashed** is reserved for the empty state: a 2px dashed edge in `slot-edge` around centred muted text.
- **Graph marks** follow the same hand: a 3px line with round joins and caps, dots of 3.5px radius ringed in the panel colour, a solid 2px baseline and a dotted 2px rule at the maximum.

## Components

### Band and tabs

The identity of the surface. A full-width block of `gopher-blue` holding the wordmark, the tabs and the status pill. A tab is bold band ink with 12px top corners and 0.625rem by 1rem of padding; hover lays a translucent white over the band; the current tab is filled with `ground` and set in `ink`, so it is continuous with the page. A tab's focus ring is drawn 3px inside its edge.

### Status pill

A pill on the band with a 10px dot and the workers' state. The dot is a 2px ring, filled when running and hollow otherwise, so the state does not depend on colour. Resting fill is a translucent ink over the band; when paused the pill turns solid yellow.

### Buttons

Pills with a 2px border, 0.3125rem by 0.875rem of padding and bold 0.8125rem text.

- **Plain:** panel fill, teal text and border. Hover: `sunk` fill, deeper teal. Active: `line` fill.
- **Primary:** teal fill, `on-teal` text. Hover and active: deeper teal. One per section at most (Retry all, a confirmation).
- **Danger:** panel fill, berry text and border. Hover and active: `berry-soft` fill. Destructive actions are confirmed, in line or by a dialog.
- **Disabled:** 50% opacity, not-allowed cursor. **Busy:** disabled, with a wait cursor and its label changed to the action in progress.
- **Text button:** bold underlined text in the surrounding colour, for Dismiss inside a notice.

### Links

Teal, weight 600. The underline is always present but transparent, and fades in on hover over 150ms; a link standing alone in a sentence or beside a control shows it permanently. A row whose first cell is a link turns `sunk` on hover.

### Input and segmented control

The text input is a pill with a 2px `control-edge` border, mono text and a teal caret; hover and focus turn the border teal. The segmented control is a pill-shaped track with a 2px line and 3px of padding; each option is a bold teal pill, `sunk` on hover, and the current one is filled teal.

### Badges

Small pills (0.0625rem by 0.625rem padding, bold 0.75rem) with a soft fill and a dark ink of the same hue, no border. Five hues only; see The Five Hues Rule.

### Panels, tiles and tables

A panel is a white surface with a 2px line and 16px corners. A tile is a panel with an uppercase teal label, a figure pushed to the bottom, and a muted note; while something waits, the Longest wait tile turns solid yellow, and its label, note and unit turn yellow ink. A table sits inside a panel: uppercase teal column heads, cells with 0.625rem by 1.125rem of padding, a 2px soft rule above each row, and the row with the longest wait wearing a yellow pill around its figure. Field lists use the same rows with a muted, semi-bold label in a fixed first column.

### Notices and empty states

A notice is a 12px-cornered box with a 2px line, tinted by tone: berry for an error, green for success, yellow for a warning, each with a soft fill, a line and an ink of its own hue. A job's error is shown as an error notice set in mono. An empty state is the dashed panel described under Shapes, holding one plain sentence.

### Slot row (signature)

One square per job a supervisor may run. Each slot is 24px with 7px corners and a 2px `control-edge` border, 4px apart; a running job fills its slot with `fill` and a `fill-edge` border. A supervisor that splits its capacity between queues draws one group per queue, 12px apart, with the counts in muted text below. A paused supervisor's empty slots are tinted `warn-soft` and a paused badge takes the place of the counts. Past 40 slots the row becomes a meter: a 10px pill track filled to the share in use. The same meter, with its percentage beside it, shows a batch's progress.

### Graphs

A panel with a title, the reading of the hovered or focused point at its right, and a plot with a 64px gutter for the axis text. The line and dots are teal; a gap in the line is a period that was not recorded. Dots are reachable by keyboard with the arrow keys, and the focused dot takes a 3px ring in the focus colour.

### Focus and motion

Every focusable element takes a 3px outline in `focus`, offset 2px: band ink in light, yellow in dark. Motion is state feedback only: 150ms ease-out for colour on controls and links, 200ms ease-out for tiles, slots and meters, and one 260ms scale-in (from 0.55, `cubic-bezier(0.16, 1, 0.3, 1)`) when a slot fills. Under reduced motion all of it is removed.

### Named Rules

**The Slot Rule.** Capacity is drawn, not only stated: one square per job, filled while a job runs. The squares are hidden from screen readers and the counts beside them carry the same facts in text.

## Do's and Don'ts

### Do:

- **Do** keep the band a solid `gopher-blue` block in light and `gopher-blue-dark` in dark, with the current tab filled in `ground`.
- **Do** set headings and figures in Work Sans at weight 800, and values from code in the system monospace.
- **Do** separate surfaces with a 2px line and a change of tone between `ground`, `panel` and `sunk`.
- **Do** use pills (999px) for buttons, inputs, segments and badges, and 16px corners for panels.
- **Do** keep yellow for what is waiting or paused, berry for failures, and blue and teal for the band, links, actions, running work and fills.
- **Do** give every new token a light value on `:root` and a dark value under `prefers-color-scheme: dark`, and check both against WCAG 2.2 AA.
- **Do** pair every colour signal with text or shape: a badge has its word, the status dot is filled or hollow, the slots have their counts.
- **Do** embed anything the dashboard needs. The font is one woff2 file inside the package.

### Don't:

- **Don't** add shadows, to anything, in either scheme.
- **Don't** use gradients, glass, glow, hero numbers or decorative illustration.
- **Don't** fall back to grey cards with one accent: the ground, lines and muted ink all carry the blue hue.
- **Don't** add a sixth badge hue, or use yellow in the data for anything that is not waiting or paused.
- **Don't** fetch a font, an icon set or any other file from outside the package.
- **Don't** use a 1px hairline where the system uses 2px.
- **Don't** set an uppercase label above a heading; the label style names a figure or a table column only.
- **Don't** add a theme switch; the scheme follows the system.
