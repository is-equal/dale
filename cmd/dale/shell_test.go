package main

import "testing"

const refusedShell = "run does not start a shell with a command inside"

func TestAShellThatOnlyTheValuesShowIsRefusedAsSoonAsTheyAreKnown(t *testing.T) {
	s := newStage(t, `
tool = "bash"

task known {
  param flag: text = "-c"
  run act first
  run ${tool} ${flag} "ls"
}

task late {
  shell = run act
  run ${shell} -c "ls" {
    on error {
      print "handled"
    }
  }
  run act after
}
`)
	output, order := s.perform(2, nil, "known")
	expectOrder(t, order)
	expectText(t, output, refusedShell)

	c := s.start("late")
	s.next().end(0, "bash")
	expectText(t, s.expect(c, 2), refusedShell)
}

func TestAMissingProgramWithTheNameOfAFunctionSaysWhatQuotesMean(t *testing.T) {
	s := newStage(t, `
function pack {
  run act pack
}

task before {
  run "pack"
}

task middle {
  program_name = "pack"
  if file "tasks.dale" exists {
    run ${program_name}
  }
}
`)
	for task, code := range map[string]int{"before": 2, "middle": 127} {
		output, _ := s.perform(code, nil, task)
		expectText(t, output, "pack is a function, and a name in quotes or in ${ } is always a program")
		expectText(t, output, "did you mean: run pack")
	}
}

func TestTheErrorOfACommandShowsAllItsLines(t *testing.T) {
	s := newStage(t, `
task build {
  param tag: text = "v1"
  run act \
    --tag ${tag} \
    . {
    timeout 1m
  }
}
`)
	c := s.start("build")
	s.next().end(1, "")
	expectText(t, s.expect(c, 1), `
    run act \
    ^^^^^^^
      --tag ${tag} \
      .
  Cause: tag is "v1"`)
}
