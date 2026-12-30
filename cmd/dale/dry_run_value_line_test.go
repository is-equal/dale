package main

import "testing"

func TestADryRunShowsTheLineInABlockThatMayNotRunThatGivesAValueOnlyIfALaterLineShowsItsName(t *testing.T) {
	s := newStage(t, `
task deploy {
  mode = "slow"
  if file "fast" exists {
    mode = "fast"
    run act ${mode}
  }
  if file "quick" exists {
    unused = "x"
    run act ${unused}
  }
  run act ${mode}
}
`)
	s.expectPlan(`
  1  deploy
       if file "fast" exists
         mode = "fast"
         act fast
       if file "quick" exists
         act x
       act ${mode}
`, "deploy")
}

func TestADryRunHidesTheValueOfALineThatGoesToASecret(t *testing.T) {
	s := newStage(t, `
task login {
  env LOGIN: secret
  other = "none"
  if file "guest" exists {
    other = "guest-pw"
    LOGIN = other
  }
  if file "named" exists {
    other = "pre-${@system}"
    run use key="${other}"
  }
  run act ${other} ${LOGIN}
}

function use {
  param key: secret
  run act ${key}
}
`, "LOGIN="+token)
	s.expectPlan(`
  1  login
       if file "guest" exists
         other = ***
       if file "named" exists
         other = ***
         function use key=${key}
           act ${key}
       act ${other} ${LOGIN}
`, "login")
}

// A name that only gets a secret, as key in key = "Bearer ${TOKEN}", is no secret by itself, so its lines appear with the
// name of the secret (docs/language.md, sections 2.5 and 4.2).
func TestADryRunShowsTheLineInABlockThatGivesAValueWithASecretWithTheNameOfTheSecret(t *testing.T) {
	for name, one := range map[string]struct{ value, shown string }{
		"inside a text": {`"Bearer ${TOKEN}"`, `"Bearer ${TOKEN}"`},
		"by its name":   {"TOKEN", `"${TOKEN}"`},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, `
task call {
  env TOKEN: secret
  ready = file "x" exists
  if ready {
    key = `+one.value+`
  } else {
    key = "none"
  }
  run act ${key}
}
`, "TOKEN="+token)
			s.expectPlan(`
  1  call
       ready = file "x" exists
       if ready
         key = `+one.shown+`
       else
         key = "none"
       act ${key}
`, "call")
		})
	}
}

func TestADryRunShowsTheListAddOfAValueWithASecretWithTheNameOfTheSecret(t *testing.T) {
	s := newStage(t, `
task call {
  env TOKEN: secret
  v = run act id
  keys = ["a"]
  list keys add "${TOKEN}-${v}"
  run act ${keys...}
}
`, "TOKEN="+token)
	s.expectPlan(`
  1  call
       v = run act id
       list keys add "${TOKEN}-${v}"
       act ${keys...}
`, "call")
}
