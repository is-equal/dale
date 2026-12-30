package main

import "os"

func codeOf(state *os.ProcessState) int { return state.ExitCode() }
