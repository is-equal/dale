package syntax

import (
	"slices"
	"strings"
)

// Form is one way to use a word. Its text is how an error message names it.
type Form string

// The actions. The ones of the first group give back a value, and the ones of the second group change
// something.
const (
	FileExists      Form = "file exists"
	FileSize        Form = "file size"
	FileSHA256      Form = "file sha256"
	FileRead        Form = "file read"
	FolderExists    Form = "folder exists"
	FolderList      Form = "folder list"
	FolderGlob      Form = "folder glob"
	TextContains    Form = "text contains"
	TextLines       Form = "text lines"
	TextSplit       Form = "text split"
	TextFind        Form = "text find"
	TextExtract     Form = "text extract"
	TextMatches     Form = "text matches"
	TextReplace     Form = "text replace"
	TextUpper       Form = "text upper"
	TextLower       Form = "text lower"
	TextTrim        Form = "text trim"
	TextFloor       Form = "text floor"
	TextPadLeft     Form = "text pad left"
	TextPadRight    Form = "text pad right"
	ListSize        Form = "list size"
	ListItem        Form = "list item"
	ListJoin        Form = "list join"
	ListContains    Form = "list contains"
	ListSort        Form = "list sort"
	JSONGet         Form = "json get"
	JSONKeys        Form = "json keys"
	VersionBump     Form = "version bump"
	VersionLatest   Form = "version latest"
	VersionPart     Form = "version major, minor, patch and prerelease"
	ProgramExists   Form = "program exists"
	ProgramPath     Form = "program path"
	EnvExists       Form = "env exists"
	EnvPathContains Form = "env PATH contains"
	Now             Form = "now"

	FileWrite    Form = "file write"
	FileAppend   Form = "file append"
	FileDelete   Form = "file delete"
	FileCopy     Form = "file copy"
	FileMove     Form = "file move"
	FolderCreate Form = "folder create"
	FolderDelete Form = "folder delete"
	FolderCopy   Form = "folder copy"
	FolderMove   Form = "folder move"
	ListAdd      Form = "list add"
	JSONSet      Form = "json set"
	JSONAdd      Form = "json add"
	JSONRemove   Form = "json remove"
)

// The other forms that arrive after the first version.
const (
	FormInclude         Form = "include"
	FormLock            Form = "lock"
	FormNumber          Form = "number"
	FormVersionType     Form = "version"
	FormJSONType        Form = "json"
	FormNil             Form = "nil"
	FormCompare         Form = "a comparison with <, <=, > or >="
	FormMath            Form = "math"
	FormMathRest        Form = "math with % and ^"
	FormRange           Form = "for with to"
	FormSkip            Form = "skip"
	FormSpawn           Form = "spawn"
	FormWait            Form = "wait"
	FormStdoutFile      Form = "stdout file"
	FormTemporaryFolder Form = "folder temporary"
	FormNewJSON         Form = "json { }"
	FormEnvPathPrepend  Form = "env PATH prepend"
	FormEnvPathAppend   Form = "env PATH append"
	FormEnvPathRemove   Form = "env PATH remove"
	FormDownload        Form = "download"
	FormRequest         Form = "request"
	FormResponse        Form = "response"
)

// later has the forms that do not belong to the first version. website/src/versions.mjs has the same plan.
var later = map[Form]LanguageVersion{
	FormInclude:         V02,
	FormLock:            V02,
	FormNumber:          V02,
	FormCompare:         V02,
	FormMath:            V02,
	FormRange:           V02,
	FormSkip:            V02,
	FormSpawn:           V02,
	FormStdoutFile:      V02,
	FormTemporaryFolder: V02,
	FormEnvPathPrepend:  V02,
	FormEnvPathAppend:   V02,
	FormDownload:        V02,
	EnvExists:           V02,
	ProgramPath:         V02,
	FileSize:            V02,
	FileSHA256:          V02,
	FileWrite:           V02,
	FileAppend:          V02,
	FileCopy:            V02,
	FileDelete:          V02,
	FolderList:          V02,
	FolderCreate:        V02,
	FolderCopy:          V02,
	FolderDelete:        V02,
	TextFind:            V02,
	TextMatches:         V02,
	TextReplace:         V02,
	TextSplit:           V02,
	TextUpper:           V02,
	ListContains:        V02,
	ListItem:            V02,
	ListJoin:            V02,
	ListSort:            V02,

	FormVersionType:   V03,
	FormJSONType:      V03,
	FormNil:           V03,
	FormMathRest:      V03,
	FormWait:          V03,
	FormNewJSON:       V03,
	FormEnvPathRemove: V03,
	FormRequest:       V03,
	FormResponse:      V03,
	EnvPathContains:   V03,
	FileMove:          V03,
	FolderMove:        V03,
	TextLower:         V03,
	TextTrim:          V03,
	TextFloor:         V03,
	TextPadLeft:       V03,
	TextPadRight:      V03,
	ListSize:          V03,
	JSONGet:           V03,
	JSONKeys:          V03,
	JSONSet:           V03,
	JSONAdd:           V03,
	JSONRemove:        V03,
	VersionBump:       V03,
	VersionLatest:     V03,
	VersionPart:       V03,
}

// Since gives the version in which a form arrives.
func Since(f Form) LanguageVersion {
	return later[f]
}

// Arrived tells whether this version has the form.
func Arrived(f Form) bool { return Since(f) <= CurrentVersion }

// Advice adds the version of a form to a text that tells a person to use it, if this version does not have it.
func Advice(text string, form Form) string {
	if Arrived(form) {
		return text
	}
	return text + ". It comes in version " + Since(form).String()
}

// WordsNow leaves out the words, such as skip, that arrive in a later version.
func WordsNow(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(word string) bool { return !Arrived(Form(word)) })
}

// FormOf gives the form of a family and its verb, such as text and pad.
func FormOf(family, verb string) Form {
	switch {
	case family == "text" && verb == "pad":
		return TextPadLeft
	case family == "version" && verb != "bump" && verb != "latest":
		return VersionPart
	}
	return Form(family + " " + verb)
}

// Name gives the word that arrives with the form. The whole family of json and of version arrives in one
// version, so the family is the name.
func (f Form) Name() string {
	family, _, _ := strings.Cut(string(f), " ")
	if family == "json" || family == "version" {
		return family
	}
	return string(f)
}

// Changes tells whether an action changes something instead of giving back a value.
func Changes(f Form) bool {
	switch f {
	case FileWrite, FileAppend, FileDelete, FileCopy, FileMove,
		FolderCreate, FolderDelete, FolderCopy, FolderMove,
		ListAdd, JSONSet, JSONAdd, JSONRemove:
		return true
	}
	return false
}
