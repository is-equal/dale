package main

import (
	"io"
	"os"
)

func (s *stage) startInTerminalWith(io.Reader, ...string) (c *startedDale, keyboard *os.File) {
	s.t.Skip("on Windows the tests have no terminal of their own")
	return nil, nil
}
