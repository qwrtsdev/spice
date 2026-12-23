package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// The wordmark is drawn in pixels; two of them share one character cell.
var logoPixels = strings.Split(strings.Trim(`
..................##..................
..................##..................
.######..######........######...#####.
#######..#######..##..#######..#######
##.......##...##..##..##.......##...##
######...##...##..##..##.......#######
.######..##...##..##..##.......#######
.....##..##...##..##..##.......##.....
#######..#######..##..#######..#######
######...######...##...######...######
.........##...........................
.........##...........................
`, "\n"), "\n")

// The end of the word is ground to powder.
var logoGrains = []string{
	"",
	"   ⢀  ⠠    ⠂",
	" ⢠⡂⠢⠄⡀⠠  ⠂   ⠄",
	" ⡰⡢⡑⠄⢂⠠⠐ ⠄  ⠂    ⠁",
	" ⠰⠢⢌⡂⠔⠠⠂ ⠠    ⠂",
	"",
}

const (
	logoWidth     = 38
	logoRows      = 6
	logoFull      = 58 // with the powder
	versionColumn = 18
	introTime     = 600 * time.Millisecond
)

// logo draws the wordmark. While shown is below 1 it is still being poured in
// from the left.
func logo(version string, shown float64, width int) []string {
	edge := int(shown * logoFull)
	rows := make([]string, logoRows)
	for y := range rows {
		var word, powder strings.Builder
		for x := range min(logoWidth, edge) {
			top, bottom := logoPixels[2*y][x] == '#', logoPixels[2*y+1][x] == '#'
			switch {
			case top && bottom:
				word.WriteString("█")
			case top:
				word.WriteString("▀")
			case bottom:
				word.WriteString("▄")
			default:
				word.WriteString(" ")
			}
		}
		if width >= logoFull {
			for x, grain := range []rune(logoGrains[y]) {
				if logoWidth+x < edge {
					powder.WriteString(powderStyles[x].Render(string(grain)))
				}
			}
		}
		rows[y] = logoStyles[y].Render(word.String()) + powder.String()
	}
	// The version sits in the space beside the leg of the p.
	rows[logoRows-1] = pad(ansi.Truncate(rows[logoRows-1], versionColumn, ""), versionColumn) + dimStyle.Render(version)
	return rows
}
