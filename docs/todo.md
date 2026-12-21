# todo - Task Management

Manage tasks across projects with support for tags, dates, assignees, and **task relationships**. Features powerful field-specific filtering, an interactive TUI, and **live file monitoring** that automatically updates the task list when files change.

## Task Format

Tasks in markdown files follow this format:

```markdown
TODO: Implement feature X #urgent @2025-01-15 >> john
TODO: [auth-01] Implement authentication #backend
TODO: [api-02] Build REST API ^auth-01 #backend
TODO: Review PR @s:2025-01-16 @d:2025-01-18 >> alice
DONE: Fix bug Y
TASK: Meeting notes #meeting @2025-01-20
```

### Field Definitions

- **`[id]`** - Optional unique identifier. Must appear right after the keyword. Used to create references between tasks.
- **`^id`** - Reference to another task by its ID. Creates a dependency relationship. Multiple references can be specified.
- **`#tag`** - Any text prefixed by "#" is treated as a tag.
  - Special tags can be listed in `config.toml` which will be highlighted with a different color. Special tags can also be followed by a ":<additional text>" to provide extra context. For example "#priority:high".
- **`@date`** - Any text prefixed by "@" is treated as a date. By default, this is the scheduled date.
  - To specify due dates, use the `@d:` prefix.
  - To specify scheduled dates explicitly, use the `@s:` prefix.
- **`>> assignee`** - Any text prefixed by ">>" is treated as an assignee. Multiple assignees must be separated by commas.

## Task Relationships

Tasks can reference other tasks using the `^id` syntax:

```markdown
TODO: [build-01] Build project
TODO: [test-01] Run unit tests ^build-01
TODO: [deploy-01] Deploy to production ^test-01 ^build-01
```

In this example:
- `test-01` depends on `build-01`
- `deploy-01` depends on both `test-01` and `build-01`

### Circular Dependency Detection

The tool automatically detects circular dependencies and highlights them in the TUI with a special indicator (⟲). For example:

```markdown
TODO: [a] Task A ^b
TODO: [b] Task B ^a  # Creates a cycle: a → b → a
```

Both tasks will be highlighted with the cycle indicator to help you identify and resolve the circular dependency.

## Relationship CLI commands

Use `todo links <ID>` to list its prerequisites, including completed tasks. Add `--dependents` to list tasks that reference that ID. `todo dependencies <ID>` and `todo dependents <ID>` are aliases.

```bash
todo links ST-3252
todo links ST-3252 --dependents
todo dependencies ST-3252
todo dependents ST-3252
```

The `^` TUI picker loads relationships including completed tasks and refreshes its links when watched files change. Selecting a linked task opens its source file at that task's line in the configured editor; the main TUI's visibility settings and filters remain unchanged.

## Tool usage

```bash
# Interactive TUI mode (default)
todo

# Show verbose output with Zettel ID column
todo -v
todo --verbose

# List all tasks in plain text
todo ls

# List tasks with verbose output
todo -v ls

# List tasks for a specific project
todo ls myproject

# Show interactive TUI for specific project with verbose output
todo -v myproject

# Show project summary table
todo projects

# Show project list (plain text)
todo pl
```

## Live File Monitoring

The interactive TUI automatically monitors your project directories for changes and updates the task list in real-time:

- **External edits**: Detects when files are modified by other tools/editors
- **New projects/files**: Automatically picks up newly created directories and new markdown files added to existing projects
- **Works with filters**: Updates happen even when a custom filter is active

The monitoring works in both structured and unstructured modes.

## Interactive Mode

The `╰─` child connector and subtask keyword move together three spaces per nesting level. If the indent and keyword do not fit in the keyword column, the row uses the deepest indent that fits with `…` before the full keyword. Shorter keywords can fit more levels. Progress counts and titles stay aligned in their own columns.

### Navigation Keys

- `j/k` or `↑/↓` - Navigate tasks (vim-style)
- `g` / `G` - Jump to top / bottom
- `Ctrl+d` / `Ctrl+f` / `PgDn` - Page down (vim or emacs style)
- `Ctrl+u` / `Ctrl+b` / `PgUp` - Page up (vim or emacs style)

### Action Keys

- `/` - Start filtering
- `Enter` - Edit the selected task or full-text match at its source line / Exit filter mode
- `^` - Open the selected task's dependency links; choose a prerequisite or dependent and press Enter to jump to it. Completed tasks are included; Esc returns to the original task.
- `s` - Switch to structured mode (zettelkasten)
- `u` - Switch to unstructured mode (all .md files)
- `Esc` - Exit filter mode or clear filter
- `q` - Quit
- `Ctrl+c` - Quit

