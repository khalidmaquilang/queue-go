---
name: queue-go
description: The dashboard of a queue package for Laravel for Go, served inside a host application.
colors:
  ground: "oklch(98.4% .003 247.858)"
  ground-dark: "oklch(12.9% .042 264.695)"
  panel: "#fff"
  panel-dark: "oklch(20.8% .042 265.755)"
  control-dark: "oklch(27.9% .041 260.031)"
  rule: "oklch(92.9% .013 255.508)"
  rule-dark: "oklch(27.9% .041 260.031)"
  rule-control: "oklch(86.9% .022 252.894)"
  rule-control-dark: "oklch(37.2% .044 257.287)"
  row-rule: "oklch(96.8% .007 247.896)"
  ink: "oklch(20.8% .042 265.755)"
  ink-dark: "oklch(96.8% .007 247.896)"
  ink-secondary: "oklch(44.6% .043 257.281)"
  ink-secondary-dark: "oklch(86.9% .022 252.894)"
  ink-muted: "oklch(55.4% .046 257.417)"
  ink-muted-dark: "oklch(70.4% .04 256.788)"
  signal-blue: "oklch(54.6% .245 262.881)"
  signal-blue-hover: "oklch(48.8% .243 264.376)"
  signal-blue-dark: "oklch(70.7% .165 254.624)"
  focus-blue: "oklch(62.3% .214 259.815)"
  status-failed: "oklch(44.4% .177 26.899)"
  status-completed: "oklch(43.2% .095 166.913)"
  status-running: "oklch(44.3% .11 240.79)"
  status-delayed: "oklch(47.3% .137 46.201)"
  status-retrying: "oklch(47% .157 37.304)"
  status-released: "oklch(43.2% .232 292.759)"
  status-missing-models: "oklch(45.2% .211 324.591)"
  status-inert: "oklch(37% .013 285.805)"
typography:
  display:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 600
    lineHeight: 1.333
    fontFeature: "tnum"
  headline:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 600
    lineHeight: 1.556
  title:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace"
    fontSize: "1rem"
    fontWeight: 700
    lineHeight: 1.5
    letterSpacing: "-0.025em"
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.429
  label:
    fontFamily: "-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', 'Noto Sans', Arial, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1.333
  mono:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.429
  mono-small:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace"
    fontSize: "0.75rem"
    fontWeight: 400
    lineHeight: 1.333
rounded:
  control: "4px"
  panel: "8px"
spacing:
  "1": "4px"
  "2": "8px"
  "3": "12px"
  "4": "16px"
  "6": "24px"
  "8": "32px"
components:
  button-plain:
    backgroundColor: "{colors.panel}"
    textColor: "oklch(37.2% .044 257.287)"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "4px 8px"
  button-plain-hover:
    backgroundColor: "{colors.ground}"
  button-primary:
    backgroundColor: "{colors.signal-blue}"
    textColor: "{colors.panel}"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "4px 8px"
  button-primary-hover:
    backgroundColor: "{colors.signal-blue-hover}"
  button-danger:
    backgroundColor: "{colors.panel}"
    textColor: "oklch(50.5% .213 27.518)"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "4px 8px"
  button-danger-hover:
    backgroundColor: "oklch(97.1% .013 17.38)"
  badge:
    backgroundColor: "oklch(96.8% .007 247.896)"
    textColor: "oklch(37.2% .044 257.287)"
    typography: "{typography.label}"
    rounded: "{rounded.control}"
    padding: "2px 6px"
  nav-link:
    textColor: "{colors.ink-secondary}"
    rounded: "{rounded.control}"
    padding: "6px 12px"
  nav-link-current:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.panel}"
  tile:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    rounded: "{rounded.panel}"
    padding: "12px 16px"
  table-panel:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    typography: "{typography.body}"
    rounded: "{rounded.panel}"
  table-cell:
    padding: "8px 12px"
  text-input:
    backgroundColor: "{colors.panel}"
    textColor: "{colors.ink}"
    typography: "{typography.mono}"
    rounded: "{rounded.control}"
    padding: "4px 8px"
  notice:
    typography: "{typography.body}"
    rounded: "{rounded.panel}"
    padding: "8px 16px"
---

# Design System: queue-go

## Overview

**Creative North Star: "The Instrument Panel"**

The dashboard is a set of readings for a running system. Figures come first, and each one carries a label that says exactly what it measures and over what period. A reading that has no value shows a muted dash; a reading that is old says when it was taken. Nothing on the panel is there to impress: every mark is a reading, a name, a status or a control.

