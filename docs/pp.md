# pp — local project planner

Run `make build`, then start `bin/pp` on your own machine with `PROJECTS` pointing at your projects directory (or set `[directories].projects` in `~/.config/karya/config.toml`). Open the printed URL in a browser on the same machine. There is no sign-in. Stop the process with Ctrl+C. The `karya` dashboard is a separate command; it is not a gateway to pp.

Choose a project. Its zettels live in `PROJECTS/<project>/notes/<id>/README.md`. A zettel can contain prose and any number of tasks. The plan is a view across those files, not another file you must keep up to date. Use **Edit source** to change Markdown directly. Make a backup before bulk changes; closing pp does not undo saved edits.

```markdown
# Launch review

TODO: [review] Review draft #release @s:2026-01-31..2026-02-02 @d:2026-02-04..2026-02-06
  TODO: Check links
```

Each range includes both endpoints. The schedule says when to work; the separate deadline window ends on the last acceptable delivery day. Use a single date for a point. Preserve existing timed or repeating tokens unless you mean to replace them. A task can have pending children: finish those before completing the parent.

## Recovering changes

If another tab or a CLI saved first, copy your draft, reopen the current source and merge it before saving. Do not overwrite the newer file. After a restart, old forms and links may no longer be valid: copy unsaved text and begin again at the newly printed URL. If a note is missing, check `PROJECTS`, the `notes/<id>/README.md` layout and file permissions. Do not relax permissions globally or run pp as root to fix a failed save.

**Concurrent writers:** pp checks the source revision again immediately before replacing the file. Its lock coordinates pp requests, not independent CLI commands or editors. A write by another program between the final check and rename can still be overwritten; atomic replacement is not a filesystem-wide lock. Avoid simultaneous saves to the same zettel, and use backups or version control for recovery.

**Platform:** pp's anchored file operations currently require Linux and a filesystem that supports them. Other platforms fail closed instead of using unchecked paths. Start pp from a controlling terminal so it can print its URL. This restriction concerns the planner, not the existing CLI tools.

## Works on your device, not as a shared server

The loopback listener is **not authentication**. Other processes and users on the device may be able to read and change your files. Run pp only on a trusted, single-owner machine. Do not use LAN listeners, public proxies, port forwarding or tunnels. No hostname or DNS record makes a shared machine safe.

Normally let pp choose an unused port. For a dedicated local HTTPS name, configure `[pp]` with `port = 8741` and `origin = "https://planner.example.test"`. Resolve that name only to loopback and supply a trusted certificate yourself. Bind the TLS proxy only to loopback; accept only that hostname, preserve its Host when forwarding to `127.0.0.1:8741`, strip forwarding headers and disable caching and request-body logging. pp does not provision or validate the proxy, DNS or certificate.

Planner pages use `Referrer-Policy: same-origin`. Chromium sends `Origin: null` for a native form POST from a `no-referrer` page; pp rejects that value rather than weakening form protection. With `same-origin`, native forms work without JavaScript, and links to a different origin send no planner referrer. Same-origin requests can include the planner path and query in `Referer`, so never log request URLs or headers at the proxy. Use a dedicated hostname: browser cookies are not isolated by port.

To share, review the export scope and fields and send the downloaded HTML, **not the live editor URL**. Open the copy offline to check it before sending. An export is a snapshot, not synchronization: recipients cannot write back, later edits do not update their copy, and you cannot revoke information already sent.
