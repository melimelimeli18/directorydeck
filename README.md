<h1 align="center">DirectoryDeck</h1>

<p align="center">
  <b>See what your coding agents changed, without leaving the terminal.</b><br>
  Files, diffs, search, commit history, pull, push and pull requests in one pane.<br>
  Every shortcut is on screen, so there is nothing to memorize.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/built%20with-Go-00ADD8?style=flat-square" alt="Built with Go">
  <img src="https://img.shields.io/badge/license-MIT-green?style=flat-square" alt="MIT license">
  <img src="https://img.shields.io/badge/Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-555?style=flat-square" alt="Windows, macOS and Linux">
</p>

<p align="center">
  <img width="1000" alt="DirectoryDeck with the file list, the Git panel and a diff of links.go" src="docs/screenshots/review.png">
</p>

## Why?

When an agent writes the code, your job is to read it and decide. An IDE is heavy for that, and many terminal tools expect you to learn their keys first.

DirectoryDeck (the command is `dk`) sits in a terminal pane next to your agent, whichever agent or multiplexer you use:

- **Nothing to memorize.** The bottom bar shows what you can do right now. Click it, press the key, or type what you want after `Ctrl+P`.
- **Preview before risk.** Pull and push list the commits first and wait for your OK. Pull never merges, and push never forces.
- **Plain messages.** When something fails, `dk` says what happened and what to do next.

## Install

You need [Go](https://go.dev/dl/) 1.24.2 or newer and Git.

```bash
git clone https://github.com/melimelimeli18/directorydeck.git
cd directorydeck
go install ./cmd/dk
```

Then go to any project and run it:

```bash
cd path/to/your/project
dk
```

If your terminal can't find `dk`, add Go's `bin` folder to your `PATH`. It is `~/go/bin` by default (`%USERPROFILE%\go\bin` on Windows).

**Optional, but recommended:**

- [GitHub CLI](https://cli.github.com), signed in with `gh auth login`, for pull requests (`F7`)
- A [Nerd Font](https://www.nerdfonts.com/) for the file icons
- A terminal with true color, about 150 columns wide to fit every label in the bar

## Use case: is this pull request ready?

Your agent opened a pull request and says it's done. Is it?

**1. Press `F7`.** Every pull request shows its state, checks and review at a glance. Here, #15293 has a failed check and requested changes.

<img width="1000" alt="List of open pull requests, each with its checks and review state" src="docs/screenshots/prs.png">

**2. Press `Enter` to open it.** Failed checks come first, so you see right away that only the integration tests on Windows broke.

<img width="1000" alt="An opened pull request with one failed check at the top of the list" src="docs/screenshots/pr-detail.png">

**3. Press `c` to copy the link** and give it to your agent, or `o` to read the comments in the browser.

**4. Review the fix with `F4`, commit it, and send it with `F9`.** Back in `F7`, press `r` to refresh the checks.

`f` also shows merged and closed pull requests. In a fork, `s` switches between your repository and the original.

<sub>The screenshots show public pull requests of [cli/cli](https://github.com/cli/cli).</sub>

## Features

### Review and commit changes · `F4`

The Git panel lists staged (●) and unstaged (○) files. Open one to see its diff, stage it with `Space`, and commit with `c` or the Commit button.

<img width="700" alt="Commit dialog with two staged files and a message" src="docs/screenshots/commit.png">

### Find any command · `Ctrl+P`

Type what you want to do and press `Enter`. It understands English and Indonesian: `push` and `kirim` find the same command. Commands that can't run right now are hidden.

<img width="700" alt="Command palette showing pull, push and pull requests for the text pu" src="docs/screenshots/palette.png">

### Search text in all files · `F5`

Results are grouped by file and open at the matching line. In a Git repository, ignored files are skipped.

<img width="1000" alt="Search results for openInBrowser in two files" src="docs/screenshots/find.png">

### Commit history · `F6`

See all branches as a tree, with messages, authors and dates. Commits marked `↑` are not pushed yet.

<img width="1000" alt="Commit history with branch names, tags and two commits that are not pushed" src="docs/screenshots/history.png">

Open a commit for its full message, changed files and patch. Pushed commits have a link you can open (`o`) or copy (`c`).

<img width="1000" alt="An opened commit with its changed files and patch" src="docs/screenshots/history-commit.png">

### Pull · `F8` and push · `F9`

See exactly which commits will move, then press `Enter`, or `Esc` to cancel. If your branch and the remote have both moved on, `dk` tells you and changes nothing.

<img width="1000" alt="Push preview listing the two commits that will be sent" src="docs/screenshots/push.png">

<details>
<summary>Pull preview</summary>
<br>
<img width="1000" alt="Pull preview listing the two commits that will be added" src="docs/screenshots/pull.png">
</details>

### Themes · `Alt+T`

Five themes: Midnight Miami, Piña Colada, Lobster Boy, Feral Jungle and Vampire Weekend.

<img width="1000" alt="The same diff in the Feral Jungle theme" src="docs/screenshots/theme.png">

## Shortcuts

You don't need this table. The bar, `Ctrl+P` and `F1` show the same things inside the app.

| Key | What it does |
|-----|--------------|
| `Ctrl+P` | Find a command |
| `F1` | Help |
| `F2` | Go to the file list |
| `F3` | Go to the viewer, again for full screen |
| `F4` | Show or hide the Git panel |
| `F5` | Search text in all files |
| `F6` | Commit history |
| `F7` | Pull requests |
| `F8` / `F9` | Pull / push, with a preview |
| `Space` | Stage or unstage the selected file |
| `c` | Commit staged files (Git panel) |
| `/` | Search file names, or text in the open file |
| `Alt+Z` | Wrap long lines |
| `Alt+3` | Show or hide a terminal |
| `Alt+T` | Change theme |
| `Alt+[` / `Alt+]` | Make the file list narrower or wider |
| `Ctrl+Q` | Quit |

If your terminal or multiplexer already uses one of these keys, click the button in the bar or use `Ctrl+P` instead.

## What it doesn't do

- **Edit files.** `dk` is for reading and reviewing. Keep your editor for the rest.
- **Run agents.** Run them in another pane.
- **Show or write pull request comments.** For now, `o` opens them in the browser.

## Contributing

Pull requests are welcome. Before you send one, please run:

```bash
go build ./...
go test ./...
```

Most of the `dk` code is in `internal/app`. To add a command, start with `deckCommands()` in `internal/app/deck.go`: the bar, the palette and mouse clicks all read from that list.

## Credits

DirectoryDeck is a fork of [Vibe Commander](https://github.com/AvitalTamir/vibecommander) by [Avital Tamir](https://github.com/AvitalTamir), which provides the file tree, viewer, Git panel, terminal and themes it builds on. The original app, `vc`, is still in this repository (`cmd/vc`), so the Go module keeps its original name.

## License

[MIT](LICENSE)