## Field-Specific Filtering

Press `/` in interactive mode to filter tasks by specific fields:

- `text` - Search across all fields
- `>> assignee` - Filter by assignee (e.g., `>> alice`)
- `#tag` - Filter by tag (e.g., `#urgent`)
- `@date` - Filter by either date (e.g., `@2025-01-15`)
- `@s:date` - Explicitly filter by scheduled date (e.g., `@s:2025-01-15`)
- `@d:date` - Filter by due date (e.g., `@d:2025-01-20`)

### Filter Examples

```bash
# In interactive mode, press '/' then type:
>> john          # Show tasks assigned to john
#urgent          # Show tasks tagged as urgent
@2025-01-15      # Show tasks scheduled for Jan 15
@d:2025-01-20    # Show tasks due on Jan 20
```


### Date Color Coding

- Past dates: Red (inverted)
- Today: Yellow (bold)
- Future dates: Standard

## Supported Keywords

These are the default task keywords that are automatically recognized by the tool when `config.toml` doesn't specify custom keywords.

- **Active Tasks**: TODO, TASK, NOTE, REMINDER, EMAIL, MESSAGE, FOLLOWUP, REVIEW, CHECKIN, CHECKOUT, RESEARCH, READING, WRITING, DRAFT, EDITING, FINALIZE, SUBMIT, PRESENTATION, WAITING, DEFERRED, DELEGATED
- **In-Progress Tasks**: DOING, INPROGRESS, STARTED, WORKING, WIP
- **Completed Tasks**: ARCHIVED, CANCELED, DELETED, DONE, COMPLETED, CLOSED

## Events

Configure time-sensitive items separately from work tasks:

```toml
[todo]
events = ["MEETING", "EVENT", "CALL"]
```

These are also the defaults. Set `events = []` to disable event classification, or add your own keywords for deadlines, launches, appointments and reminders. Events take precedence if a keyword also appears in a task-state category.

Events appear on their scheduled or due day in `agenda`, never as overdue work. Press Enter in agenda to open the source file and add indented notes below the event. Events do not cycle through TODO/DONE or generate completion logbook entries. They are excluded from the todo TUI, `todo list`, and MCP work-task lists and counts.

Press `i` to clock in and `o` to clock out. For recurring events, start the clock from today's occurrence in the agenda. You can stop an open clock from the agenda or its clock table (`c`), even after midnight. Clocking records actual time without changing the event's dates or keyword. Event time is included in clock reports.

Agenda refreshes recurring events on startup and every 15 minutes while running. Past-day dates advance to today or the next recurrence, preserving the keyword, times, recurrence modifiers and notes. Today's event stays visible all day. For events, all recurrence modes advance from the stored date because there is no completion action. One-off events are left unchanged. Refresh pauses while the external editor owns the TUI and retries after one minute while the date picker is open.

The former routines view and `r` toggle have been removed. Migrate `routines` configuration to `events`; unlike routines, events include one-off and undated items. Undated events are available through MCP but have no agenda day.

Todo MCP provides `list_events` (optional project and filter), `schedule_event` (exact title or `raw_title`), and `refresh_events`. `get_keywords` includes Events. The old `show_routines` arguments and `routine_count` result have been removed. Existing task inspection tools can still inspect event notes. MCP clock reports include event time, but MCP task-status, clock-in, and clock-out tools still reject events.

## Calendar rules

Both `@s:` and `@d:` accept recurring calendar rules without a concrete date:

```markdown
MEETING: Team sync @s:monT14:30-15:00
MEETING: Alternating sync @s:mondayT14:30+2w
EVENT: Morning reminder @s:weekdaysT09:00
EVENT: Daily reminder @s:dailyT09:00
EVENT: Weekly deadline @d:fridayT17:00
TODO: Daily review @s:daily
```

Weekday names accept their full spelling or three-letter abbreviation, case-insensitively. Weekly intervals such as `monday+2w` select the named weekday at the anchored weekly cadence. Monthly and yearly intervals select one matching weekday per eligible period, on the anchor's day-of-month and month respectively; for example, `wednesday+1m` repeats on the anchor Wednesday each month. New rules receive a stable `LOG(scheduled):` or `LOG(due):` anchor on first agenda/refresh detection. `daily+1d` and `weekdays+1w` are accepted; incompatible units such as `mon+2d` are rejected. Weekday lists and time zones are not yet supported. Dated Org-mode repeaters (`+N`, `++N`, and `.+N` with supported units) remain separate from calendar-rule intervals.

