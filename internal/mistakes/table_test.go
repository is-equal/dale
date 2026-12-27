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
		rule: "the output of a program hides a secret",
		file: "internal/terminal/mask.go",
		old:  "return s.line(diagnostic.Outside(line))", new: "return s.line(diagnostic.FromFile(line))",
		pkg: "internal/terminal", test: "TestSecretIsHiddenWhereverTheProgramCutsIt",
	},
	{
		rule: "a line that did not end shows no start of a secret",
		file: "internal/terminal/lines.go",
		old:  "masked, _ := l.secrets.maskOpen(string(line[:min(len(line), maxCode)]))", new: "masked := string(line[:min(len(line), maxCode)])",
		pkg: "internal/terminal", test: "TestUnfinishedSecretNeverShowsInTheLiveArea",
	},
	{
		rule: "print hides a secret",
		file: "internal/terminal/common.go",
		old:  "return c.secrets.line(line)", new: "return shown(line.Raw())",
		pkg: "cmd/dale", test: "TestNoExitOfTextShowsASecret",
	},
	{
		rule: "a text that waits hides a secret that dale learns before the text goes out",
		file: "internal/terminal/common.go",
		old:  "if line.known == c.secrets.count() {", new: "if line.known <= c.secrets.count() {",
		pkg: "internal/terminal", test: "TestATextThatDaleKeepsHidesASecretThatItLearnsBeforeItWritesTheText",
	},
	{
		rule: "an error of dale hides a secret",
		file: "internal/terminal/common.go",
		old:  "l.short(c.secrets.show(text))", new: "l.short(shown(text.Raw()))",
		pkg: "internal/terminal", test: "TestMessagesOfDaleHideSecrets",
	},
	{
		rule: "dale changes none of its own words, because the gap would tell a short secret",
		file: "internal/terminal/mask.go",
		old:  "parts = fromOutside(line, parts)", new: "",
		pkg: "cmd/dale", test: "TestAShortSecretChangesNoTextOfDale",
	},
	{
		rule: "a name that gets a secret tells it to the screen",
		file: "internal/engine/eval/world.go",
		old:  "f.world.hide(secrets...)", new: "_ = secrets",
		pkg: "internal/engine/eval", test: "TestTheScreenLearnsASecretWhenAnythingInTheFrameGetsIt",
	},
	{
		rule: "an error before the first step hides the secrets of the environment",
		file: "cmd/dale/project.go",
		old:  "plan.TellSecrets(world, env, task)", new: "_ = task",
		pkg: "cmd/dale", test: "TestAnErrorBeforeTheFirstStepHidesEachSecretThatTheCallReaches",
	},
	{
		rule: "a program that makes a secret and fails shows no output",
		file: "internal/engine/run/command.go",
		old:  "return i.keep && !isHandled && !i.secret && !s.secret", new: "return i.keep && !isHandled && !s.secret",
		pkg: "cmd/dale", test: "TestTheOutputOfASecretStaysHiddenWhenItsProgramFails",
	},
	{
		rule: "dale finds a secret in the escapes of a URL, of JSON and of XML",
		file: "internal/terminal/reading.go",
		old:  "all = append(all, once...)", new: "",
		pkg: "internal/terminal", test: "TestASecretIsHiddenInTheEscapesOfARealProgram",
	},
	{
		rule: "dale hides the base64 of a secret",
		file: "internal/terminal/mask.go",
		old:  "encoded, first := k.encoded(reading.text)", new: "encoded, first := []span(nil), len(reading.text)",
		pkg: "internal/terminal", test: "TestASecretInBase64OrHexIsHiddenAtAnyWidthOfTheLines",
	},
	{
		rule: "dale hides each text inside a JSON secret",
		file: "internal/language/jsondoc/pieces.go",
		old:  "if pieces := inDocument(secret); len(pieces) > 0 {", new: "if pieces := inDocument(secret); len(pieces) < 0 {",
		pkg: "internal/language/jsondoc", test: "TestEachTextOfAJSONSecretOfSeveralLinesIsHidden",
	},
	{
		rule: "a JSON secret without a text or a number is hidden too",
		file: "internal/language/jsondoc/pieces.go",
		old:  "if pieces := inDocument(secret); len(pieces) > 0 {", new: "if pieces := inDocument(secret); len(pieces) > 0 || secret[0] == '{' {",
		pkg: "internal/language/jsondoc", test: "TestEachTextAndNumberOfASecretHasAPiece",
	},

	// Questions
	{
		rule: "a question that the plan forgot comes at its line",
		file: "internal/engine/run/ask.go",
		old:  "if k.approved[step] {", new: "if k.approved[step] || step != nil {",
		pkg: "cmd/dale", test: "TestNothingBelowAQuestionRunsWithoutAYes",
	},
	{
		rule: "a line below needs decides its question only after the needed tasks",
		file: "internal/engine/plan/questions.go",
		old:  "\tnow.AtStart = false\n", new: "",
		pkg: "cmd/dale", test: "TestAQuestionBelowNeedsSeesWhatTheNeededTaskMade",
	},

	// False success
	{
		rule: "a limit or a Ctrl-C during the last step is no success",
		file: "internal/engine/run/steps.go",
		old:  "return s.over() // the last step can be one that nothing stops", new: "return nil",
		pkg: "internal/engine/run", test: "TestTheLastStepIsNoSuccessIfItsTimeEndedOrACtrlCCameWhileItRan",
	},
	{
		rule: "a program that dale could not stop is a failure of its step, also with the code 0",
		file: "internal/engine/run/command.go",
		old:  "if exit.Err != nil {", new: "if exit.Err != nil && exit.Code != 0 {",
		pkg: "internal/engine/run", test: "TestARefusalOfTheSystemIsNeverASuccessAndHasItsReason",
	},
	{
		rule: "a call that leaves a program alive does not give 0",
		file: "cmd/dale/project.go",
		old:  "return max(code, 1)", new: "return code",
		pkg: "cmd/dale", test: "TestACallThatLeavesAProgramAliveIsNeverASuccess",
	},
	{
		rule: "an output that was not written does not give 0",
		file: "cmd/dale/main.go",
		old:  "return max(code, 1)", new: "return code",
		pkg: "cmd/dale", test: "TestAnOutputThatCannotBeWrittenIsAnErrorAndStopsTheCall",
	},
	{
		rule: "a program that dale stopped because its error output is lost does not give 0",
		file: "internal/engine/run/command.go",
		old:  "r.Screen.Raw(terminal.Stderr, r.oneOutput || !cleanup)", new: "r.Screen.Raw(terminal.Stderr, r.oneOutput)",
		pkg: "cmd/dale", test: "TestALostErrorOutputStopsTheCallAndIsNoFailureOfTheProgram",
	},
	{
		rule: "a call that the end of its reader cut does not give 0",
		file: "cmd/dale/main.go",
		old:  "Code: 128 + int(syscall.SIGPIPE), Mild: true", new: "Mild: true",
		pkg: "cmd/dale", test: "TestAStepThatDidNotRunBecauseTheReaderWentAwayGives141EachTime",
	},
	{
		rule: "exists is an error, and not a no, if the system does not let dale look",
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
		old:  "w.close(failed && (!exit.TimedOut || w.wrote.Load()))", new: "w.close(failed)",
		pkg: "cmd/dale", test: "TestATryThatTheTimeCutsInSilenceLeavesTheOutputOfTheOneBefore",
	},
	{
		rule: "a setting out of its place is an error",
		file: "internal/language/syntax/block.go",
		old:  "p.unexpected(t, cause)\n\tp.skipStatement()", new: "p.skipStatement()",
		pkg: "internal/language/syntax", test: "TestEachMistakeHasItsErrorAtTheWrongPiece",
	},
	{
		rule: "a line that the parser skips without an error stops the file",
		file: "internal/language/syntax/parse.go",
		old:  "if p.lostLine == 0 || len(p.diagnostics) > 0 {", new: "if p.lostLine == 0 || len(p.diagnostics) >= 0 {",
		pkg: "internal/language/syntax", test: "TestALineThatTheParserSkipsWithNoErrorIsADefectOfDale",
	},

	// Waits and limits
	{
		rule: "the timeout of a run ends its program",
		file: "internal/engine/run/command.go",
		old:  "if s.limit != nil {", new: "if s.limit != nil && s.cleanup {",
		pkg: "cmd/dale", test: "TestATimeoutEndsTheProgramAndTheTaskWithOne",
	},
	{
		rule: "a longer timeout inside a function does not replace the one around it",
		file: "internal/engine/run/command.go",
		old:  "if a != nil && a.at.Before(b.at) {", new: "if a == b {",
		pkg: "cmd/dale", test: "TestALongerTimeoutInsideAFunctionDoesNotReplaceTheOneAroundIt",
	},
	{
		rule: "the timeout of a check reaches its tries",
		file: "internal/engine/run/check.go",
		old:  "true, tries, nearest(s.limit, mine)", new: "true, tries, s.limit",
		pkg: "cmd/dale", test: "TestTheOnErrorOfACheckHasTheOutputOfTheLastTry",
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
		rule: "a function gets the timeout around its call",
		file: "internal/engine/run/command.go",
		old:  "inside.folder, inside.exits, inside.cause = folder{}, nil, diagnostic.Text{}", new: "inside.folder, inside.exits, inside.cause, inside.limit = folder{}, nil, diagnostic.Text{}, nil",
		pkg: "cmd/dale", test: "TestATimeoutReachesTheProgramsOfAFunctionAndItsOnExitStillRuns",
	},
	{
		rule: "a Ctrl-C does not stop a function of an on exit",
		file: "internal/engine/run/command.go",
		old:  "inside.folder, inside.exits, inside.cause = folder{}, nil, diagnostic.Text{}", new: "inside.folder, inside.exits, inside.cause, inside.cleanup = folder{}, nil, diagnostic.Text{}, false",
		pkg: "cmd/dale", test: "TestACtrlCDoesNotStopAFunctionOfAnOnExit",
	},
	{
		rule: "a function inside one that gives a secret shows no output",
		file: "internal/engine/run/command.go",
		old:  "s.quiet || i.quiet, s.secret || i.secret, s.isHandling()", new: "s.quiet || i.quiet, i.secret, s.isHandling()",
		pkg: "cmd/dale", test: "TestAFunctionInsideOneThatGivesASecretShowsNoOutput",
	},

	// The root
	{
		rule: "the search of the root ends before a folder of another owner",
		file: "internal/system/root.go",
		old:  "if err != nil || search.OtherOwner {", new: "if err != nil {",
		pkg: "internal/system", test: "TestTheSearchOfTheRootEndsBeforeAFolderOfAnotherOwner",
	},
	{
		rule: "a tasks.dale of a folder above has the owner of its folder",
		file: "internal/system/root.go",
		old:  "if file != folder {", new: "if file != folder && ofLink {",
		pkg: "internal/system", test: "TestAFileOfAFolderAboveIsRefusedIfItsOwnerIsNotTheOneOfItsFolder",
	},
	{
		rule: "a tasks.dale that dale cannot use never gives way to the one above",
		file: "internal/system/root.go",
		old:  "_, err := os.Lstat(path)", new: "_, err := os.Stat(path)",
		pkg: "internal/system", test: "TestTheClosestTasksDaleDecidesAlsoIfItIsNoFile",
	},
}
