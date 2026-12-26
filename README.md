<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/logo-dark.svg">
    <img width="96" alt="DirectoryDeck logo: the letters d and k sharing one stem" src="docs/logo/logo-light.svg">
  </picture>
</p>

<h1 align="center">DirectoryDeck</h1>

<p align="center">
  <b>See what your coding agents changed, without leaving the terminal.</b><br>
  Files, diffs, previews, search, commit history, pull, push and pull requests in one pane.<br>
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

## Features

<table>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/diff.png" width="100%" alt="Git panel with staged and unstaged files next to a diff"><h3>Review changes · <kbd>F4</kbd></h3>See staged (●) and unstaged (○) files, and open one to read its diff.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/commit.png" width="100%" alt="Commit dialog with two staged files and a message"><h3>Stage and commit · <kbd>Space</kbd> <kbd>c</kbd></h3>Stage files with <kbd>Space</kbd>, then press <kbd>c</kbd> in the Git panel or click Commit.</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/palette.png" width="100%" alt="Command palette with results for the text pu"><h3>Find any command · <kbd>Ctrl+P</kbd></h3>Type what you want in English or Indonesian: <code>push</code> and <code>kirim</code> find the same command.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/find.png" width="100%" alt="Search results grouped by file"><h3>Search text in all files · <kbd>F5</kbd></h3>Results are grouped by file and open at the matching line. Files ignored by Git are skipped.</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/history.png" width="100%" alt="Commit history with branch names and tags"><h3>Commit history · <kbd>F6</kbd></h3>All branches as a tree, with messages and dates. Commits marked ↑ are not pushed yet.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/history-commit.png" width="100%" alt="An opened commit with its changed files and patch"><h3>Open a commit · <kbd>Enter</kbd></h3>Read the full message, changed files and patch. Open a pushed commit in the browser or copy its link.</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/pull.png" width="100%" alt="Pull preview listing two commits"><h3>Pull · <kbd>F8</kbd></h3>See which commits you will get before anything changes. If a merge is needed, <code>dk</code> tells you and stops.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/push.png" width="100%" alt="Push preview listing two commits"><h3>Push · <kbd>F9</kbd></h3>See which commits will be sent, then press <kbd>Enter</kbd> to send or <kbd>Esc</kbd> to cancel. Never forces.</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/preview.png" width="100%" alt="A Markdown file shown with headings, a list, a table and colored code"><h3>Preview Markdown · <kbd>Alt+V</kbd></h3>Read plans and notes with headings, lists, tables and colored code. Click Preview in the bar, and press <kbd>Esc</kbd> to go back.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/preview-picture.png" width="100%" alt="The DirectoryDeck logo drawn with colored blocks"><h3>Preview pictures and PDF files · <kbd>Alt+V</kbd></h3>Pictures are drawn with colored blocks, so small details are lost. PDF files show their text page by page.</td>
  </tr>
</table>

Also included: pull requests (see below), word wrap (<kbd>Alt+Z</kbd>), a built-in terminal (<kbd>Alt+3</kbd>) and full mouse support.

## Use case: is this pull request ready?

Your agent opened a pull request and says it's done. Is it?

<table>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/prs.png" width="100%" alt="List of open pull requests with checks and review state"><h3>1. Look at the list · <kbd>F7</kbd></h3>Every pull request shows its state, checks and review. #15293 has a failed check and requested changes.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/pr-detail.png" width="100%" alt="An opened pull request with its failed check first"><h3>2. Open it · <kbd>Enter</kbd></h3>Failed checks come first, so you see right away that only the integration tests on Windows broke.</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><h3>3. Hand it back · <kbd>c</kbd> <kbd>o</kbd></h3>Copy the link with <kbd>c</kbd> and give it to your agent, or read the comments in the browser with <kbd>o</kbd>.</td>
    <td width="50%" valign="top"><h3>4. Send the fix · <kbd>F4</kbd> <kbd>F9</kbd></h3>Review and commit the fix, then push it. Back in <kbd>F7</kbd>, press <kbd>r</kbd> to refresh the checks.</td>
  </tr>
</table>

<kbd>f</kbd> also shows merged and closed pull requests. In a fork, <kbd>s</kbd> switches between your repository and the original.

<sub>The screenshots show public pull requests of [cli/cli](https://github.com/cli/cli).</sub>

## Themes

<table>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/theme-midnight-miami.png" width="100%" alt="DirectoryDeck in the Midnight Miami theme"><h3>Midnight Miami</h3>Neon pink and cyan. The default.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/theme-pina-colada.png" width="100%" alt="DirectoryDeck in the Piña Colada theme"><h3>Piña Colada</h3>Golden pineapple and sunset orange.</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/theme-lobster-boy.png" width="100%" alt="DirectoryDeck in the Lobster Boy theme"><h3>Lobster Boy</h3>Lobster red and ocean blue.</td>
    <td width="50%" valign="top"><img src="docs/screenshots/theme-feral-jungle.png" width="100%" alt="DirectoryDeck in the Feral Jungle theme"><h3>Feral Jungle</h3>Leaf green and warm sand.</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/screenshots/theme-vampire-weekend.png" width="100%" alt="DirectoryDeck in the Vampire Weekend theme"><h3>Vampire Weekend</h3>Dark red and moonlight silver.</td>
    <td width="50%" valign="top"><h3>Switch any time</h3>Press <kbd>Alt+T</kbd> for the next theme. <code>dk</code> remembers your choice and keeps the background of your own terminal.</td>
  </tr>
</table>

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
| `Alt+V` | Preview the open Markdown file, picture or PDF |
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
