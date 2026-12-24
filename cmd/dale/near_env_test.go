package main

import (
	"strings"
	"testing"
)

const regionFile = `
task prepare {
  run act prepare
}

task deploy {
  env REGION: text = "us-east-1"
  needs prepare
  run act deploy ${REGION}
}
`

func TestAnAlmostEqualNameInTheEnvironmentStopsACallThatWouldUseTheDefault(t *testing.T) {
	output, order := newStage(t, regionFile, "REGON=s3cr3t").perform(2, nil, "deploy")
	expectOrder(t, order)
	expectText(t, output, `error: the environment variable REGION is not set, but REGON is
  Cause: deploy would use the default of REGION, and the two names are almost the same
  Next: rename REGON to REGION.
        If both names are right, set REGION too, also when you want its default`)
	if strings.Contains(output, "s3cr3t") {
		t.Errorf("the output has the value of REGON:\n%s", output)
	}
}

func TestAPersonWhoNeedsBothNamesSetsTheDeclaredOne(t *testing.T) {
	_, order := newStage(t, regionFile, "REGON=x", "REGION=us-east-1").perform(0, nil, "deploy")
	expectOrder(t, order, "prepare", "deploy us-east-1")

	_, order = newStage(t, regionFile, "REGON=x", "REGION=").perform(0, nil, "deploy")
	expectOrder(t, order, "prepare", "deploy us-east-1")
}

func TestANameThatTheFileAlsoDeclaresIsNoMistake(t *testing.T) {
	other := "\ntask old {\n  env REGON: text\n  run act old ${REGON}\n}\n"
	_, order := newStage(t, regionFile+other, "REGON=x").perform(0, nil, "deploy")
	expectOrder(t, order, "prepare", "deploy us-east-1")
}

func TestTheErrorOfAMissingVariableShowsAnAlmostEqualName(t *testing.T) {
	file := strings.Replace(regionFile, ` = "us-east-1"`, "", 1)
	output, _ := newStage(t, file, "REGON=x").perform(2, nil, "deploy")
	expectText(t, output, "deploy needs the environment variable REGION")
	expectText(t, output, "Next: the environment has REGON. If it is this variable, rename it to REGION")
}

func TestTheCheckOnlyWarnsAboutAnAlmostEqualName(t *testing.T) {
	output, _ := newStage(t, regionFile, "REGON=x").perform(0, nil, "--check")
	expectText(t, output, "warning: the environment variable REGION is not set, but REGON is")
}
