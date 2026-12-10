# Karya

A fast, concurrent task and note management toolkit written in Go. Karya helps you manage tasks, notes, and projects using a simple markdown-based system with powerful CLI tools.

The term "karya" means "work" or "creation" in several Indian languages, reflecting the tool's purpose of helping you organize and create your work efficiently (interesting tidbit - "karya" and "karma" share the same root word).

## Features

- **Fast & Concurrent**: Multi-threaded file processing handles hundreds of files efficiently
- **Task Management**: Track TODOs, tasks, and project status across multiple projects
- **Task Relationships**: Link tasks with dependencies using `^id` syntax, with automatic circular dependency detection
- **Live File Monitoring**: Task list automatically updates when files change (no refresh needed)
- **Zettelkasten Support**: Built-in support for zettelkasten note-taking methodology
- **Git Integration**: Automatic git commits for notes and zettels using go-git
- **JIRA Integration**: Pull assigned tickets via Atlassian MCP server with background sync and multi-org support
- **Beautiful TUI**: Interactive terminal UI powered by Bubble Tea and Glamour
- **Flexible Configuration**: TOML-based config with environment variable support

## Installation

### Prerequisites

- Go 1.24 or later
- Git (optional, for version control features)

### Build from Source

```bash
git clone https://github.com/vinayprograms/karya.git
cd karya
make build
```

Binaries will be available in the `bin/` directory. To plan a project in your browser, run `bin/pp` and open its printed loopback URL on the same machine. The [local planner guide](docs/pp.md) explains the Markdown layout, date windows, conflict recovery and offline HTML sharing. Use pp only on a trusted device; the editor has no login.

### Install with `go install`

You can install individual commands directly using `go install`:

```bash
# Install specific command
go install github.com/vinayprograms/karya/cmd/todo@latest
go install github.com/vinayprograms/karya/cmd/zet@latest
go install github.com/vinayprograms/karya/cmd/note@latest

# Or install all commands at once
go install github.com/vinayprograms/karya/cmd/...@latest
```

Binaries will be installed to `$GOPATH/bin` (typically `$HOME/go/bin`).

### Install the Vim or Neovim Plugin

Run `make install-plugins` from the checkout. The installer uses the first available Vim or Neovim specified by `VISUAL` or `EDITOR`; otherwise it tries Neovim, then Vim. It creates the package directory and symlinks the bundled plugin, so keep the checkout in place.

Vim uses `~/.vim/pack/plugins/start`. Neovim uses `${XDG_DATA_HOME:-$HOME/.local/share}/${NVIM_APPNAME:-nvim}/site/pack/plugins/start`.

## Configuration

Karya uses a TOML configuration file located at `~/.config/karya/config.toml`.

### Example Configuration

```toml
[general]
editor = "nvim"
verbose = false

# Directory paths
[directories]
projects = "$HOME/Documents/projects"
zettelkasten = "$HOME/Documents/zet"
karya = "$HOME/Documents/karya"

# Customize task keywords
[todo]
show_completed = true
structured = true
active = [
    "TODO", "TASK", "NOTE", "REMINDER", "EVENT", "MEETING",
    "CALL", "EMAIL", "MESSAGE", "FOLLOWUP", "REVIEW",
    "CHECKIN", "CHECKOUT", "RESEARCH", "READING", "WRITING",
    "DRAFT", "FINALIZE", "SUBMIT", "PRESENTATION"
]
inprogress = [
    "DOING", "INPROGRESS", "WIP", "WORKING", "STARTED",
    "WAITING", "DEFERRED", "DELEGATED"
]
completed = [
    "ARCHIVED", "CANCELED", "DELETED", "DONE", "COMPLETED", "CLOSED"
]
someday = [
    "SOMEDAY", "MAYBE", "LATER", "WISHLIST"
]

# JIRA integration (optional)
[jira]
sync_interval = "15m"

[[jira.connections]]
name = "myorg"
endpoint = "https://mcp.atlassian.com/v1/mcp"

# Customize TUI colors (optional)
[colors]
theme = "Dracula"  # Optional: Choose from 361 themes
# Use color names, ANSI numbers (0-15), or hex colors (#RRGGBB)
tag = "bright-magenta"
tag-bg = "black"
# project = "green"
# active = "yellow"
# inprogress = "cyan"
# completed = "gray"
# someday = "7"
# date = "yellow"
# past-date = "red"
# today-bg = "yellow"
```

**Note:** Root-level settings must be defined before any `[section]` declarations in TOML format.

### Configuration Options

- **`editor`** - Text editor to use (default: vim). Supports vim, nvim, emacs, nano, code, etc.
- **`show_completed`** - Show completed tasks in TUI (default: false)
- **`structured`** - Use zettelkasten structure for notes (default: true)
  - `true`: Scans `project/notes/zettelID/README.md` files
  - `false`: Scans all `.md` files in project directory tree
- **`verbose`** - Show additional details like Zettel ID column (default: false)
- **`theme`** - Choose from 361 professional color themes (default: none)

### Environment Variables

Environment variables take precedence over the config file.

- `PROJECTS` - Project root directory (required)
- `ZETTELKASTEN` - Zettelkasten directory
- `KARYA` - Karya inbox directory
- `EDITOR` - Text editor (default: vim)
- `SHOW_COMPLETED` - Show completed tasks (true/false)
- `STRUCTURED` - Use zettelkasten structure (true/false)
- `VERBOSE` - Show additional details like Zettel ID (true/false)

