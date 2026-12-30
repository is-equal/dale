package diagnostic

import (
	"regexp"
	"sync"
)

// placeholder is a hole such as <name>, which New fills.
var placeholder = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`<[a-z]+>`) })

// neverOutside has the holes that only dale or tasks.dale fills: a number, a name of the file, or words of the code. New
// takes the value of another hole as one from outside, so that the screen hides a secret in it.
var neverOutside = map[string]bool{
	"action": true, "caller": true, "code": true, "command": true, "goal": true, "kind": true, "line": true, "lock": true,
	"name": true, "options": true, "param": true, "readers": true, "task": true, "tasks": true, "time": true,
	"variable": true, "verb": true, "written": true,
}

// entry has the texts of an error. If the cause depends on the case, the entry has the most common one, or none,
// and the caller gives the right one with Because.
type entry struct {
	when       stage
	severity   Severity
	message    string
	cause      string
	suggestion string
	// variants has examples of the other messages and causes that a caller gives in the place of the ones above.
	variants []string
	// onlyItsTask is for an error that only says that a task or a function is unfinished or has something left over. dale
	// understood the rest of the file, so the error stops --check and the calls that reach it, and no other call. An error
	// that makes the file itself uncertain, such as a wrong word or a name that is taken twice, never has this mark.
	onlyItsTask bool
	// code is the exit code. 0 means 2 in an error, because 2 is the code of a mistake that dale finds. A program
	// that fails gives its own code, and a program that is missing in the middle of a task gives 127.
	code int
}

func (e entry) template() string { return e.message + e.cause + e.suggestion }

// stage is when dale finds an error. An error can have more than one.
type stage int

const (
	inRead    stage = 1 << iota // in the grammar, when dale reads the file
	inCheck                     // in the file, before anything runs
	inCall                      // in the command line
	beforeRun                   // in the environment and the computer, before the first program starts
	inRun                       // while a task runs
	inReport                    // only in dale --check
)

// lineNotShown is the note of a problem whose statement names a secret, see Problem.WithoutLine.
const lineNotShown words = "the line is not shown, because it names a secret"

// untilThen has the way of today for the words of a later version that people miss most. New puts it in the cause of TooEarly.
var untilThen = map[string]string{
	"download":   "until then, a program does it, as in run curl --fail --location --output FILE URL",
	"file write": "until then, give the text to a program that writes it, as in quiet run tee notes.txt { with stdin inside",
	"list join":  `until then, join the items in a for, as in names = "${names} ${name}"`,
	"lock":       "until then, no word makes a task wait for another call of dale",
	"number":     `until then, a text holds it, as in "8080"`,
	"request":    "until then, a program does it, as in run curl --fail --request METHOD URL",
	"spawn":      "until then, use a program that starts it in the background, as in run docker compose up --detach",
}

