// Command dk is DirectoryDeck: the Vibe Commander app with a visible,
// clickable F-key action bar and no AI pane (agents run in Herdr).
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/avitaltamir/vibecommander/internal/app"
	"github.com/avitaltamir/vibecommander/internal/state"
)

var version = "dev"

func main() {
	app.Version = version
	// Keep dk settings apart from vc (~/.config/directorydeck/state.json).
	state.AppDirName = "directorydeck"

	if len(os.Args) > 1 && (os.Args[1] == "-v" || os.Args[1] == "--version") {
		fmt.Println("dk", version)
		return
	}

	p := tea.NewProgram(app.NewWithOptions(app.Options{Deck: true}))

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