The panel is mounted inside someone else's application, so it brings almost nothing of its own. It uses the fonts already on the machine, follows the system's light or dark setting, and its only wordmark is the name `queue-go` set in monospace. Two looks are rejected outright: SaaS marketing gloss (gradients, glass, glow, hero numbers, decorative illustration) and heavy branding (logos, brand colours, custom fonts or mascots that compete with the host application).

**Key Characteristics:**

- Flat, bordered panels on a quiet slate ground; no shadows anywhere.
- System fonts only: sans for prose and labels, monospace for anything that comes from code.
- Tabular figures for every number that can change or be compared.
- One blue for whatever can be followed or acted on; every other hue is a status.
- Dense rows (8px by 12px cells) in small type (14px), with nothing animated.
- Light and dark are equals, each defined value by value.

## Colors

Slate neutrals carry the whole surface; a single blue marks what can be acted on, and the status hues appear only on badges, notices and error text.

### Primary

- **Signal Blue** (`signal-blue`, `signal-blue-hover`): the fill of primary buttons, the fill of progress bars and the line and dots of graphs. Links use the hover value as text in light and `signal-blue-dark` in dark, which is also the graph colour in dark.
- **Focus Blue** (`focus-blue`): the 2px focus outline, offset 2px, on every focusable element, and the 7px ring around a focused graph point.

### Neutral

- **Ground** (`ground`, `ground-dark`): the page behind everything, and the hover fill of rows and plain buttons in light.
- **Panel** (`panel`, `panel-dark`): the header, tiles, tables, graphs and field lists. In dark, controls sit one step lighter (`control-dark`) so they read against the panel.
- **Rule** (`rule`, `rule-dark`): the border of every panel and the baseline of graphs. Rows inside a table are divided by the fainter `row-rule` in light and by `rule-dark` in dark.
- **Control Rule** (`rule-control`, `rule-control-dark`): the border of buttons, inputs, pager buttons and the dashed empty state. It is one step stronger than Rule so a control is distinguishable from a container.
- **Ink** (`ink`, `ink-dark`): body text and figures. It is also the fill of the current navigation item, inverted (dark fill on light, light fill on dark).
- **Secondary Ink** (`ink-secondary`, `ink-secondary-dark`): navigation links at rest, pager text and the queue name inside a tile.
- **Muted Ink** (`ink-muted`, `ink-muted-dark`): labels, table heads, notes, graph axis text and the empty dash (which is one step fainter still).

### Status

Each status is one hue in three steps: a tinted fill, a ring of the same hue, and dark text. In light that is the 50 step, the 300 step and the 800 step; in dark, the 950 step, the 700 step and the 200 step. The frontmatter holds the light text value of each.

| Hue | Statuses |
| --- | --- |
| Slate (`badge`) | pending |
| Amber (`status-delayed`) | delayed, paused |
| Sky (`status-running`) | running |
| Emerald (`status-completed`) | completed, succeeded, finished |
| Red (`status-failed`) | failed |
| Orange (`status-retrying`) | retrying |
| Violet (`status-released`) | released |
| Fuchsia (`status-missing-models`) | missing models |
| Zinc (`status-inert`) | deleted, debounced, cancelled, gone |

Red also carries errors outside badges: the error notice, a job's error block, and error text in tables (red at the 700 step in light, 300 in dark). Emerald carries the success notice and amber the warning notice. Danger buttons take red text and a red border on a panel fill.

### Named Rules

**The Signal Rule.** Blue means "you can follow this or act on it". Every other hue means a status. No colour is used for decoration.

**The Two Schemes Rule.** Every colour is specified twice, once for light and once for dark, and neither is derived from the other by a filter or an opacity.

## Typography

**Body Font:** the system sans stack (-apple-system, Segoe UI, Roboto and their fallbacks). It is whatever the reader's machine already uses, so the panel matches its surroundings and loads nothing.

**Mono Font:** the system monospace stack (ui-monospace, SFMono-Regular, Menlo, Consolas and their fallbacks). It marks everything that comes from code or configuration: job names and IDs, connections, queues, supervisor and process names, tags, errors, job data and the wordmark.

### Hierarchy