Calendar tokens retain the user's spelling and are never advanced to dated tokens. Agenda expands their occurrences in the requested view. Calendar TODO completion records a normal state transition for today without changing the keyword or rule; missed calendar occurrences are not accumulated as overdue work.

Intervals greater than one require a stable anchor. On first detection by agenda/refresh, or when setting a date through the picker/MCP, a direct child entry is added:

```markdown
MEETING: Alternating sync @s:mondayT14:30+2w
  * LOG(scheduled): 2026-11-30T14:30
```

The anchor is the next eligible day, including today, with the rule's time (00:00 for all-day rules). `LOG(scheduled):` and `LOG(due):` contain only this timestamp; repetition is read from the current `@s:` or `@d:` token. New entries are inserted immediately below the task, so the first entry for a field is its latest anchor. Changes through the picker/MCP add a new anchor when needed, leaving prior logs intact; equivalent spellings reuse the anchor. For manual edits, the current rule is applied to the existing anchor; update the top anchor timestamp when you want to start a new series. These entries are schedule metadata, never completion or clock records. Keep them with the task when copying or syncing files. First detection cannot recover the date when an offline manual edit was originally typed.

In the date picker, press `r` to enter/edit the rule, Enter to apply, or Escape to discard the rule edit. Existing calendar rules are protected from accidental conversion by the numeric date controls; edit them with `r` or remove them with Backspace in the date section.

## Configuration

### Environment Variables

```bash
EDITOR="nvim"              # Editor to use (supports vim, nvim, emacs, nano, code)
SHOW_COMPLETED=true        # Show completed tasks (default: false)
STRUCTURED=true            # Use zettelkasten structure (default: true)
VERBOSE=true               # Show additional details like Zettel ID (default: false)
                           # Note: -v/--verbose flag takes precedence
```

With completed tasks hidden, the TUI task list also hides completed subtasks at every nesting level. They still count toward the parent's progress. To show completed tasks, set `SHOW_COMPLETED=true` or set `show_completed = true` under `[todo]` in `config.toml`.

### Command-Line Options

- `-v, --verbose` - Show additional details like Zettel ID column

### Structured vs Unstructured Mode

- **Structured** (`STRUCTURED=true`): Scans `project/notes/zettelID/README.md` files
- **Unstructured** (`STRUCTURED=false`): Scans all `.md` files within the configured project root directory hierarchy.

You can toggle between modes in the interactive TUI using the `s` and `u` keys.

### Migrating from container tasks

Use a `TODO` with indented subtasks for finishable work, or a project for ongoing work. Karya no longer recognizes `CONTAINER` or `EPIC` by default and no longer has a Containers tab. You can remove the old `todo.containers`, `colors.container`, and `jira.hierarchy_levels` configuration entries. Jira issues use the configured status mapping regardless of issue type.

## Tips

- Use the verbose flag (`-v`) to see which zettel contains each task
- Combine filters to narrow down tasks (e.g., filter by assignee and tag)
- The live monitoring feature means you never need to restart the TUI when files change
- Use structured mode for zettelkasten-based workflows, unstructured for simpler setups

### All-day work and delivery windows

```markdown
TODO: Prepare release @s:2026-06-10..2026-06-12 @d:2026-06-15..2026-06-17
```

This is one task. Both windows include both endpoints. The scheduled field shows work days; the due field shows a delivery window whose **last day** is the deadline. Either field can stand alone or be a point. Agenda shows one row per field per day in view; completing any row completes the task. After a window ends, the overdue view can carry unfinished work to today once per field. Events never carry forward.

Use two valid ISO days separated by `..`, without spaces, in chronological order. Equal endpoints are allowed. Ranges do not take times, repeaters, calendar rules or warnings. In the date picker's date section, `e` adds/removes the end day and `<`/`>` move it. Backspace clears the field. In a filter, an exact ISO date means containment and a range means overlap; `<`/`<=` compare the last day and `>`/`>=` the first. For example, `@d:2026-06-16` matches the release above.

MCP and web API setters take the payload without `@s:` or `@d:`. Web clients should use `scheduledAt` and `dueAt` for edits: `date` and `dueDate` show only the first day. Jira has a single due day: a matching last day preserves a local window, and a mismatch is reported as a conflict. Upgrade all writers sharing the Markdown before using ranges; older writers may discard the end day. Existing files need no migration.

The MCP `get_agenda` tool takes inclusive `start` and `end` ISO days and optional `include_overdue` and `include_completed` flags. Each row reports its display `day` separately from its `source_token`; `due_window` marks delivery days before the deadline.
