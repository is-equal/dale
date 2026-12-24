package system

import "testing"

func TestOnlyATypingMistakeInALongWordIsNear(t *testing.T) {
	for _, c := range []struct{ declared, set, why string }{
		{"REGION", "REGON", ""},
		{"REGION", "REGGION", ""},
		{"REGION", "REGIAN", ""},
		{"REGION", "REGINO", ""},
		{"AWS_REGION", "AWS_REIGON", ""},
		{"API_URL", "APIURL", ""},
		{"REGION", "REGN", "two letters"},
		{"REGION", "region", "another case"},
		{"API_URL", "APP_URL", "a short word"},
		{"CI_PIPELINE_ID", "CI_PIPELINE_IID", "a short word"},
		{"SERVER1", "SERVER2", "a digit"},
		{"SERVER", "SERVER1", "a digit"},
		{"ACTION", "ACTIONS", "a plural"},
		{"HANDLE_URL", "HANDLER_URL", "another ending"},
		{"HANDLED", "HANDLER", "another ending"},
		{"PROMPT", "RPROMPT", "a prefix"},
		{"LOG_NAME", "LOGNAME", "a name of the system"},
		{"REGION", "REG\x1bION", "not a letter"},
	} {
		want := c.set
		if c.why != "" {
			want = ""
		}
		if got := NewEnv("linux", []string{c.set + "=x"}).Near(c.declared, nil); got != want {
			t.Errorf("%s with %q set gives %q, want %q (%s)", c.declared, c.set, got, want, c.why)
		}
	}
}

func TestTheCaseOfANearNameDoesNotCountOnWindows(t *testing.T) {
	e := NewEnv("windows", []string{"Regon=x"})
	if got := e.Near("REGION", nil); got != "Regon" {
		t.Errorf("got %q", got)
	}
	if got := e.Near("REGION", []string{"REGON"}); got != "" {
		t.Errorf("the file declares it, and got %q", got)
	}
}
