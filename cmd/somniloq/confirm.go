package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// confirmYesNo decides from the first input line so it can return before EOF.
func confirmYesNo(in io.Reader, out io.Writer, prompt string) (bool, error) {
	if _, err := fmt.Fprint(out, prompt); err != nil {
		return false, err
	}
	scanner := bufio.NewScanner(in)
	confirmed := scanner.Scan()
	if err := scanner.Err(); err != nil {
		return false, err
	}
	if !confirmed {
		return false, nil
	}
	return strings.EqualFold(strings.TrimSpace(scanner.Text()), "y"), nil
}

func confirmFullImport(in io.Reader, out io.Writer) (bool, error) {
	return confirmYesNo(in, out, "This will rebuild selected inputs and re-import. Continue? [y/N] ")
}
