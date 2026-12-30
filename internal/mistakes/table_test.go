//go:build mistakes && !windows

package mistakes

// mistake is a change that breaks one rule.
type mistake struct {
	rule     string
	file     string // where the mistake goes
	old, new string // old is in the file exactly once
	pkg      string
	test     string // the one that must fail
}

// table has the most likely mistake of each rule that matters most. Keep it short: a rule that the compiler, errcheck,
// exhaustive or nilerr checks needs no row.
//
// The mistakes run for real on the computer of a person. So no row can change code that deletes files or ends programs in
// a way that makes it reach more than before. A mistake there can only make dale do less, or say less.
var table = []mistake{
	// Secrets
	{
		rule: "a statement that writes a secret gives no other error, also when the parser stops in it",
		file: "internal/language/syntax/secret.go",
		old:  "return f.secretAt(d.Place) >= 0\n", new: "return f.secretAt(d.Place) >= 0 && d.ID == diagnostic.BadDefault\n",
		pkg: "cmd/dale", test: "TestWrittenSecretIsTheOnlyErrorOfItsStatementAlsoBeforeTheTypeCheck",
	},
	{
		rule: "a variable of the top that a task or a function declares secret shows no written value",
		file: "internal/language/syntax/backstop.go",
		old:  "\tif scope == 0 {\n\t\tfor _, names := range f.secretVariables {", new: "\tif false && scope == 0 {\n\t\tfor _, names := range f.secretVariables {",
		pkg: "cmd/dale", test: "TestWrittenSecretIsAVariableThatACalledFunctionDeclaresSecret",
	},
	{
		rule: "an error in a statement that touches a secret keeps its own text and shows no part of the line",
		file: "internal/language/syntax/secret.go",
		old:  "\t\treturn d\n\t}\n\treturn d.WithoutLine()\n}\n", new: "\t\treturn d\n\t}\n\treturn d\n}\n",
		pkg: "cmd/dale", test: "TestWrittenSecretStatementWithAnErrorKeepsItsOwnError",
	},
	{
		rule: "in a statement with an error, the name of any secret of the file hides the line, because the name of the callee can be the mistake",
		file: "internal/language/syntax/backstop.go",
		old:  "f.facts.isSecretOfTheFile(name) || ", new: "",
		pkg: "cmd/dale", test: "TestABrokenLineThatTouchesASecretShowsNoPartOfIt",
	},
	{
		rule: "a mistake of the file that only the plan finds, as an env in a block, shows no line that touches a secret",
		file: "internal/language/syntax/secret.go",
		old:  "if d.IsOfTheFile() {", new: "if d.ID == diagnostic.TaskAsProgram {",
		pkg: "cmd/dale", test: "TestAMistakeOfTheFileThatOnlyThePlanFindsShowsNoLineThatTouchesASecret",
	},
	{
		rule: "a comment that names a secret hides the line of an error, because the excerpt would show it",
		file: "internal/language/syntax/backstop.go",
		old:  "if comment != \"\" && at.Line <= line", new: "if comment == \"\" && at.Line <= line",
		pkg: "cmd/dale", test: "TestABrokenLineWhoseCommentTouchesASecretShowsNoPartOfIt",
	},
	{
		rule: "if a block or a line that the parser skips can declare a secret, no error of the file shows its line",
		file: "internal/language/syntax/scan.go",
		old:  "p.pos, _ = p.restOfLine()\n\t\tp.passOver(from, p.pos)\n", new: "p.pos, _ = p.restOfLine()\n\t\t_ = from\n",
		pkg: "internal/language/syntax", test: "TestABlockThatTheParserSkipsAndThatNamesTheTypeSecretHidesTheLineOfEachError",
	},
	{
		rule: "run NAME starts the program NAME, so its words are no values of a task NAME with a secret param",
		file: "internal/language/syntax/slot.go",
		old:  "\tif c.onlyFunction {\n\t\treturn []string{\"function \" + c.name}\n\t}\n", new: "",
		pkg: "cmd/dale", test: "TestWrittenSecretRuleLeavesTheWordsOfAProgramWithTheNameOfATask",
	},
	{
		rule: "a line that did not end shows no start of a secret",
		file: "internal/terminal/lines.go",
		old:  "masked, _ := l.secrets.maskOpen(string(line[:min(len(line), maxCode)]))", new: "masked := string(line[:min(len(line), maxCode)])",
		pkg: "internal/terminal", test: "TestUnfinishedSecretNeverShowsInTheLiveArea",
	},
	{
		rule: "a text that waits hides a secret that dale learns before the text goes out",
		file: "internal/terminal/common.go",
		old:  "if line.known == c.secrets.count() {", new: "if line.known <= c.secrets.count() {",
		pkg: "internal/terminal", test: "TestATextThatDaleKeepsHidesASecretThatItLearnsBeforeItWritesTheText",
	},
	{
		rule: "dale changes none of its own words, because the gap would tell a short secret",
		file: "internal/terminal/mask.go",
		old:  "parts = fromOutside(line, parts)", new: "",
		pkg: "cmd/dale", test: "TestAShortSecretChangesNoTextOfDale",
	},
	{
		rule: "a name that gets a secret tells it to the screen, and --dry-run hides what the file gives to the name of a secret",
		file: "internal/engine/eval/world.go",
		old:  "f.world.hide(secrets...)", new: "_ = secrets",
		pkg: "internal/engine/eval", test: "TestTheScreenLearnsASecretWhenAnythingInTheFrameGetsIt",
	},
	{
		rule: "fail with an empty secret shows its name and never says that it is empty",
		file: "internal/engine/run/steps.go",
		old:  "if text.Reveal() == \"\" && !text.HasSecret() {", new: "if text.Reveal() == \"\" {",
		pkg: "internal/engine/run", test: "TestAFailWithAnEmptySecretShowsItsNameAndNotThatItIsEmpty",
	},
	{
		rule: "dale finds a secret in the escapes of a URL, of JSON and of XML, and each text inside a JSON secret",
		file: "internal/terminal/reading.go",
		old:  "all = append(all, once...)", new: "",
		pkg: "internal/terminal", test: "TestASecretIsHiddenInTheEscapesOfARealProgram",
	},
	{
		rule: "an error of a pattern shows no value from outside, whose signs have a \\ that the screen does not know",
		file: "internal/language/value/pattern.go",
		old:  "if source.isWritten() {", new: "if source.secretName() == \"\" {",
		pkg: "cmd/dale", test: "TestAnErrorOfAPatternShowsNoValueFromOutside",
	},
	{
		rule: "a secret stays one in a function that reads its variable as a text",
		file: "internal/language/check/secret_warnings.go",
		old:  "if hasMark {", new: "if hasMark && to == nil {",
		pkg: "cmd/dale", test: "TestASecretThatAFunctionReadsAsATextStaysASecret",
	},
	{
		rule: "a variable that a called function declares secret is a secret in the caller, also with a value of the file",
		file: "internal/engine/eval/world.go",
		old:  "f.isDeclaredSecret(name.Name) || f.world.Project.IsCalledSecret(name) || check", new: "f.isDeclaredSecret(name.Name) || check",
		pkg: "cmd/dale", test: "TestAVariableThatACalledFunctionDeclaresSecretIsHiddenInTheCaller",
	},
	{
		rule: "no output of a program or a function that makes a secret and fails appears, also in an on error or from a function inside it",
		file: "internal/engine/run/steps.go",
		old:  "if s.secret && !output.HasSecret() {", new: "if s.secret && output.HasSecret() {",
		pkg: "cmd/dale", test: "TestTheOutputOfAFailureIsHiddenInAFunctionThatGivesASecret",
	},

	{
		rule: "--dry-run hides the value of a line whose name a later line gives to a secret",
		file: "internal/engine/plan/reach.go",
		old:  "if f.givesSecret(frame, name) {", new: "if false && f.givesSecret(frame, name) {",
		pkg: "cmd/dale", test: "TestADryRunHidesTheValueOfALineThatGoesToASecret",
	},

	{
		rule: "the name of a program holds no value of a call, so no plan, error or result shows it",
		file: "internal/language/check/commands.go",
		old:  "b.reportCallInOneWord(first)\n", new: "",
		pkg: "cmd/dale", test: "TestAValueInTheWordOfTheCallNeverShows",
	},
	{
		rule: "the error of a call in one word shows no part of the line when the callee takes a secret",
		file: "internal/language/check/commands.go",
		old:  "\tif b.project.takesSecret(name) {\n\t\td = d.WithoutLine()\n\t}\n", new: "",
		pkg: "cmd/dale", test: "TestALetterGluedToTheNameOfACallWithASecretShowsNoPartOfTheLine",
	},

	// Questions
	{
		rule: "no on error catches a final failure: a question without a yes, or a variable that a function needs",
		file: "internal/engine/run/ask.go",
		old:  "s.withCallers(f.problem), final: true}", new: "s.withCallers(f.problem)}",
		pkg: "cmd/dale", test: "TestNothingBelowAQuestionRunsWithoutAYes",
	},
	{
		rule: "a line below needs decides its question only after the needed tasks",
		file: "internal/engine/plan/reach.go",
		old:  "f.steps(frame.Clone(), branch.Body.Steps, &moment{waits: waits}, true)", new: "f.steps(frame.Clone(), branch.Body.Steps, now, true)",
		pkg: "cmd/dale", test: "TestAQuestionBelowNeedsSeesWhatTheNeededTaskMade",
	},
	{
		rule: "a question below the needs of a task that surely fails asks for no person, and the call names the failure",
		file: "internal/engine/plan/reach.go",
		old:  "f.task.failsAfter = group.Tasks[i]\n\t\t\t}\n\t\t\treturn outcome{ends: true, fails: true}", new: "f.task.failsAfter = group.Tasks[i]\n\t\t\t}\n\t\t\treturn outcome{}",
		pkg: "cmd/dale", test: "TestNoLineBelowTheNeedsOfATaskThatSurelyFailsRunsOrAsks",
	},

	// False success
	{
		rule: "a task whose need failed fails too, and does not look like a task with nothing to do",
		file: "internal/engine/run/task.go",
		old:  "\t\t\t\tk.failAfter(line)\n", new: "",
		pkg: "cmd/dale", test: "TestATaskWhoseNeedFailedFailedTooAndSaysWhichNeed",
	},
	{
		rule: "--dry-run refuses a task that a step runs as a program, as the run does",
		file: "cmd/dale/project.go",
		old:  "if err := plan.NoTaskAsProgram(p.check, planned.Uses); err != nil {", new: "if err := plan.NoTaskAsProgram(p.check, nil); err != nil {",
		pkg: "cmd/dale", test: "TestADryRunRefusesATaskThatAStepRunsAsAProgramWithTheErrorOfTheRun",
	},
	{
		rule: "a step that a limit, a Ctrl-C or a refusal of the system ends is a failure of the step and of the call, also with the code 0",
		file: "internal/engine/run/command.go",
		old:  "if exit.Err != nil {", new: "if exit.Err != nil && exit.Code != 0 {",
		pkg: "internal/engine/run", test: "TestARefusalOfTheSystemIsNeverASuccessAndHasItsReason",
	},
	{
		rule: "an output that was not written does not give 0, also if dale stopped a program because of it",
		file: "cmd/dale/main.go",
		old:  "return max(code, 1)", new: "return code",
		pkg: "cmd/dale", test: "TestAnOutputThatCannotBeWrittenIsAnErrorAndStopsTheCall",
	},
	{
		rule: "what dale could not know is an error, and not a no: an exists that the system does not let look, or a question about a value that is neither yes nor no",
		file: "internal/system/files.go",
		old:  "return 0, false, refused(read, path, err)", new: "return 0, false, nil",
		pkg: "internal/system", test: "TestOnlyWhatIsNotThereIsANo",
	},
	{
		rule: "the examples of the website cannot stop running in silence",
		file: "internal/docstest/website_test.go",
		old:  "report(t, runAll(all))", new: "report(t, runAll(all[:0]))",
		pkg: "internal/docstest", test: "TestTheExamplesOfTheWebsiteRunAsThePagesShow",
	},
	{
		rule: "--check counts the same task with another value as another task, as the call does",
		file: "internal/engine/plan/size.go",
		old:  "return len(call.Args) > 0 })", new: "return len(call.Args) < 0 })",
		pkg: "cmd/dale", test: "TestTheCheckCountsTheSameTaskWithAnotherValueAsAnotherTask",
	},

	// Lost lines
	{
		rule: "the kept output of a program that fails appears, also if its block uses @output",
		file: "internal/engine/run/command.go",
		old:  "return i.keep && !isHandled && !i.secret && !s.secret", new: "return i.capture && !isHandled && !i.secret && !s.secret",
		pkg: "cmd/dale", test: "TestTheKeptOutputOfAProgramThatFailsAppearsOnce",
	},
	{
		rule: "a try that the time cuts in silence does not hide the output of the one before",
		file: "internal/engine/run/command.go",
		old:  "w.close(failed && !s.secret && (!exit.TimedOut || w.wrote.Load()))", new: "w.close(failed && !s.secret)",
		pkg: "cmd/dale", test: "TestATryThatTheTimeCutsInSilenceLeavesTheOutputOfTheOneBefore",
	},
	{
		rule: "a line that the parser skips without an error stops the file",
		file: "internal/language/syntax/parse.go",
		old:  "if p.lostLine == 0 || slices.ContainsFunc(p.diagnostics, stopsAll) {", new: "if p.lostLine >= 0 || slices.ContainsFunc(p.diagnostics, stopsAll) {",
		pkg: "internal/language/syntax", test: "TestALineThatTheParserSkipsWithNoErrorIsADefectOfDale",
	},
	{
		rule: "the words after the } of a task with an error have their own error",
		file: "internal/language/syntax/parse.go",
		old:  "p.readDefinition(file)\n\t\tp.reported = around\n\t\tp.endLine()", new: "p.readDefinition(file)\n\t\tp.endLine()\n\t\tp.reported = around",
		pkg: "internal/language/syntax", test: "TestTheWordsAfterTheBraceOfATaskWithAnErrorHaveTheirOwnError",
	},

	// Waits and limits
	{
		rule: "a task waits while other programs use the cores, also if the tasks of a group ask some microseconds apart",
		file: "internal/engine/run/gate.go",
		old:  "now.CPUAt.Sub(g.cpu.at) >= cpuEvery", new: "now.CPUAt.Sub(g.cpu.at) > 0",
		pkg: "internal/engine/run", test: "TestTheFirstGroupLeavesTheCoresOfOtherProgramsAlone",
	},
	{
		rule: "a longer timeout inside a function or a check does not replace the one around it",
		file: "internal/engine/run/command.go",
		old:  "if a != nil && a.at.Before(b.at) {", new: "if a == b {",
		pkg: "cmd/dale", test: "TestALongerTimeoutInsideAFunctionDoesNotReplaceTheOneAroundIt",
	},
	{
		rule: "each wait ends at the timeout",
		file: "internal/engine/run/wait.go",
		old:  "if s.limit != nil {", new: "if s.limit != nil && s.cleanup {",
		pkg: "internal/engine/run", test: "TestAWaitEndsAtTheFirstOfWhatComesTheLimitAndCtrlC",
	},
	{
		rule: "three quick Ctrl-C end dale, also if its own work hangs",
		file: "cmd/dale/main.go",
		old:  "go endByForce(programs.Forced(), view)", new: "",
		pkg: "cmd/dale", test: "TestThreeQuickCtrlCEndADaleWhoseOwnWorkHangs",
	},

	{
		rule: "dale writes the output of an on exit, so no reader cuts it or holds it",
		file: "internal/engine/run/command.go",
		old:  "raw != nil && cleanup && hasReader(r.Out) {", new: "raw != nil && cleanup && r.oneOutput {",
		pkg: "cmd/dale", test: "TestAnOutputOfAnOnExitThatCannotBeWrittenIsAnError",
	},

	// What a function gets from its caller
	{
		rule: "a Ctrl-C does not stop a function of an on exit",
		file: "internal/engine/run/command.go",
		old:  "inside.exits, inside.cause = nil, diagnostic.Text{}", new: "inside.exits, inside.cause, inside.cleanup = nil, diagnostic.Text{}, false",
		pkg: "cmd/dale", test: "TestACtrlCDoesNotStopAFunctionOfAnOnExit",
	},

	{
		rule: "a Ctrl-C at the birth of a program of an on exit does not cut the cleanup",
		file: "internal/engine/process/tree_unix.go",
		old:  "status.Signaled() && slices.Contains(birthSignals, status.Signal())", new: "false && slices.Contains(birthSignals, status.Signal())",
		pkg: "internal/engine/process", test: "TestACtrlCAtTheBirthOfAProgramOfTheCleanupDoesNotCutIt",
	},
	{
		rule: "a program of an on exit that ran and then ended by a signal does not start again",
		file: "internal/engine/process/copy_unix.go",
		old:  "if became || !c.Cleanup {", new: "if became && false || !c.Cleanup {",
		pkg: "internal/engine/process", test: "TestAProgramOfTheCleanupThatRanAndEndedByASignalDoesNotStartAgain",
	},
	{
		rule: "a copy of dale that ended before it became the program of an on exit is a start error, never its result",
		file: "internal/engine/process/tree_unix.go",
		old:  "if !isLostBirth(ended) {", new: "if !isLostBirth(ended) && false {",
		pkg: "internal/engine/process", test: "TestACopyThatEndsBeforeTheProgramIsAStartErrorAndNeverItsResult",
	},
	{
		rule: "dale relies on the guardian only after it wrote that it started, because a Ctrl-C can end it at its birth",
		file: "internal/engine/process/guardian_unix.go",
		old:  "err == nil && string(sign) == becomes {", new: "true || err == nil && string(sign) == becomes {",
		pkg: "internal/engine/process", test: "TestACtrlCAtTheBirthOfTheGuardianDoesNotLoseIt",
	},

	// The root
	{
		rule: "the search of the root uses no folder and no tasks.dale of another owner",
		file: "internal/system/root.go",
		old:  "if err != nil || search.OtherOwner {", new: "if err != nil {",
		pkg: "internal/system", test: "TestTheSearchOfTheRootEndsBeforeAFolderOfAnotherOwner",
	},
	{
		rule: "a tasks.dale that dale cannot use never gives way to the one above",
		file: "internal/system/root.go",
		old:  "_, err := os.Lstat(path)", new: "_, err := os.Stat(path)",
		pkg: "cmd/dale", test: "TestATasksDaleThatCannotBeUsedNeverGivesWayToTheOneAbove",
	},
}
