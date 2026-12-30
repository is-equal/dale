// Package syntax reads the text of a .dale file and gives its tree, with the place of each piece and the
// comments. It has the words of the language and the version in which each one arrives, knows the grammar of
// every version, and does not know types.
package syntax

import (
	"strings"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Node is the place of a piece. Every type of the tree has one.
type Node struct {
	At diagnostic.Place
}

// Place gives the place of the piece.
func (n Node) Place() diagnostic.Place { return n.At }

// File is one file. Its lists keep the order of the text.
type File struct {
	Path     string
	Source   string
	Includes []*Include
	// Top has EnvDecl, EnvSet, EnvPath and Assign.
	Top       []Step
	Tasks     []*Task
	Functions []*Function
	Comments  []Comment
	// Secrets has the values that the file writes where the declared types want a secret, in a call also beside an error.
	Secrets []WrittenSecret
	// facts lets File.WithSecrets find a secret in a statement that the parser did not read.
	facts *facts
}

// Comment goes from the # to the end of the line.
type Comment struct {
	Node
	Text string
	// Trailing tells whether the comment comes after something in the same line.
	Trailing bool
}

type Include struct {
	Node
	Path *Text
}

// Task has the place of "task NAME".
type Task struct {
	Node
	Name Name
	// Lock is nil if the task has none.
	Lock *Name
	// Help is nil if the task has none.
	Help   *Text
	Params []*Param
	Env    []*EnvDecl
	// Body has the lines needs too, each one in its place.
	Body Block
}

// Function has the place of "function NAME".
type Function struct {
	Node
	Name   Name
	Params []*Param
	Env    []*EnvDecl
	Body   Block
}

// Block has the place of its {. End is the place of its }.
type Block struct {
	Node
	Steps []Step
	End   diagnostic.Place
}

type Param struct {
	Node
	Name Name
	Type Type
	// Default is nil if the param has none.
	Default Expr
}

// Needs is one line needs, with one call, or a needs parallel with one or more.
type Needs struct {
	Node
	Parallel bool
	Calls    []*Call
}

type Call struct {
	Node
	Task Name
	Args []Argument
}

// Argument is NAME=value in the call of a task or of a function.
type Argument struct {
	Node
	Name  Name
	Value Word
}

type Kind int

const (
	TextType Kind = iota
	NumberType
	VersionType
	SecretType
	JSONType
	YesNoType
	ChoiceType
	// UnknownType is a type that does not exist. Its name is the only one of Options.
	UnknownType
)

// Type is a written type.
type Type struct {
	Node
	Kind Kind
	// List tells whether it is "list of" the kind.
	List bool
	// Options has the options of a ChoiceType, or the name of an UnknownType.
	Options []Name
}

// Step is one step of a block: *Assign, *EnvDecl (at the top, and in an if), *EnvSet, *EnvPath, *Run, *In, *Check,
// *Spawn, *Wait, *If, *For, *OnExit, *Print, *Confirm, *Needs (only in the body of a task), *Fail, *Skip, *Return,
// *Action or *TemporaryFolder. The last two can also be alone in a line although they only give a value, which is an
// error of the names.
type Step interface {
	Place() diagnostic.Place
	step()
}

// Expr is something that has a value: *Text, *Number, *Version, *Wildcard, *OptionWord, *YesNo, *Nil, *List, *Name,
// *Capture, *Math, *Conditional, *TemporaryFolder, *NewJSON, *Range or *Action.
type Expr interface {
	Place() diagnostic.Place
	expr()
}

// Question is a condition: *Logic, *Not, *Comparison or *Asked.
type Question interface {
	Place() diagnostic.Place
	question()
}

// Assign is "name = value". Its place is the one of the name and, with a run, goes on to the end of its first
// word.
type Assign struct {
	Node
	Name Name
	// Type is nil if the line does not write one.
	Type  *Type
	Value Expr
}

// EnvDecl is "env NAME: type".
type EnvDecl struct {
	Node
	Name Name
	Type Type
	// Default is nil if the variable has none.
	Default Expr
}

// EnvSet is "env NAME = value".
type EnvSet struct {
	Node
	Name  Name
	Value Expr
}

// EnvPath is "env PATH prepend folder". Form is FormEnvPathPrepend, FormEnvPathAppend or
// FormEnvPathRemove.
type EnvPath struct {
	Node
	Form   Form
	Folder Expr
}

// Command is the words after run or check. Words has one or more.
type Command struct {
	// Folder is the operand of "in" before run, or nil.
	Folder Expr
	Words  []Word
}

// Written gives the words as the file has them.
func (c *Command) Written() string {
	words := make([]string, len(c.Words))
	for i, word := range c.Words {
		words[i] = word.Raw
	}
	return strings.Join(words, " ")
}

// Run is a run as a step. Its place goes from the start, which can be in or quiet, to the end of the first
// word.
type Run struct {
	Node
	Command
	Quiet bool
	// Stdin, Stdout, Timeout and OnError are nil if the block does not have them.
	Stdin   *Stdin
	Stdout  Expr
	Timeout *Duration
	OnError *Block
	// Then is the block of the command. Its steps run after a success. It is nil if the command has no block.
	Then *Block
}

// Stdin is what a program reads.
type Stdin struct {
	Node
	// File tells whether Value is the path of a file.
	File  bool
	Value Expr
}

// Duration is a time, such as 1m.
type Duration struct {
	Node
	Value time.Duration
	Raw   string
}

// In is "in folder { steps }".
type In struct {
	Node
	Folder Expr
	Body   Block
}

// Check has the place of the word check. Its Folder is always nil.
type Check struct {
	Node
	Command
	Stdin *Stdin
	// Interval is nil if the block does not have it.
	Interval *Duration
	// Timeout is nil only in a file with an error.
	Timeout *Duration
	OnError *Block
}

type Spawn struct {
	Node
	Programs []*Spawned
}

// Spawned is one run inside spawn.
type Spawned struct {
	Node
	Command
	// Name is nil if the program has none.
	Name *Text
}

type Wait struct{ Node }

type If struct {
	Node
	// Branches has the if and each else if.
	Branches []Branch
	// Else is nil if there is none.
	Else *Block
}

type Branch struct {
	Node
	Question Question
	Body     Block
}

// For repeats Body. Items is a *List, a *Name, an *Action or a *Range.
type For struct {
	Node
	Name  Name
	Items Expr
	Body  Block
}

type OnExit struct {
	Node
	Body Block
}

type Print struct {
	Node
	Value Expr
}

type Confirm struct {
	Node
	Text *Text
}

type Fail struct {
	Node
	Text *Text
}

type Skip struct{ Node }

type Return struct {
	Node
	// Value is nil if the line has none.
	Value Expr
}

// Word is one argument of a command. Its parts, side by side, make one argument.
type Word struct {
	Node
	Parts []Part
	// Spread is the list of ${list...}, or nil. The only other part of a word with Spread is "name=".
	Spread *Name
	// Raw is the word as the file has it.
	Raw string
}

// Part is a piece of a text or of a word: a ${name} if Name is not nil, or else a fixed text.
type Part struct {
	Node
	Name *Name
	Text string
	// Quoted tells whether the piece is inside quotes. In a Text it is always true.
	Quoted bool
}

// Text is a text in quotes. The escapes are already replaced, and a """ already lost its indentation.
type Text struct {
	Node
	Parts []Part
	Long  bool
	Raw   string
}

// Pattern is /.../ with its letters. In its parts, the escapes are the ones of the pattern, except \/,
// which is already /.
type Pattern struct {
	Node
	Parts []Part
	// Letters has g, i, m and s, in the order of the text.
	Letters string
	Raw     string
}

type Number struct {
	Node
	Value int64
	Raw   string
}

// Version is a written version, such as 22.4 or v1.0.0-rc.1.
type Version struct {
	Node
	Raw string
}

// Wildcard is 22.x, only on the right of is. Raw keeps the .x.
type Wildcard struct {
	Node
	Raw string
}

// OptionWord is a word that is a value only as an option of a choice, such as t3.micro or 2xlarge. An option with the form
// of a name, of a number or of a version is a *Name, a *Number, a *Version or a *Wildcard, whose Raw is the option.
type OptionWord struct {
	Node
	Raw string
	// Wrong is the error of the word in a place that takes no option. Only the types know the place.
	Wrong diagnostic.Problem
}

type YesNo struct {
	Node
	Value bool
}

// Nil is the word nil. The parser takes it as any written value, and the types say where it is right.
type Nil struct{ Node }

type List struct {
	Node
	Items []Expr
}

// Name is the name of a value, of a ready value, or an option of a choice. Only the types know which one.
type Name struct {
	Node
	Name string
}

// Capture is a run whose output is a value. Its place is the one of a Run.
type Capture struct {
	Node
	Command
	// Timeout and OnError are nil if the block does not have them.
	Timeout *Duration
	OnError *Block
}

// Math has two terms. Only a *Number and a *Name are right, but the parser takes any written value, because the
// types explain the mistake better.
type Math struct {
	Node
	Left Expr
	// Op is one of + - * / % ^
	Op    string
	OpAt  diagnostic.Place
	Right Expr
}

// Conditional is "then if question else otherwise".
type Conditional struct {
	Node
	Then     Expr
	Question Question
	Else     Expr
}

type TemporaryFolder struct{ Node }

// Range is "1 to 5", only in a for.
type Range struct {
	Node
	From Expr
	To   Expr
}

type NewJSON struct {
	Node
	Fields []Field
	End    diagnostic.Place
}

// Field has a Value, which can be *Nil, or an Object.
type Field struct {
	Node
	// Key has one fixed part if the file writes it without quotes.
	Key    Text
	Value  Expr
	Object *NewJSON
}

// Action is an action of a family, such as file, text or json. It is a Step if Changes(Form), and an
// Expr if not. Its place is the whole action. A field that the form does not use is empty.
//
//	Form                     Subject    others
//	file, folder …           the path   Argument: to, the text to write, the glob
//	text NAME …              *Name      Argument or Pattern: what to look for; Argument: the size of pad
//	                                    With: the text after with
//	list NAME …              *Name      Argument: item, join, contains, add
//	json NAME …              *Name      Path; Argument: the value of set and add; Where; Default
//	json file "x" …          the path   the same, and FromFile
//	version NAME …           *Name      Part: major, minor, patch, prerelease, release
//	                                    With: the text after bump … with; Prerelease and Default: latest
//	program x, program ${x}  *Text or *Name    Default: *Nil, in path
//	env NAME exists          *Name
//	env PATH contains        nil        Argument
//	now "utc"                nil        Argument: a *Text
type Action struct {
	Node
	Form    Form
	Subject Expr
	// Verb is the place of the word that says what to do, such as read.
	Verb       diagnostic.Place
	Argument   Expr
	Pattern    *Pattern
	With       Expr
	Path       *Text
	FromFile   bool
	Part       string
	Prerelease bool
	Where      Question
	Default    Expr
}

// Logic joins two or more questions. A Logic inside another one had parentheses in the file.
type Logic struct {
	Node
	// Op is "and" or "or".
	Op    string
	Parts []Question
}

type Not struct {
	Node
	Question Question
}

// Comparison has *Nil or *Wildcard on the right only with "is" and "is not". In the where of json, Left is a
// *Text with the path of a field.
type Comparison struct {
	Node
	Left Expr
	// Op is "is", "is not", "<", "<=", ">" or ">=".
	Op    string
	OpAt  diagnostic.Place
	Right Expr
}

// Asked is a value that is itself a yes or a no: a *Name or an *Action.
type Asked struct {
	Node
	Value Expr
}

func (*Assign) step()          {}
func (*EnvDecl) step()         {}
func (*EnvSet) step()          {}
func (*EnvPath) step()         {}
func (*Run) step()             {}
func (*In) step()              {}
func (*Check) step()           {}
func (*Spawn) step()           {}
func (*Wait) step()            {}
func (*If) step()              {}
func (*For) step()             {}
func (*OnExit) step()          {}
func (*Print) step()           {}
func (*Confirm) step()         {}
func (*Needs) step()           {}
func (*Fail) step()            {}
func (*Skip) step()            {}
func (*Return) step()          {}
func (*Action) step()          {}
func (*TemporaryFolder) step() {}

func (*Text) expr()            {}
func (*Number) expr()          {}
func (*Version) expr()         {}
func (*Wildcard) expr()        {}
func (*OptionWord) expr()      {}
func (*YesNo) expr()           {}
func (*Nil) expr()             {}
func (*List) expr()            {}
func (*Name) expr()            {}
func (*Capture) expr()         {}
func (*Math) expr()            {}
func (*Conditional) expr()     {}
func (*TemporaryFolder) expr() {}
func (*NewJSON) expr()         {}
func (*Range) expr()           {}
func (*Action) expr()          {}

func (*Logic) question()      {}
func (*Not) question()        {}
func (*Comparison) question() {}
func (*Asked) question()      {}
