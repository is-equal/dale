package value

import (
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Now formats the time of "now FORM", always in UTC.
func Now(form string, at time.Time) (Value, error) {
	switch form {
	case "utc":
		return NewText(at.UTC().Format("2006-01-02T15:04:05Z")), nil
	case "seconds":
		return NewNumber(at.Unix()), nil
	case "file":
		return NewText(at.UTC().Format("2006-01-02-150405")), nil
	}
	return Value{}, failure(diagnostic.UnknownForm, NewText(form))
}
