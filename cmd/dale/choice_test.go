package main

import (
	"testing"
)

func TestAnOptionWithANumberOrADotKeepsItsExactText(t *testing.T) {
	s := newStage(t, `task a {
  param node: 3.10 or 3.1 or 18 = 3.10
  env SIZE: t3.micro or t3.large or 2.x = t3.large
  copy = node
  if node is 3.10 {
    run act long
  }
  if copy is 3.1 {
    run act short
  }
  if node is not 18 and SIZE is t3.large {
    env SIZE = t3.micro if copy is 3.1 else 2.x
  }
  run f node=${node}
}

function f {
  param node: 3.10 or 3.1 or 18
  env SIZE: t3.micro or t3.large or 2.x
  run act ${node} ${SIZE}
}
`, "SIZE=")
	for node, want := range map[string][]string{"3.10": {"long", "3.10 2.x"}, "3.1": {"short", "3.1 t3.micro"}, "18": {"18 t3.large"}} {
		_, order := s.perform(0, nil, "a", "--node="+node)
		expectOrder(t, order, want...)
	}
	_, order := s.perform(0, nil, "a")
	expectOrder(t, order, "long", "3.10 2.x")
	help, _ := s.perform(0, nil, "a", "--help")
	expectText(t, help, "--node   3.10, 3.1, 18 (default: 3.10)\n")

	output, order := s.perform(2, nil, "a", "--node=3.100")
	expectOrder(t, order)
	expectText(t, output, "node accepts 3.10, 3.1, 18")
	s.env = append(s.env, "SIZE=t3.nano")
	output, _ = s.perform(2, nil, "a")
	expectText(t, output, "SIZE accepts t3.micro, t3.large, 2.x")
}

func TestAnOptionWithADotIsAskedAboutAnItemOfAListThatGotAText(t *testing.T) {
	s := newStage(t, "task a {\nparam go: 1.21 or 1.22\nxs = [go]\nlist xs add \"other\"\nfor x in xs {\nif x is 1.22 {\nrun act ${x}\n}\n}\n}\n")
	_, order := s.perform(0, nil, "a", "--go=1.22")
	expectOrder(t, order, "1.22")
	_, order = s.perform(0, nil, "a", "--go=1.21")
	expectOrder(t, order)
}
