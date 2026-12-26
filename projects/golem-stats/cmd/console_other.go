//go:build !linux && !darwin

package cmd

import "errors"

// openConsole finds no terminal to ask, so --images auto draws the symbols.
func openConsole() (console, error) {
	return nil, errors.New("a terminal cannot be asked about images on this system")
}