**Note:** Command-line flags take precedence over environment variables and config file settings.

### Color Customization

You can customize TUI colors using multiple methods:

1. **No customization (default)**: Terminal's native ANSI colors are used, automatically adapting to light/dark mode
2. **Themes**: Choose from 361 professional color schemes via [gogh-themes](https://github.com/WillyV3/gogh-themes)
   ```toml
   [colors]
   theme = "Dracula"  # Popular: Dracula, Nord, Gruvbox Dark, Tokyo Night
   ```
3. **Color names**: `"red"`, `"green"`, `"bright-magenta"` (uses theme palette when theme is set, otherwise terminal ANSI)
4. **ANSI numbers**: `"0"` through `"15"` for 16-color palette
5. **Hex colors**: `"#E8F4F8"` for full RGB range (bypasses theme and terminal colors)

When a theme is set, color names like `"blue"` or `"bright-red"` will use the theme's palette. Direct hex codes and ANSI numbers override the theme. With no theme set, ANSI color numbers respect your terminal emulator's color scheme.

**For full configuration options**, see `config.toml.example` and `THEME_EXAMPLE.toml` in the repository.

## Commands

Karya provides a suite of commands for different workflows. Below is a quick overview. For detailed documentation, see the [docs](./docs) folder.

### Core Commands

- **[`todo`](./docs/todo.md)** - Task management with interactive TUI, live file monitoring, and powerful filtering
- **[`zet`](./docs/zet.md)** - Zettelkasten notes with git integration and markdown rendering
- **[`note`](./docs/note.md)** - Project-specific notes (wrapper around `zet`)
- **[`goal`](./docs/goal.md)** - Goal management for monthly, quarterly, yearly, short-term, and long-term goals

### Quick Reference

```bash
# Task Management
todo                    # Interactive TUI with live monitoring
todo ls                 # List all tasks
todo projects           # Show project summary
todo jira-auth myorg    # Authenticate JIRA connection (one-time)

# Zettelkasten
zet new "Note Title"    # Create new zettel
zet ls                  # List all zettels
zet ? "search"          # Search content

# Project Notes
note myproject new "Title"  # Create project note
note myproject ls           # List project notes

# Goals
goal                    # Interactive goal management TUI
```

## Directory Structure

Karya expects the following directory structure:

```text
$PROJECTS/
├── project1/
│   ├── thots.md
│   └── notes/
│       ├── 20240115120000/
│       │   └── README.md
│       └── 20240116130000/
│           └── README.md
├── project2/
│   └── notes/
│       └── ...
└── ...

$ZETTELKASTEN/
├── 20240115120000/
│   └── README.md
├── 20240116130000/
│   └── README.md
└── README.md (index)
```

## Performance

The task processing system uses an adaptive worker pool calculation to maximize the speed of collecting content from across the directory tree. The system starts with file discovery to find all matching files. It then performs dynamic worker allocation by calculating the optimal worker count based on available CPU cores, the total file count to process, and resource constraints (with a minimum of 1 and maximum equal to CPU count). The worker pool uses buffered channels for communication between the main process and workers. Results are aggregated from workers, while ensuring that all workers complete before proceeding. This provides optimal performance for both small projects (few files) and large workspaces (thousands of files).

## Libraries Used

- **[BurntSushi/toml](https://github.com/BurntSushi/toml)**: TOML configuration parsing
- **[go-git/go-git](https://github.com/go-git/go-git)**: Git operations without CLI
- **[fsnotify/fsnotify](https://github.com/fsnotify/fsnotify)**: Cross-platform file system notifications
- **[charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)**: Terminal UI framework
- **[charmbracelet/bubbles](https://github.com/charmbracelet/bubbles)**: TUI components
- **[charmbracelet/glamour](https://github.com/charmbracelet/glamour)**: Markdown rendering
- **[charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss)**: Terminal styling
- **[willyv3/gogh-themes](https://github.com/WillyV3/gogh-themes)**: 361 professional terminal color themes
- **[modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk)**: MCP client/server for JIRA integration
- **[golang.org/x/oauth2](https://pkg.go.dev/golang.org/x/oauth2)**: OAuth 2.0 with PKCE for Atlassian auth

## Contributing

Contributions are welcome! Please follow these guidelines:

1. **Write Tests First**: Follow TDD principles
2. **Document Your Code**: Add inline comments for complex logic
3. **Run Tests**: Ensure all tests pass before submitting PR
4. **Follow Go Style**: Use `gofmt` and follow Go conventions
5. **Update Documentation**: Document new features or changes in the appropriate docs file

## Documentation

- [Task Management (`todo`)](./docs/todo.md)
- [Zettelkasten (`zet`)](./docs/zet.md)
- [Project Notes (`note`)](./docs/note.md)

## License

[Add your license here]

## Acknowledgments

- [Charm](https://charm.sh/) for excellent TUI libraries

## Support

- **Issues**: [GitHub Issues](https://github.com/vinayprograms/karya/issues)
- **Discussions**: [GitHub Discussions](https://github.com/vinayprograms/karya/discussions)
- **Documentation**: See the [docs](./docs) folder

## Roadmap

- [ ] Add shell completion (bash, zsh, fish)
- [ ] Web UI for task visualization
- [ ] Mobile app integration
- [ ] Cloud sync support
- [x] Task dependencies and workflows
- [x] JIRA integration
- [x] Time tracking (clock in/out with aggregated reports)
- [ ] Export to various formats (JSON, CSV, etc.)
