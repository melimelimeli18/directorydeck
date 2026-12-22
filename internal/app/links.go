package app

// Opening and copying web links (dk only).

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
)

// Replaced in tests.
var (
	openInBrowser   = startBrowser
	copyToClipboard = clipboard.WriteAll
)

// sideNoticeMsg is a one-line result shown in the side panel until the next
// key or click.
type sideNoticeMsg struct{ text string }

// startBrowser opens a web page. The link never goes through a shell.
func startBrowser(link string) error {
	if !strings.HasPrefix(link, "https://") {
		return errors.New("not a web link")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	case "darwin":
		cmd = exec.Command("open", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// useLink opens or copies the link that get returns, and reports what really
// happened. missing is the text for "there is no link".
func useLink(open bool, missing string, get func() (string, error)) tea.Cmd {
	return func() tea.Msg {
		link, err := get()
		switch {
		case err != nil:
			return sideNoticeMsg{"Couldn't look up the link. Try again."}
		case link == "":
			return sideNoticeMsg{missing}
		case open:
			if openInBrowser(link) != nil {
				return sideNoticeMsg{"Couldn't open the browser. Press c to copy the link."}
			}
			return sideNoticeMsg{"Opening in your browser…"}
		}
		if copyToClipboard(link) != nil {
			return sideNoticeMsg{"Couldn't copy the link."}
		}
		return sideNoticeMsg{"Link copied."}
	}
}
