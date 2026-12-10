# Project planning workspace: design and acceptance plan

**Primary experience: program schedule.** Opening a project must show a Microsoft Project-style Gantt workbench: a hierarchical work-breakdown sheet on the left and a time-scaled chart on the right, sharing the same rows and vertical scroll. Group deliverables into workstream swimlanes by source zettel. Draw continuous schedule bars, summary spans and distinct deadline markers; expose predecessor IDs and handoff warnings. Offer multiweek and quarter horizons, previous/next/today, lane collapse, a clear legend and a no-date backlog. Do not imply baseline, critical path or resource leveling without the data and scheduling engine to calculate them. Grid, Board and personal agenda are secondary tools, not the landing screen.

**Secondary views:** keep Grid as the all-tasks sheet. A dated report hides unscheduled work precisely when someone is trying to plan it. Grid, Board and Timeline are projections of tasks in project zettels, not independent records. Preserve explicit Agenda and List links. Do not change Markdown storage, export disclosure, access controls or network settings.

| View | Question it answers | Behavior to verify |
| --- | --- | --- |
| Program (default) | Which workstreams run in parallel, and which handoffs threaten delivery? | Align each WBS row with its dates; clip bars at the horizon; keep summary brackets, deadline diamonds and dependency connectors visually distinct. A filter must not turn a known predecessor into an unresolved one. |
| Grid | What work is there? | Include undated tasks by default. Align title, status, owner, schedule, deadline and source; distinguish missing data from unreadable source. Preserve source hierarchy where known. |
| Board | What is in each state? | Use configured status names; identify the owner and zettel. Move a card using an explicit status control, or open the revision-bound editor for a detailed edit. Reject stale moves and blocked completions; no drag affordance. |
| Timeline | What falls inside this window? | Bound the axis to the selected day or week. Clip scheduled spans at both ends; label deadlines separately. Do not assign durations to undated tasks. |
| Agenda / List | What happens each day, or which tasks match? | Keep dated occurrence and task-based views available at their existing explicit URLs. |

Keep the project title, view links, counts and contextual creation actions before the results. Use native GET filters, a visible selected view and explicit empty states. Preserve applicable filters on navigation and pagination; changing a selection starts at page one. A task link identifies the task in its zettel, never by its displayed title. Read-only work remains visible without an edit action. Export is a separate disclosure review, not a download of whatever happens to be on screen.

## Acceptance

Render disposable project data through the actual HTTP handler into a response recorder. Open the resulting static HTML and production stylesheet in Chromium, without a pp listener. At desktop and 320 CSS pixels, check the current view, editor links, filter disclosure and document width. Wide results can scroll inside the workspace, not across the whole document. Check native keyboard access, text labels, contrast and explicit empty states; verify date boundaries and pagination separately in handler tests. Browser geometry is not a substitute for assistive-technology testing.

To run the opt-in static browser check, install Node.js and `playwright-core` outside the repository, then point `NODE_PATH` at that installation's `node_modules` directory and `BROWSER_BINARY` at an approved Chromium executable. Run `go test ./internal/pp -run '^TestWorkspaceChromium$' -count=1 -v`. The test launches a browser, not pp; all pages and the stylesheet come from temporary files.
