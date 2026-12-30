package eval

import (
	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// Folder is the folder of an in. The zero one is the project folder.
type Folder struct {
	Path    string // the absolute one
	Written value.Value
	// Outer is the folder around the in, where Written starts. It is nil only for the project folder.
	Outer *Folder
	At    diagnostic.Place
	// From is the folder as the file writes it. It is nil in a function, for an in around its call, because the function
	// can have another value with the same name.
	From syntax.Expr
	// Unknown is for the plan, when only the run knows the folder.
	Unknown bool
}

func (d Folder) IsRoot() bool { return d.Outer == nil }

// Shown gives a folder as the lines in write it, from the project folder.
func (f *Frame) Shown(d Folder) diagnostic.Text {
	if d.IsRoot() || d.Outer.IsRoot() || !system.IsRelative(d.Written.Reveal()) {
		return d.Written.Text()
	}
	return f.joinPath(f.Shown(*d.Outer), d.Written.Text())
}

func (d Folder) HasSecret() bool { return d.Written.HasSecret() || !d.IsRoot() && d.Outer.HasSecret() }

// Open reads the folder of an in.
func (f *Frame) Open(e syntax.Expr, over func() error) (Folder, error) {
	v, err := f.Expr(e, over)
	if err != nil {
		return Folder{}, err
	}
	path, err := f.Path(v)
	if err != nil {
		return Folder{}, err
	}
	outer := f.here
	return Folder{Path: path, Written: v, Outer: &outer, At: e.Place(), From: e}, nil
}

// In makes the next lines run in a folder, until back. The frame is the only place that knows where they run, because
// tasks run at the same time and the process has only one folder.
func (f *Frame) In(folder Folder) (back func()) {
	before := f.here
	f.here = folder
	return func() { f.here = before }
}

// Here gives the folder of the in around the line.
func (f *Frame) Here() Folder { return f.here }

// Start gives the folder where a program starts, and with it each relative path.
func (f *Frame) Start() (string, error) {
	if f.here.Unknown {
		return "", &MissingError{Name: "the folder of in"}
	}
	if f.here.IsRoot() {
		return f.world.Root, nil
	}
	return f.here.Path, nil
}

// Path gives the absolute path of a path of the file.
func (f *Frame) Path(v value.Value) (string, error) {
	start, err := f.Start()
	if err != nil && system.IsRelative(v.Reveal()) {
		return "", err
	}
	if err != nil { // only the disk of the project matters for such a path
		start = f.world.Root
	}
	return system.Resolve(start, v.Reveal()), nil
}

// NoFolder is the error of an in whose folder is not there.
func (f *Frame) NoFolder(d Folder, suggestion diagnostic.Text) diagnostic.Problem {
	return MissingFolder(d.At, f.Shown(d), d.IsFile(), suggestion)
}

// IsFile tells whether a file has the name of the folder.
func (d Folder) IsFile() bool {
	exists, err := system.FileExists(d.Path)
	return err == nil && exists
}

func MissingFolder(at diagnostic.Place, shown diagnostic.Text, isFile bool, suggestion diagnostic.Text) diagnostic.Problem {
	if isFile {
		return diagnostic.Make(diagnostic.IsFile, at, shown).WithCause(diagnostic.Say("in needs a folder"))
	}
	return diagnostic.Make(diagnostic.FolderMissing, at, shown).WithCause(diagnostic.Text{}).WithSuggestion(suggestion)
}