var table = map[ID]entry{
	NotInLanguage:    {when: inRead, message: "<sign> is not part of the language", variants: []string{`two values are compared with is`}},
	ShellSign:        {when: inRead, message: "<sign> is not part of the language", cause: "run starts one program directly, without a shell"},
	ShellVariable:    {when: inRead, message: "$<name> is not a value", cause: "dale does not read shell variables", suggestion: "${<suggestion>}"},
	ShellCommand:     {when: inCheck | beforeRun | inRun, message: "run does not start a shell with a command inside", cause: "a shell hides failures, and dale cannot check what is in the text", suggestion: "one run for each command, or a script file: run ./scripts/name.sh"},
	NeedsBraces:      {when: inCheck, message: "$<name> needs braces", cause: "<name> is a value, and in a command a value is ${<name>}", suggestion: "${<name>}"},
	OnlyNameInBraces: {when: inRead, message: "only a name goes inside ${ }", cause: "<action> gives back a value, so give it a name first", variants: []string{`the name goes without spaces inside ${ }`}},
	NoBracesHere:     {when: inRead, message: "a <kind> in <word> has no ${ }", cause: "<word> takes the plain name", suggestion: "<name>"},
	BadEscape:        {when: inRead, message: "<escape> is not an escape", cause: `the escapes are \n, \t, \", \\ and \$. A pattern goes between / and /`},
	SingleQuote:      {when: inRead, message: "' is not a quote in dale", suggestion: "<text>"},
	OpenQuote:        {when: inRead, message: `this text has no closing "`, cause: `a text in " stays on one line`, suggestion: `"""`},
	OpenLong:         {when: inRead, message: `this """ is never closed`},
	PatternNeeded:    {when: inRead, message: "<action> needs a pattern", cause: "a text in quotes is not a pattern", suggestion: "<pattern>"},
	OpenPattern:      {when: inRead, message: "this pattern has no closing /", cause: `a / inside a pattern is written \/`},
	EmptyPattern:     {when: inRead | inRun, message: "this pattern is empty"},
	PatternLetter:    {when: inRead, message: "<letter> is not a letter of a pattern", cause: "the letters are g, i, m and s"},
	HiddenSign:       {when: inRead, message: "an invisible character does not go here", cause: "it is <sign>"},
	NoUnit:           {when: inRead, message: "<number> has no unit", cause: "a time has a unit, as in 500ms, 10s, 5m or 1h", suggestion: "<time>"},
	ChoiceComma:      {when: inRead, message: "choices are separated by or"},
	MixedIndent:      {when: inRead, message: "the lines of this text start with tabs and with spaces", cause: "dale takes out the blanks that all the lines have, so start each line with the same ones"},
	BadContinuation:  {when: inRead, message: `nothing comes after \`},
	NotExpected:      {when: inRead, message: "<piece> is not expected here", cause: "<cause>"},
	TextNeedsQuotes:  {when: inCheck, message: "a text needs quotes", cause: "without quotes, <name> is the name of a value", suggestion: "<text>"},
	NotAValue:        {when: inRead, message: "<piece> is not a value", cause: "a path goes in quotes", suggestion: `"<piece>"`},
	NotAStep:         {when: inRead, message: "<word> is not a step", cause: "a program needs run before its name", suggestion: "<step>"},
	ProgramAsValue:   {when: inRead, message: "<program> is not a value", cause: "a program needs run before its name", suggestion: "run <program> …", variants: []string{`print is a word of dale, and it gives back no value`}},
	NoCommand:        {when: inRead, message: "<word> has no command"},
	AssignInRun:      {when: inRead, message: "<piece> is not a program", cause: "a variable of a program has its own line, before the run"},
	QuietOrder:       {when: inCheck, message: "quiet is not a program", cause: "quiet comes before run, as in quiet run npm test"},
	CdNoEffect:       {when: inCheck, message: "cd has no effect here", cause: "each run starts a new program", suggestion: `in "<folder>" run …`},
	NoBlock:          {when: inRead, message: "<piece> has no {", cause: "a block opens with { at the end of the line"},
	OpenBlock:        {when: inRead, message: "the block of line <line> has no }"},
	EmptyBlock:       {when: inRead, onlyItsTask: true, message: "<block> has no step", cause: "<cause>"},
	UnknownBlock:     {when: inRead, message: "this block does not exist", cause: "the block for the end of a task is on exit", suggestion: "<block>"},
	MissingPart:      {when: inRead, message: "<word> is missing", cause: "<cause>"},
	NoText:           {when: inRead, message: "<word> has no text", cause: "<cause>"},
	NoElse:           {when: inRead, message: "if has no else", cause: "<name> needs a value in both cases"},
	NoSeparator:      {when: inRead, message: "join has no separator", cause: "the separator goes in quotes, after join"},
	PadSide:          {when: inRead, message: "pad needs a side", cause: "the side is left or right"},
	NowForm:          {when: inRead, message: "now needs a form", cause: `the forms are "utc", "file"`},
	UnknownForm:      {when: inCheck, message: `"<form>" is not a form of now`, cause: `the forms are "utc", "file"`},
	UnknownAction:    {when: inRead, message: "<word> is not an action of <family>", suggestion: "<action>"},
	PathFirst:        {when: inRead, message: "<word> is not a path", cause: "the path comes right after <family>"},
	NeedsFamily:      {when: inRead, message: "<action> needs <family> before <name>", suggestion: "<family> <name> <action>"},
	LockQuotes:       {when: inRead, message: "the name of a lock has no quotes", cause: "it is a name, like the name of the task"},
	JSONColon:        {when: inRead, message: ": does not go here", cause: "a field of json takes =, as in text = message"},
	Comma:            {when: inRead, message: "needs has no comma", cause: "write one task in each line, also inside needs parallel { }"},
	Parentheses:      {when: inRead, message: "and with or needs parentheses", cause: "it can be <question>"},
	NotWithIs:        {when: inRead, message: "not does not go before a comparison", suggestion: "<comparison>"},
	NotAQuestion:     {when: inCheck, message: "<piece> is not a question", cause: "<word> joins two questions", suggestion: "<question>"},
	RunInIf:          {when: inRead, message: "run does not go inside <word>", cause: "a command that fails would look like the answer no"},
	ChangeInIf:       {when: inRead, message: "<action> does not go inside if", cause: "if only asks, and <action> changes something"},
	NameFirst:        {when: inRead, message: "<word> does not go inside if", cause: "with <word>, the question has two readings", suggestion: "give the action a name in the line before"},
	ActionRight:      {when: inRead, message: "an action goes on the left of is"},
	XOnlyIs:          {when: inRead, message: "<version> works only with is", suggestion: "<comparison>"},
	NotANumberHere:   {when: inRead, message: "<piece> is not a number", cause: "size counts bytes", suggestion: "<number>"},
	TooEarly:         {when: inCheck, message: "<word> comes in version <version>"},
	UnknownStep:      {when: beforeRun | inRun | inReport, message: "dale does not know what this step does", cause: "this is a defect of dale, and not of your file"},

	IncludeLate:    {when: inCheck, message: "include comes after <piece>", cause: "include goes at the top of the file"},
	ValueLate:      {when: inCheck, message: "<name> comes after a task", cause: "values for the whole file go at the top"},
	HelpLate:       {when: inCheck, message: "help comes after a step", cause: "help goes before the first step, with param and needs", variants: []string{`another help is not expected here`, `a task has only one`}},
	EnvPlace:       {when: inCheck, message: "env <name> does not go inside this block", cause: "dale reads the variables before the first step, so this line goes at the start of the task or of the function, or in an if there"},
	ParamLate:      {when: inCheck, message: "<word> comes after a step", cause: "the start of a task shows what it asks for"},
	NeedsLate:      {when: inCheck, message: "needs comes after a step", cause: "before needs go only name = …, print, confirm, fail, return, and an if with only these"},
	ConfirmPlace:   {when: inCheck, message: "confirm does not go inside <block>", cause: "nobody may be there to answer", variants: []string{`ship asks with confirm, and confirm does not go inside on error`, `check repeats its command, so the same question could come many times`}},
	RunAtTop:       {when: inCheck, message: "<word> goes inside a task or a function", cause: "dale opens the file without running anything"},
	NeverRuns:      {when: inCheck, onlyItsTask: true, message: "this step never runs", cause: "<cause>", variants: []string{`fail always stops the task`, `return always ends the task`}},
	OnErrorOutside: {when: inCheck, message: "on error is outside a command", cause: "on error goes inside the { } of one command"},
	OnExitLast:     {when: inCheck, onlyItsTask: true, message: "no step comes after on exit", cause: "on exit protects only the steps below it"},
	OnExitPlace:    {when: inCheck, message: "on exit does not go inside <block>", cause: "it goes in the body of a task or of a function, in an if or in an in"},
	SkipOutside:    {when: inCheck, message: "skip is outside a for", cause: "skip goes to the next item, and here there is no list"},
	ReturnInTask:   {when: inRead, message: "a task cannot return a value", cause: "only a function returns a value"},
	WaitNoSpawn:    {when: inCheck, message: "wait has no spawn before it", cause: "wait keeps the programs of spawn running"},
	WaitValue:      {when: inRead, message: "wait takes no value", cause: "it stays until Ctrl-C. To wait until a program is ready, use check"},
	SpawnPlace:     {when: inCheck, message: "<word> goes in the body of a task"},
	NoTimeout:      {when: inRead, message: "check has no timeout", cause: "without a timeout, the task could wait forever"},
	CheckValue:     {when: inCheck, message: "<name> is a value, and check needs a command", cause: "its value is the same in each try. Use a function that reads it again"},
	NoStdinHere:    {when: inCheck, message: "<word> does not go here", cause: "<cause>", variants: []string{`a function is not a program`}},
	StdoutOutput:   {when: inCheck, message: "@output does not go with stdout file", cause: "the output goes to the file"},
	StdoutForm:     {when: inRead, message: "stdout needs file", suggestion: "stdout file <path>"},

	NoValue:            {when: inCheck, message: "<name> does not exist", cause: "no line gives it a value", suggestion: "<suggestion>", variants: []string{`the values that dale gives begin with @`, `@home comes in version 0.2`, `dale has no value with this name`, `a calculation has a space on each side of its sign`}},
	NotYet:             {when: inCheck, message: "<name> does not exist yet", cause: "the plan gives the params to the needed tasks before any line runs", variants: []string{`line 4 gives it its first value`, `no line above gives it a value`}},
	MaybeNoValue:       {when: inCheck, message: "<name> can have no value here", cause: "<name> gets a value only if <question>. Give it one before that block"},
	NotHere:            {when: inCheck, message: "<name> does not exist here", cause: "<cause>", variants: []string{`it exists only inside on exit and on error`, `it exists only inside the { } of a command`}},
	NeverUsed:          {when: inCheck, onlyItsTask: true, message: "<name> is never used"},
	ResultUnused:       {when: inCheck, onlyItsTask: true, message: "the result of <action> is not used", cause: "<action> gives back a value, and no name keeps it"},
	NameTaken:          {when: inCheck, message: "the <kind> <name> already exists", cause: "<place> has a <other> with this name"},
	BadName:            {when: inRead | inCheck, message: "<name> cannot be the name of a <kind>", cause: "use only lower-case letters, digits and _", suggestion: "<suggestion>", variants: []string{`use only lower-case letters, digits, - and _`, `a name has only the letters a to z, digits and _, without accents`, `a name has only the letters a to z, digits, - and _, without accents`}},
	TooSimilar:         {when: inCheck, message: "<name> and <other> are too similar", cause: "they differ only in - and _"},
	ReadyValue:         {when: inCheck, message: "<name> cannot be the name of a <kind>", cause: "only dale makes the names with @", suggestion: "<suggestion>", variants: []string{`dale gives @root the project folder`}},
	Reserved:           {when: inRead, message: "<name> is a word of dale, so it cannot be a name", suggestion: "<suggestion>", variants: []string{`needs parallel opens a block`}},
	AtTop:              {when: inCheck, message: "<name> is already at the top of the file", cause: "a task cannot change it", variants: []string{`to change it in this task, write JAVA_HOME = "…"`, `each task already has it from there. To change it in one, write DB_URL = "…"`}},
	CannotChange:       {when: inCheck, message: "<name> cannot change", cause: "it is a param, so it keeps the value of the call", variants: []string{`it is the name of a for`}},
	OptionName:         {when: inCheck, message: "no param can be called <name>", cause: "dale uses --<option>"},
	NoTask:             {when: inCheck | inCall, message: "the task <word> does not exist", suggestion: "<suggestion>", variants: []string{`this file has only the task test`}},
	TaskAsProgram:      {when: inCheck, message: "<name> is a task, not a program", cause: "needs is what asks for another task", suggestion: "needs <name>"},
	FunctionNotProgram: {when: inCheck, message: "<name> is a function, and <word> takes a program", cause: "<cause>", variants: []string{`each run of spawn starts a program that stays open`}},
	CallsItself:        {when: inCheck, message: "<name> would call itself", cause: `for the program, write tool = "<name>" and run ${tool}`},
	NeedsCycle:         {when: inCheck, message: "<name> needs itself", cause: "<cause>", variants: []string{`build needs test, and test needs build`}},
	PlanTooBig:         {when: inCheck | beforeRun, onlyItsTask: true, message: "the plan is too big", cause: "a call runs up to <count> tasks, and the same task with another value is another one", variants: []string{`a call runs up to 1000 tasks, and deploy needs more, with itself`}},
	CallParam:          {when: inCheck, message: "<call> has no param <param>", suggestion: "<suggestion>", variants: []string{`build needs the param tag`, `t is not name=value`}},
	NoReturn:           {when: inCheck, onlyItsTask: true, message: "<name> can end without a return", cause: "every path ends in return or fail"},
	IncludeMissing:     {when: inRead, message: "<path> does not exist", cause: "the path starts at the project folder", suggestion: "<suggestion>"},
	IncludeInside:      {when: inCheck, message: "only tasks.dale can have include"},
	PipeNeedsName:      {when: inCheck, message: "@pipe needs a name", cause: "its content comes only once, and a name keeps it", suggestion: "content = @pipe"},
	PipeTwice:          {when: inCheck | beforeRun, message: "@pipe is read twice", cause: "<readers>", variants: []string{`line 3 already reads it, and its content comes only once. Keep it in a name`, `build and apply read it, and its content comes only once`}},
	PipeRepeats:        {when: inCheck, message: "@pipe does not go inside <word>", cause: "<word> repeats its lines, and the content comes only once. Before it, keep the content in a name", suggestion: "content = @pipe"},

	NoType:            {when: inRead, message: "<name> has no type", cause: "a type comes before =, like <name>: text"},
	ListNoType:        {when: inRead, message: "list needs the type of its items", cause: "a list is written as list of TYPE"},
	UnknownType:       {when: inCheck, message: "<name> is not a type", cause: "the types are <types>, yes or no, and a or b", suggestion: "<suggestion>"},
	WrongType:         {when: inCheck | inRun, message: "<name> is a <type>", cause: "<cause>", variants: []string{`join needs a list`, `+ takes two numbers`}},
	TwoTypes:          {when: inCheck, message: "<name> is a <type>, and <value> is a <other>", cause: "a value keeps its type when it changes, so give the new value another name", variants: []string{`set keeps the type that the field already has`, `both sides of else have the same type`}},
	OrderType:         {when: inCheck, message: "<name> is a <type>, and <sign> compares numbers and versions", variants: []string{`as text, "10" comes before "9"`}},
	ListAsOne:         {when: inCheck, message: "<name> is a list", cause: "${<name>} is one argument, and a list has many", suggestion: "${<name>...}"},
	WholeArgument:     {when: inRead | inCheck, message: "${<name>...} must be a whole argument"},
	NeverChoice:       {when: inCheck, message: "<name> is never <option>", cause: "<name> is <options>", suggestion: "<suggestion>", variants: []string{`dale calls it amd64`}},
	NotAValueOf:       {when: inCheck | inCall, message: "<value> is not a value of param <written>", cause: "<param> accepts <options>", variants: []string{`"maybe" is not a value of watch`, `days accepts a whole number`, `a version starts with a number, like 1.2.3`}},
	EnvValue:          {when: inCheck | beforeRun | inRun, message: "<value> is not a value of the environment variable <name>", cause: "<name> accepts <options>"},
	BadDefault:        {when: inRead | inCheck, message: "a secret has no default", cause: "it would keep the secret in the file", variants: []string{`a secret has no written value`, `the only default of a secret is ""`}},
	CanBeNil:          {when: inCheck, message: "<name> can be nil here", cause: "line <line> has default nil. Ask first with if <name> is nil"},
	NeverNil:          {when: inCheck, message: "<name> is never nil", cause: "no line gives it default nil"},
	NilValue:          {when: inCheck, message: "<name> cannot be nil here", cause: "nil comes from default nil, from @system_version or from the prerelease of a version"},
	OtherWord:         {when: inRead, message: "<word> is not a value", suggestion: "<suggestion>"},
	EnvList:           {when: inCheck, message: "an environment variable is never a list", cause: "<cause>"},
	TwoGroups:         {when: inCheck, message: "the pattern has two ( )", cause: "the part in ( ) is the part that comes back, and (?: ) groups without it"},
	NoSort:            {when: inCheck, message: "a list of yes or no has no order"},
	BadPattern:        {when: inCheck | inRun, message: "this pattern is not valid", cause: "<cause>"},
	PatternInContains: {when: inRead, message: "<action> takes a text, and this is a pattern", suggestion: "text … matches"},
	GlobSign:          {when: inCheck | inRun, message: "<sign> does not work in glob", cause: "glob accepts * and **"},
	Tilde:             {when: inCheck, message: "~ is not your home folder in dale", suggestion: `"${@home}/<path>"`},
	PathEquals:        {when: inCheck, message: "= would erase the other folders of PATH", suggestion: "env PATH prepend or env PATH append"},
	OnlyPath:          {when: inRead, message: "<word> works only with PATH"},
	PathDot:           {when: inCheck, message: "a path does not start with a dot", suggestion: `"<path>"`},
	BadPath:           {when: inCheck, message: "this path is not valid", cause: "<cause>"},
	WhereList:         {when: inCheck, message: "where needs a list", cause: `the path "<path>" has no []`},
	NoBrackets:        {when: inCheck, message: "<action> takes one place, and [] means all of them"},

	NoFile:         {when: inCall, message: "there is no tasks.dale here", cause: "dale looked in this folder and in the ones above"},
	NothingRan:     {when: inCall, message: "the call has no task, so nothing ran", cause: "without a terminal, as in a pipeline, dale needs the name of a task"},
	UnknownParam:   {when: inCall, message: "<task> has no param --<word>", suggestion: "<suggestion>"},
	NoArgument:     {when: inCall, message: "<task> has no argument <word>", suggestion: "<suggestion>", variants: []string{`lint is a task, and a call runs one task`}},
	ParamMissing:   {when: inCall, message: "<task> needs the param --<option>", cause: "<param> has no default"},
	ParamEmpty:     {when: inCall, message: "--<option> has no value", cause: "<param> accepts <options>"},
	ParamTwice:     {when: inCall, message: "--<param> appears twice", cause: "only a list accepts several values"},
	NoArgs:         {when: inCheck | inCall, message: "<task> does not use @args", cause: "no step of this task reads the words after --", variants: []string{`no step of this function reads the words after --`}},
	FunctionCalled: {when: inCall, message: "<name> cannot run from the terminal", cause: "<name> is a function, and only a task can call it"},
	ConfirmName:    {when: inCall, message: "--confirm takes no name", cause: "it approves the whole call, as in dale <task> --confirm"},
	UnknownOption:  {when: inCall, message: "dale has no option --<option>", suggestion: "--<suggestion>"},
	ResourcesValue: {when: inCall, message: "DALE_RESOURCES accepts only off"},

	EnvMissing:     {when: beforeRun | inRun | inReport, message: "<task> needs the environment variable <name>", cause: "<name> is missing or empty, and has no default", variants: []string{`.env has it, but dale did not read .env`}},
	EnvFileMissing: {when: beforeRun, message: "<path> does not exist", cause: "--env-file starts at the folder where you are", suggestion: "<suggestion>"},
	EnvFileLine:    {when: beforeRun, message: "this line is not NAME=value"},
	NotInstalled:   {when: beforeRun | inRun | inReport, message: "<program> is not installed", cause: "<tasks> use it"},
	ProgramMissing: {when: beforeRun | inRun | inReport, message: "<program> does not exist", cause: "<tasks> use it"},
	NeedsPerson:    {when: beforeRun | inRun, message: "<task> needs a person to confirm it", cause: "there is no terminal to ask", variants: []string{`there is no terminal to ask, and other steps already ran`}},
	PipeMissing:    {when: beforeRun | inRun, message: "<task> needs something through a pipe", suggestion: "some-program | dale <goal>"},
	NoInTheMiddle:  {when: inRun, message: "<task> stopped at this question", cause: "the answer was not yes, and other steps already ran", code: 1, variants: []string{`the answer was not yes, and the other tasks continue`}},
	SaidNo:         {when: beforeRun, message: "nothing was run", cause: "the answer was not yes", code: 1},
	LockInside:     {when: inRun, message: "lock <lock> is in use by <task>", cause: "a task that has a lock called this dale, so it cannot wait"},
	NoHome:         {when: beforeRun | inRun, message: "this computer has no <kind> folder", cause: "<variable> is empty, and the system does not know the folder of this user", variants: []string{`this computer has no cache folder`}},

	CommandFailed:    {when: inRun, message: "<program> failed with exit code <code>", variants: []string{`npm was stopped by signal 9`}},
	OwnMessage:       {when: inRun, message: "<text>", code: 1},
	RunTimeout:       {when: inRun, message: "<command> ran out of time after <time>", code: 1},
	CheckTimeout:     {when: inRun, message: "check ran out of time after <time>", code: 1},
	SpawnStopped:     {when: inRun, message: "<program> stopped with exit code <code>", cause: "every program here must keep running", variants: []string{`the steps after spawn need it`}},
	NoProgramRunning: {when: inRun, message: "no program is running", cause: "they all ended before wait", code: 1},
	CannotStart:      {when: inRun, message: "<program> cannot start", cause: "the file cannot run on this system"},
	NullByte:         {when: inRun, message: "<program> cannot start", cause: "an argument has a null byte (\\x00), and no system can give one to a program"},
	TooManyArguments: {when: inRun, message: "<program> cannot start", cause: "its arguments are longer than this system accepts. Give the list through stdin, or in several runs"},

	FileMissing:    {when: inRun, message: "<path> does not exist", suggestion: "<suggestion>"},
	FolderMissing:  {when: beforeRun | inRun, message: "the folder <path> does not exist", suggestion: "<suggestion>"},
	IsFolder:       {when: inCheck | inRun, message: "<path> is a folder", cause: "file deletes one file, and folder deletes a folder", suggestion: "<suggestion>", variants: []string{`the path after to is the full path of the file`}},
	IsFile:         {when: inRun, message: "<path> is a file", cause: "a folder cannot have the same name as a file"},
	ExistsAlready:  {when: inRun, message: "<path> already exists", cause: "<action> never replaces a <kind>", variants: []string{`copy never mixes two folders`}},
	OutsideFixed:   {when: beforeRun | inRun, message: "this path is outside <folder>", cause: "<path> can delete only what is inside <folder>"},
	EmptyPath:      {when: inCheck | inRun, message: "the path is empty", cause: "an empty path is never deleted"},
	NeverDelete:    {when: beforeRun | inRun, message: "dale never deletes <place>"},
	AfterCtrlC:     {when: inRun, message: "<path> was not deleted", cause: "it is outside the project, and Ctrl-C stopped the question", code: 130},
	NotUTF8:        {when: inRead | inRun, message: "<path> is not text", cause: "it is not in UTF-8"},
	SystemRefused:  {when: inRun, message: "<path> cannot be <verb>", cause: "<cause>"},
	WriteList:      {when: inCheck, message: "<name> is a list, and <action> takes a text", suggestion: `list <name> join "\n"`},
	PathValueEmpty: {when: beforeRun | inRun, message: "<name> is empty", cause: "the folder would be <folder>"},
	PathSeparator:  {when: inCheck | inRun, message: "one folder goes in each env PATH line"},

	NotNumber:        {when: inRun, message: "<subject> is not a whole number", cause: "the text is <text>", variants: []string{`total is not a number`}},
	NotVersion:       {when: inRun, message: "<subject> is not a version", cause: "the text is <text>", variants: []string{`item 7 of all is not a version: "vendor-fix"`}},
	DivideZero:       {when: inRun, message: "<subject> is 0", cause: "a number cannot be divided by zero"},
	BelowZero:        {when: inRun, message: "the result is below 0", cause: "<cause>", variants: []string{`free is 3, and used is 5`}},
	TooBig:           {when: inRun, message: "the result is too big", cause: "a number goes up to 9223372036854775807"},
	NoItem:           {when: inRun, message: "<subject> has no item <position>", cause: "<cause>", variants: []string{`parts has 2 items, from 0 to 1`}},
	NothingExtracted: {when: inRun, message: "nothing to extract from <subject>", cause: "no part of the text matches the pattern"},
	NothingReplaced:  {when: inRun, message: "nothing to replace in <subject>", cause: "no part of the text matches the pattern"},
	EmptySearch:      {when: inCheck | inRun, message: "the separator is empty", cause: "split needs to know where one item ends", variants: []string{`the text to find is empty`}},
	OneCharacter:     {when: inCheck, message: "with takes one character", cause: `"<text>" has <count>`},
	NotJSON:          {when: inRun, message: "<subject> is not JSON", cause: "<cause>", variants: []string{`line 3, column 1: a value is missing before }`, `the text is empty`, `it starts with <`}},
	NoField:          {when: inRun, message: `<name> has no "<path>"`, cause: "it has <fields>", suggestion: "<suggestion>"},
	NullField:        {when: inRun, message: `"<path>" is null in <name>`, suggestion: "default nil"},
	NoPosition:       {when: inRun, message: `"<path>" does not exist in <name>`, cause: "<cause>", variants: []string{`results has 3 items, from [0] to [2]`}},
	NullItem:         {when: inRun, message: "<name>[<position>] is null", cause: "a list of dale has no nil"},
	JSONKind:         {when: inRun, message: `"<path>" is a <kind>, not an <other>`, cause: "<cause>", variants: []string{`a list has items, and get "files[]" reads them`}},
	NoLatest:         {when: inRun, message: "version <name> latest found no version", cause: "<name> is empty", variants: []string{`the 2 versions in tags are pre-releases`}},
	BumpThree:        {when: inCheck | inRun, message: "bump needs three numbers, and <name> is <version>", variants: []string{`04 starts with a zero`}},
	NotPrerelease:    {when: inRun, message: "<version> is not a pre-release", suggestion: `version <name> bump patch with "rc"`},
	BumpBack:         {when: inRun, message: "<label> does not go to <other>", cause: "<other> comes before <first>, so the version would go down"},
	SystemVersionNil: {when: inRun, message: "@system_version is nil, because this Linux has no version"},

	WarnProgram:    {when: inReport, severity: Warning, message: "<program> is not installed", cause: "<cause>", variants: []string{`only preview uses it, inside an if`, `only lint uses it, with on error`, `only clean uses it, in a step that may not run`, `only start uses it, after a program that can create it`, `it is one of the choices of tool`}},
	WarnFile:       {when: inReport, severity: Warning, message: "<path> does not exist", cause: "<cause>", suggestion: "<suggestion>", variants: []string{`restore uses it`, `backups is a folder`, `file reads one file, and restore uses it`}},
	WarnKind:       {when: inReport, severity: Warning, message: "<path> is a <kind>", cause: "<action> looks only for a <other>", suggestion: "<suggestion>"},
	WarnMoved:      {when: beforeRun | inReport, severity: Warning, message: "<path> does not exist in the folder <folder>", cause: "inside an in, a path starts from that folder. Before 0.1.2, it started from the project folder", suggestion: "<suggestion>"},
	WarnQuestion:   {when: inReport, severity: Warning, message: "<tasks> before this question", cause: "dale asks before the start only if just needs and known values are above the question"},
	WarnEnv:        {when: inReport, severity: Warning, message: "<task> needs the environment variable <name>", cause: "<name> is missing or empty, and has no default"},
	WarnEnvPlace:   {when: inReport, severity: Warning, message: "only <task> uses <name>", cause: "a variable at the top is for more than one task", suggestion: "move the line into task <task>"},
	WarnG:          {when: inReport, severity: Warning, message: "g does nothing in <action>", variants: []string{`find already gives all the lines`}},
	WarnOnlyPrints: {when: inReport, severity: Warning, message: "this on error only prints, so the task goes on", cause: "only fail stops the task"},
	WarnUnused:     {when: inReport, severity: Warning, message: "<name> is never used", variants: []string{`a step inside the for takes each item, as in print "${i}"`}},
	WarnFunction:   {when: inReport, severity: Warning, message: "<name> is also the name of a program", cause: "<name> is a function here, so run <name> does not start the program", variants: []string{`f is also the name of a function`, `a name in quotes is always a program. Without quotes, run calls the function`}},
	WarnTask:       {when: inReport, severity: Warning, message: "<name> is also the name of a task", cause: "run <name> starts the program <name>, and not the task. If that is right, write \"<name>\" in quotes"},
	WarnSecret:     {when: inReport, severity: Warning, message: "<name> has the type text, so its value appears", cause: "only the type secret hides a value, and this is a common name for a secret"},
	WarnLateSecret: {when: inReport, severity: Warning, message: "<name> gets the output of a program, and becomes a secret only at line <line>", cause: "if the program fails, dale shows its output"},
	WarnChoice:     {when: inReport, severity: Warning, message: "<option> is also the name of a value", cause: "in <question>, the choice wins"},
	WarnReady:      {when: inReport, severity: Warning, message: "<name> is only text here", cause: "in a command, a value of dale is ${<name>}", suggestion: `"${<name>}"`},
	WarnSystem:     {when: inReport, severity: Warning, message: "dale does not know the system <name>", cause: "the closest name is <suggestion>"},
	WarnCondition:  {when: inReport, severity: Warning, message: "this condition is hard to read", cause: "<cause>", suggestion: "give one of them a name before the if", variants: []string{`it has 3 actions`, `the line has 94 columns`}},
	WarnTilde:      {when: inReport, severity: Warning, message: "~ is not your home folder in dale", cause: "the program gets ~ as it is", suggestion: "${@home}/<path>"},
	WarnPath:       {when: inReport, severity: Warning, message: "the folder <path> does not exist", cause: "env PATH uses it"},
	WarnPattern:    {when: inReport, severity: Warning, message: "* is only a letter of the name here", cause: "<action> looks for one path, and only glob finds several", suggestion: "files = <search>"},
	WarnGlobStart:  {when: inReport, severity: Warning, message: "the pattern starts at the folder, also with a / in front", cause: `a path from the root of the disk goes after folder, as in folder "/tmp" glob "*"`, suggestion: `"<pattern>"`},
	WarnDefault:    {when: inReport, severity: Warning, message: "<caller> does not pass <param> to <task>", cause: "<task> uses its default, <value>. If that is right, write <line>", suggestion: "<call>"},
	WarnWord:       {when: inReport, severity: Warning, message: "<name> is also the name of a value", cause: "here it is only text. If that is right, write it in quotes", suggestion: "${<name>}"},
	WarnOptions:    {when: inReport, severity: Warning, message: "<name> can be <options>, which <task> does not accept", cause: "<cause>", variants: []string{`target accepts staging, production`}},
	WarnFit:        {when: inReport, severity: Warning, message: "<from> can be <text>, which <name> does not accept", cause: "<cause>", variants: []string{`if nobody gives CI a value, the call stops, because ci accepts yes, no, true, false, 1, 0`, `if X is demo, the call stops, because target accepts staging, production`}},
	WarnMeasure:    {when: inRun, severity: Warning, message: "dale cannot read the free memory", cause: "it runs one task for each core"},
	WarnCache:      {when: inRun, severity: Warning, message: "dale cannot use its cache folder", cause: "<cause>. Parallel tasks can start a few at a time, as in a first run"},
	WarnPipe:       {when: inRun, severity: Warning, message: "<task> did not use what came through the pipe", suggestion: "stdin @pipe, in the block of a run"},
}
