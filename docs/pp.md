# pp — local project planner

Run `make build`, then start `bin/pp` on your own machine with `PROJECTS` pointing at your projects directory (or set `[directories].projects` in `~/.config/karya/config.toml`). Open the printed URL in a browser on the same machine. There is no sign-in. Stop the process with Ctrl+C. The `karya` dashboard is a separate command; it is not a gateway to pp.

Choose a project. Its zettels live in `PROJECTS/<project>/notes/<id>/README.md`. A zettel can contain prose and any number of tasks. The plan is a view across those files, not another file you must keep up to date. Use **Edit source** to change Markdown directly. Make a backup before bulk changes; closing pp does not undo saved edits.

```markdown
# Launch review

TODO: [review] Review draft #release @s:2026-01-31..2026-02-02 @d:2026-02-04..2026-02-06
  TODO: Check links
```

Each range includes both endpoints. The schedule says when to work; the separate deadline window ends on the last acceptable delivery day. Use a single date for a point. Preserve existing timed or repeating tokens unless you mean to replace them. A task can have pending children: finish those before completing the parent.

## Planning in a project

Projects open in **Program**, a schedule across the next four weeks. Choose **Quarter** (13 weeks) for a quarter-length horizon; **Previous window** and **Next window** move by the selected horizon, and **Today** starts it on the current local date. Zettel, status, tag and assignee filters narrow the schedule. Program is not an export selection: switch to a task view to review the work you want to share.

Use **Grid** for an overview that includes undated work. Compare status, assignee, schedule, deadline and source across rows. Follow a task's edit link to change its Markdown-backed fields, or open its zettel to read the surrounding notes. To create work, choose its destination zettel; use **New zettel** if you need a new note.

Use **Board** to scan tasks by configured status. To move an editable card, choose its new status and submit the move; dragging is not required. Open the task editor for changes to dates, assignments, or other fields. Use **Timeline** to compare schedules and deadlines within a day or week. A schedule that reaches the edge of the window can continue beyond it. Navigate to the adjacent window to see what follows. Undated work has no position on the axis; use Grid to find it.

**Agenda** groups dated occurrences by day; **List** shows matching tasks rather than repeating a task under each day. Narrow a busy project with the filter controls and apply the selection. Reset filters if expected work is missing. On a narrow screen, scroll sideways inside wide results to reach later columns. See the [workspace design and release checks](pp-workspace-design.md) for the view contract.

## Recovering changes

If another tab or a CLI saved first, copy your draft, reopen the current source and merge it before saving. Do not overwrite the newer file. After a restart, old forms and links may no longer be valid: copy unsaved text and begin again at the newly printed URL. If a note is missing, check `PROJECTS`, the `notes/<id>/README.md` layout and file permissions. Do not relax permissions globally or run pp as root to fix a failed save.

**Concurrent writers:** pp checks the source revision again immediately before replacing the file. Its lock coordinates pp requests, not independent CLI commands or editors. A write by another program between the final check and rename can still be overwritten; atomic replacement is not a filesystem-wide lock. Avoid simultaneous saves to the same zettel, and use backups or version control for recovery.

**Platform:** pp supports local storage on Linux and macOS. Start it from a controlling terminal so it can print its URL. Other platforms fail closed rather than using unchecked paths. Tailnet interface binding is separate and currently requires Linux.

**Symlinks:** pp resolves symlinks on the host, not in the browser. The configured projects directory may itself be a symlink; its resolved directory is the storage boundary. Project, notes, zettel, and source links may point inside that boundary. For absolute links, use paths under the resolved directory; relative links are portable. A save through a source link updates the target without replacing the link. Links that escape the boundary are not served. The generated notes index is not written through a symlink.

## Local access (default)

The loopback listener is **not authentication**. Other processes and users on the device may be able to read and change your files. Run pp only on a trusted, single-owner machine. Do not use LAN listeners, public proxies, port forwarding or tunnels. No hostname or DNS record makes a shared machine safe.

Normally let pp choose an unused port. For a dedicated local HTTPS name, configure `[pp]` with `port = 8741` and `origin = "https://planner.example.test"`. Resolve that name only to loopback and supply a trusted certificate yourself. Bind the TLS proxy only to loopback; accept only that hostname, preserve its Host when forwarding to `127.0.0.1:8741`, strip forwarding headers and disable caching and request-body logging. pp does not provision or validate the proxy, DNS or certificate.

Planner pages use `Referrer-Policy: same-origin`. Chromium sends `Origin: null` for a native form POST from a `no-referrer` page; pp rejects that value rather than weakening form protection. With `same-origin`, native forms work without JavaScript, and links to a different origin send no planner referrer. Same-origin requests can include the planner path and query in `Referer`, so never log request URLs or headers at the proxy. Use a dedicated hostname: browser cookies are not isolated by port.

## Access from your own tailnet devices

To opt in, set the following in your `[pp]` section in `~/.config/karya/config.toml`:

```toml
[pp]
tailscale = true
port = 8741
origin = ""
```

Start pp and open the printed numeric HTTP URL from your Tailscale device. pp binds only the IPv4 address on `tailscale0`, never a wildcard address. Tailscale encrypts the traffic; pp itself serves HTTP and does not authenticate users. **Anyone allowed by your tailnet ACL to reach this port can read and edit your projects.** Restrict access before starting pp.

Pinning the listener to the OS interface may require permissions. If the interface, its IPv4 address, or interface pinning is unavailable, pp refuses to start rather than listening elsewhere.

## Sharing a read-only copy

To share, review the export scope and fields and send the downloaded HTML, **not the live editor URL**. Open the copy offline to check it before sending. An export is a snapshot, not synchronization: recipients cannot write back, later edits do not update their copy, and you cannot revoke information already sent.