- **Display** (600, 1.5rem, line-height 1.333, tabular figures): the value in a statistics tile. Batch counts use the same weight at 1.25rem. A value that would overflow is truncated on one line, with the full text in a tooltip.
- **Headline** (600, 1.125rem, line-height 1.556): section titles ("Queues", "Supervisors", "Failed jobs"). A metric's page sets its headline in monospace and lets it break anywhere.
- **Title** (monospace, 700, 1rem, tracking -0.025em): the `queue-go` wordmark in the header, and nothing else.
- **Body** (400, 0.875rem, line-height 1.429): table cells, field lists, notices, pager text and empty states. Navigation links and graph titles use it at 500 and 600.
- **Label** (500, 0.75rem, line-height 1.333): tile labels, tile notes, badges and buttons. Table heads use it in uppercase.
- **Mono** (400, 0.875rem) and **Mono Small** (400, 0.75rem): names in tables and field lists at the larger size; errors and job data at the smaller.

### Named Rules

**The Code Is Mono Rule.** If a value could be pasted into code, a command or a configuration, it is set in monospace. Prose about it is not.

**The Tabular Rule.** Counts, durations, percentages and attempt numbers use tabular figures, so a column of them lines up and a polling refresh does not make them jump.

## Layout

- **Container:** one centred column, at most 80rem wide, with 16px side padding. The header's content and the main content share it. Main has 24px above and below.
- **Header:** a full-width panel with a bottom rule. The wordmark and the navigation sit on one row with a 32px gap and wrap (8px between rows) when the window is narrow.
- **Rhythm:** sections are 32px apart. A section's title row sits 12px above its content, with its actions at the right end of the same row. Notices and filters sit 12px above the table they belong to; the pager sits 12px below.
- **Grids:** statistics tiles are one column, two from 640px and three from 1024px, with 12px gaps. Batch counts are two columns, four from 640px. A metric's two graphs are one column, two from 1024px, with a 16px gap. A job's fields are a two-column list with a fixed label column (8rem, 10rem from 640px).
- **Tables:** full width inside their panel, left aligned, cells top aligned with 8px by 12px padding. A table wider than its panel scrolls sideways inside it; the page never does. Long names are shortened to their last path segment with the full name in a tooltip; long errors are clamped to two lines.
- **Graphs:** a 150px plot with a 64px gutter for the two value labels (the maximum and zero) and a 22px strip for the first and last times. The width follows the panel.
- **Lists:** 50 rows a page.

## Elevation & Depth

The system is flat. There are no shadows, no blur and no overlapping layers; nothing floats above anything else. Depth is two tones and a line: the ground, the panel that sits on it, and the 1px rule between them.

