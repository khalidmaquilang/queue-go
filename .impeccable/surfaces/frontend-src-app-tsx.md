---
version: 1
slug: "frontend-src-app-tsx"
primary_target: "frontend/src/App.tsx"
related_targets: ["frontend/index.css","frontend/src/components.tsx"]
---

# Surface brief: the queue-go dashboard

- **Scope:** the whole embedded dashboard in `frontend/src`: the shell and every screen (Dashboard, Metrics and a metric's page, Pending, Completed, Failed, Batches and a batch's page, a job's page).
- **Mode:** Operate.
- **Audience and job:** a developer debugging a failed job or a slow queue (PRODUCT.md).
- **Request:** a redesign. The owner called the old page ugly: generic, and dull and lifeless. Look and layout may change; every figure, action and piece of copy stays. queue-go gets its own identity, with everything still embedded and nothing fetched.
- **Constraints kept:** React and Tailwind only; light and dark following the system; WCAG 2.2 AA; polling, hash routes and the API are untouched.
- **Open decisions:** none.

## Direction contract

**THESIS:** queue-go looks like it belongs to Go: a solid gopher-blue band, friendly rounded shapes and heavy headings, with worker capacity drawn as slots that fill. It refuses the category default of grey cards with one accent.

**OWN-WORLD:** Gopher blue (#00ADD8) owns the header band; a pale blue-white ground with white panels edged in 2px pale blue; deep teal for links and buttons; yellow marks what is waiting or paused; berry marks failures. Work Sans, self-hosted, in heavy weights for headings and figures; system monospace for values from code. Pills for buttons and badges, 16px corners on panels, no shadows. Dark: deep teal-ink ground, the band in deep teal.

**STORY:** The developer sees at once whether workers are running and how full they are, which queue is waiting, and what failed; they open the failed job and read its error and attempts first, then retry it from the Failed list.

**FIRST VIEWPORT:** The blue band with the wordmark, the screens as tabs joined to the page below, and the workers' status at the right. Below: the readings in one row, the tile for the longest wait turning yellow while something waits. Then Supervisors (rows of slots, with Pause) beside Queues, and Failed jobs across the full width with Retry all at its title.

**FORM:** The owner's pick on the decision page ("Gopher blue", the top-ranked grounded candidate, chosen over the rolled direction). seed:9d5fca8511f33804. Signature move: the slot row, one square per job a supervisor may run, filling as jobs run.

**FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
