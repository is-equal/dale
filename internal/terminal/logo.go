package terminal

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/is-equal/dale/internal/diagnostic"
)

// The carrot of website/public/logo.svg, with half blocks.
const (
	logoLeaves = ` ▄▄
  ▀▀
▀▀▀▀
 ▄█▀
`
	logoLetters = `█████▄ ▄▄▄▄▄▄ ▄▄
██  ██ ██  ██ ██    ██▀▀▀
██  ██ ██▀▀██ ██    ██▀▀
██▄▄██ ██  ██ █████ ▀▀▀▀▀
▀▀▀▀▀`
)

// withLogo puts the text beside the logo. The colors are of the 256, because not every terminal has more, and
// the 16 of the theme have no orange.
func withLogo(text string) string {
	leaves := lipgloss.NewStyle().Foreground(lipgloss.Color("113"))
	letters := lipgloss.NewStyle().Foreground(lipgloss.Color("202"))
	return lipgloss.JoinHorizontal(lipgloss.Center, leaves.Render(logoLeaves), "  ", letters.Render(logoLetters), "   ", text)
}

func (c *common) Version(text string) {
	if cols, _ := c.dev.size(); c.dev.color && c.dev.outTerminal && !c.dev.ascii && lipgloss.Width(withLogo(text)) < cols {
		text = withLogo(text)
	}
	for line := range strings.SplitSeq(text, "\n") {
		c.PrintText(Stdout, "", diagnostic.FromFile(line))
	}
}