Confirmations happen in place (the row's buttons are replaced by "Delete?" with Delete and Cancel), so the system has no modal, popover or dropdown, and needs no layer for one.

**Shadow Vocabulary:** none.

### Named Rules

**The Flat Panel Rule.** A surface is distinguished by its fill and its 1px border. If something seems to need a shadow, it needs a border or a stronger tone instead.

## Shapes

- **Two radii.** Containers (tiles, tables, graphs, field lists, notices, empty states, code blocks) have gently rounded corners (8px). Controls and marks (buttons, inputs, navigation items, tabs, badges, the progress track) have tight corners (4px).
- **Borders are 1px and solid.** The one exception is the empty state, whose border is dashed to show that the panel is a placeholder.
- **Badges** use an inset 1px ring of their own hue in place of a border.
- **Focus** is a 2px outline 2px outside the element, never a change of border.
- **Graph marks:** a 2px line with round joins and caps; points are 2.5px dots that grow to 4px when hovered or focused, with a 1px stroke in the panel colour so they stay distinct where they touch the line. The top guide is dashed (3px on, 3px off); the baseline is solid.
- **No icons.** Controls are labelled with words.

## Components

### Buttons

Small, quiet and labelled with a verb. All three kinds share one shape: tight corners (4px), a 1px border, 4px by 8px padding and the Label type.

- **Plain:** panel fill, control rule, slate text; ground fill on hover. In dark, `control-dark` fill, one step lighter on hover. The default for row actions (Retry, Pause, Continue, Cancel, Filter).
- **Primary:** Signal Blue fill and border with white text; one step darker on hover (one step lighter in dark). One per section at most (Retry all, Retry failed).
- **Danger:** panel fill with red text and a red border; a red tint on hover. For Delete, Terminate and Cancel batch, each of which asks to confirm in place.
- **Disabled and busy:** 60% opacity. A disabled button shows the not-allowed cursor; a busy one shows the wait cursor and sets `aria-busy`.
- **Pager buttons** are the same shape at Body size with no fill, and fade to 40% when there is no further page.

### Badges

One word, in lower case, that names a status. Tight corners (4px), 2px by 6px padding, the Label type, a tinted fill, an inset ring and dark text of one hue, as the Status table sets out. A badge never wraps.

### Tiles

One reading each. A panel (8px corners, 1px rule, 12px by 16px padding) with a Label in muted ink, the value in Display below it, and an optional note in muted Label type that says how old the reading is. A tile that names a queue shows `connection:queue` in monospace at 1rem in secondary ink, before the figure.

### Tables

The main way anything is listed. A panel with a head row in uppercase muted Label type on a ground fill (panel fill in dark) with a rule below it, and body rows divided by the row rule. Rows that lead somewhere take a ground fill on hover (a half-strength `control-dark` in dark), and the name in the first column is a monospace link.

### Field list

A job's fields: a panel of rows divided by the row rule, each a muted label in a fixed column and its value beside it, which may wrap anywhere.

### Inputs

The tag filter is the only input. A text box with tight corners (4px), the control rule, 4px by 8px padding and the Mono type, because a tag is a value from code. Its label sits to its left in medium Body type, followed by a plain Filter button and, when a tag is set, a Clear link.

### Navigation

- **Main navigation:** a row of links in medium Body type with 6px by 12px padding and tight corners (4px). At rest, secondary ink; on hover, a faint fill and full ink; the current screen is inverted (ink fill, panel text) and marked with `aria-current`.
- **Tabs** (Jobs and Queues on the Metrics screen): the same inversion for the current tab, with a 1px border and 4px by 12px padding; the other tab looks like a plain button.
- **Links** in text are blue and underlined; links in tables and field lists are blue and underlined on hover only. A detail page begins with a back link in Body type.

### Notices

A message about the result of an action or the state of the data. A panel shape (8px corners, 1px border, 8px by 16px padding, Body type) in one status hue: red for an error (`role="alert"`), emerald for success, amber for a warning. Result notices carry an underlined Dismiss at the right.

### Empty and loading states

- **Empty:** a dashed control-rule border with no fill, 32px of vertical padding, and one centred sentence in muted Body type that says what is absent ("No queues in use").
- **Loading:** the word "Loading…" centred in muted Body type, with `role="status"`. There is no spinner or skeleton.
- **No value:** a muted dash in place of the figure.

### Progress bar

An 8px by 128px track with tight corners (4px), filled in Signal Blue, followed by the percentage in tabular figures.

### Graph (signature)

A line graph of one measurement across the kept snapshots, in a panel with 16px padding. Its title is at the top left in semibold Body type; the value and time of the hovered or focused point appear at the top right. It has exactly two value labels (the maximum and zero) and two time labels (first and last). A period that was not recorded breaks the line; a period where nothing finished is a point at zero. Each point is focusable and reachable with the arrow, Home and End keys, and the same data is given to screen readers as a table. An empty graph says "No data in this period." where the plot would be.

## Do's and Don'ts

### Do:

- **Do** label every figure with what it measures and its period ("Jobs past hour", "per 5 min"), and say when a reading is old ("as of 12 minutes ago").
- **Do** set anything that comes from code (names, IDs, queues, tags, errors, data) in the system monospace stack.
- **Do** use tabular figures for every count, duration and percentage.
- **Do** keep to the two radii: 8px for containers, 4px for controls and marks.
- **Do** specify both schemes for every new colour, and check contrast against WCAG 2.2 AA in each.
- **Do** separate surfaces with a fill and a 1px rule.
- **Do** confirm destructive actions in place, in the row or title bar where they were started.
- **Do** keep the 2px Focus Blue outline, offset 2px, on every focusable element.
- **Do** give a status a word as well as a hue, so colour is never the only signal.

### Don't:

- **Don't** use blue for anything that cannot be followed or acted on, or any other hue for anything that is not a status.
- **Don't** add shadows, gradients, glass, glow or blur.
- **Don't** add a logo, a brand colour, a web font or an illustration; the wordmark is `queue-go` in monospace and that is all.
- **Don't** fetch fonts, icons or any other asset from outside the embedded build.
- **Don't** enlarge a figure into a hero number; the largest type is the 1.5rem tile value.
- **Don't** present an estimate as a measurement, or draw a line across a period that was not recorded.
- **Don't** add motion for its own sake. Nothing in the system animates today, and a list that refreshes every three seconds must not move under the reader.
- **Don't** open a modal, popover or dropdown where an in-place control will do.
- **Don't** replace a word with an icon.
