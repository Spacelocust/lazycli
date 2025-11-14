package main

import (
	"bufio"
	"os"
	"strings"

	"github.com/Spacelocust/lazycli/internal/list"
)

func main() {
	lines := readFromPipeByLine()
	list.Show(lines)
}

func readFromPipeByLine() []string {
	reader := bufio.NewReader(os.Stdin)
	lines := []string{}

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			break // Exit loop on error, typically EOF (Ctrl+D)
		}
		lines = append(lines, strings.TrimSpace(line))
	}
	return lines
}
