package main

import "os"

func ignoreBrokenPipe() {}

func (s *signals) watchSettle() {}

func isSettle(os.Signal) bool { return false }

func (s *signals) settle() {}
