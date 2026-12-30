package check

import (
	"slices"
	"strconv"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

// secretNames is only for a warning. Only the type secret hides a value, because no list of names is complete:
// DATABASE_URL has a password too. A name is here only if it always has a secret. So AWS_ACCESS_KEY_ID, which is an
// identifier, and a name for the path of a file are not.
var secretNames = []string{
	// Names that nobody uses for something else.
	"PASSWORD", "DB_PASSWORD", "DATABASE_PASSWORD",
	"API_KEY", "SECRET_KEY", "PRIVATE_KEY",
	"API_TOKEN", "ACCESS_TOKEN", "AUTH_TOKEN",
	"CLIENT_SECRET", "JWT_SECRET",

	// Names in the docs of a tool, with the page.
	"GH_TOKEN", "GITHUB_TOKEN", // https://cli.github.com/manual/gh_help_environment
	"GITLAB_TOKEN",                         // https://docs.gitlab.com/cli/authentication/
	"CI_JOB_TOKEN", "CI_REGISTRY_PASSWORD", // https://docs.gitlab.com/ci/variables/predefined_variables/
	"NPM_TOKEN",                                  // https://docs.npmjs.com/using-private-packages-in-a-ci-cd-workflow
	"NODE_AUTH_TOKEN",                            // https://github.com/actions/setup-node/blob/main/docs/advanced-usage.md
	"TWINE_PASSWORD",                             // https://twine.readthedocs.io/en/stable/
	"CARGO_REGISTRY_TOKEN",                       // https://doc.rust-lang.org/cargo/reference/environment-variables.html
	"AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", // https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-envvars.html
	"AZURE_CLIENT_SECRET",                   // https://learn.microsoft.com/en-us/python/api/azure-identity/azure.identity.environmentcredential
	"CLOUDFLARE_API_TOKEN",                  // https://developers.cloudflare.com/workers/wrangler/system-environment-variables/
	"DIGITALOCEAN_ACCESS_TOKEN",             // https://github.com/digitalocean/doctl
	"VERCEL_TOKEN",                          // https://vercel.com/docs/cli/global-options
	"NETLIFY_AUTH_TOKEN",                    // https://docs.netlify.com/api-and-cli-guides/cli-guides/get-started-with-cli/
	"VAULT_TOKEN",                           // https://developer.hashicorp.com/vault/docs/commands
	"SENTRY_AUTH_TOKEN",                     // https://docs.sentry.io/cli/configuration/
	"SONAR_TOKEN",                           // https://docs.sonarsource.com/sonarqube-server/analyzing-source-code/scanners/sonarscanner
	"STRIPE_API_KEY",                        // https://docs.stripe.com/stripe-cli/keys
	"STRIPE_SECRET_KEY",                     // https://docs.stripe.com/checkout/embedded/quickstart?client=next
	"SLACK_BOT_TOKEN",                       // https://docs.slack.dev/tools/bolt-python/building-an-app
	"OPENAI_API_KEY",                        // https://developers.openai.com/api/docs/quickstart
	"ANTHROPIC_API_KEY",                     // https://platform.claude.com/docs/en/get-started
	"GEMINI_API_KEY",                        // https://ai.google.dev/gemini-api/docs/api-key
	"HF_TOKEN",                              // https://huggingface.co/docs/huggingface_hub/package_reference/environment_variables
	"PGPASSWORD",                            // https://www.postgresql.org/docs/current/libpq-envars.html
	"POSTGRES_PASSWORD",                     // https://hub.docker.com/_/postgres
	"MYSQL_PWD",                             // https://dev.mysql.com/doc/refman/8.4/en/environment-variables.html
	"MYSQL_ROOT_PASSWORD", "MYSQL_PASSWORD", // https://hub.docker.com/_/mysql
	"HEROKU_API_KEY",  // https://devcenter.heroku.com/articles/authentication
	"SSH_PRIVATE_KEY", // https://docs.gitlab.com/ci/jobs/ssh_keys/
}

func isSecretName(name string) bool {
	return slices.ContainsFunc(secretNames, func(known string) bool { return strings.EqualFold(known, name) })
}

// warnSecretName is for a text with the name of a known secret. lines is what the file can have instead. It is empty if
// the line needs no warning. A name has one warning, at the first line that needs it.
func (b *body) warnSecretName(name syntax.Name, typ Type, lines string) {
	if !isSecretName(name.Name) || lines == "" || typ.Kind != syntax.TextType || typ.List || typ.Secret || b.warned[name.Name] {
		return
	}
	b.warned[name.Name] = true
	b.report(diagnostic.New(diagnostic.WarnSecret, name.At, name.Name).
		WithNext(diagnostic.FromFile("if nobody may see it, write " + lines)))
}

// linesForSecret gives the lines that make a secret of what a program or the pipe gives to a name. It is empty for another
// value.
func (b *body) linesForSecret(name syntax.Name, value syntax.Expr, st state, isVariable bool) string {
	if given := onlyName(value); given != nil {
		h, _ := st.get(given.Name)
		if h.output != nil && !isSecretName(given.Name) { // the other names already have a warning in their own line
			return h.output.marked
		}
	}
	if !ComesFromOutside(value) && !isOutput(value) { // the run never asks about @output
		return ""
	}
	if !isVariable {
		return b.secretLine(name.Name, value)
	}
	// env NAME: secret takes no program, so a name holds the output first.
	holder := b.holderOf(name.Name, st)
	lines := b.secretLine(holder, value) + "\nand after it env " + name.Name + " = " + holder
	if capture, ok := value.(*syntax.Capture); ok && capture.OnError != nil && setsVariable(capture.OnError.Steps, name.Name) {
		lines += "\nand in its on error " + holder + " = in the place of env " + name.Name + " =, with no value that the file writes"
	}
	return lines
}

func setsVariable(steps []syntax.Step, name string) bool {
	sets := false
	walk(steps, func(step syntax.Step) {
		set, ok := step.(*syntax.EnvSet)
		sets = sets || ok && set.Name.Name == name
	})
	return sets
}

// secretLine gives the first line of name = value with the type secret. The value goes to the end of its line, or to the
// } of a block on one line.
func (b *body) secretLine(name string, value syntax.Expr) string {
	from := value.Place()
	return name + ": secret = " + strings.TrimSpace(string(untilBrace(b.line(from)[from.Column-1:])))
}

func isOutput(e syntax.Expr) bool {
	name, ok := e.(*syntax.Name)
	return ok && name.Name == "@output"
}

// showsAfterFailure tells whether a value is the output of a program that dale shows if the program fails.
func (b *body) showsAfterFailure(e syntax.Expr) bool {
	if capture, ok := e.(*syntax.Capture); ok {
		return b.project.CallOf(&capture.Command) == nil
	}
	return isOutput(e) && !b.here.output.failed
}

// warnLateSecret is for a secret that gets a name with the output of a program. It sees only the name itself, because a
// warning can miss a case. What dale really hides never depends on it.
func (b *body) warnLateSecret(given *syntax.Name, st state, isSecret bool) {
	if given == nil || !isSecret {
		return
	}
	h, exists := st.get(given.Name)
	if !exists || h.output == nil || h.value.typ.Secret {
		return
	}
	b.reportLateSecret(h.output, given.At.Line)
}

func (b *body) reportLateSecret(from *output, line int) {
	b.report(diagnostic.New(diagnostic.WarnLateSecret, from.name.At, from.name.Name, strconv.Itoa(line)).
		WithNext(diagnostic.FromFile("write " + from.marked)))
}

// passedTo gives the variables that a function gets from its caller. The check already looked at the functions that it
// calls, see functionOrder.
func (c *checker) passedTo(function *Function) map[string]passed {
	names := map[string]passed{}
	add := func(name string, one passed) {
		one.secretAt = max(one.secretAt, names[name].secretAt)
		names[name] = one
	}
	for _, call := range c.callsOf(function.Decl.Body.Steps) {
		for name, one := range call.to.passed {
			add(name, one)
		}
	}
	walk(function.Decl.Body.Steps, func(step syntax.Step) {
		if set, ok := step.(*syntax.EnvSet); ok {
			if _, exists := names[set.Name.Name]; exists {
				names[set.Name.Name] = passed{} // the function gives the value itself
			}
		}
	})
	for _, variable := range slices.Concat(function.Env, function.inIfs) {
		one := passed{}
		if variable.Type.Secret {
			one.secretAt = variable.Place.Line
		}
		add(variable.Name, one)
	}
	return names
}

// markCalledSecrets finds the lines of a body that give a variable a value that a function that it calls declares
// secret, see Project.IsCalledSecret. The check already looked at the functions that it calls, see functionOrder.
func (c *checker) markCalledSecrets(header []*syntax.EnvDecl, steps []syntax.Step) {
	secret := map[string]bool{}
	for _, call := range c.callsOf(steps) {
		for name, one := range call.to.passed {
			secret[name] = secret[name] || one.secretAt > 0
		}
	}
	if len(secret) == 0 {
		return
	}
	mark := func(step syntax.Step) {
		if name := syntax.Changed(step); name != nil && secret[name.Name] && c.project.names[name].Role == EnvValue {
			c.project.calledSecret[name] = true
		}
	}
	for _, line := range header {
		mark(line)
	}
	walk(steps, mark)
}

// passVariables looks at the variables that a call gives to a function. A secret stays one there, whatever type the
// function reads. A mark of the function comes after the program of the caller.
func (b *body) passVariables(to *Function, st state) {
	for name, one := range to.passed {
		h, exists := st.get(name)
		hasMark := exists && h.value.role == EnvValue && h.value.typ.Secret || !exists && b.facts[fact{isSecret, b.scope, name}]
		if hasMark {
			b.facts[fact{isSecret, functionScope(to.Decl.Name.Name), name}] = true
		} else if exists && one.secretAt > 0 && h.output != nil {
			b.reportLateSecret(h.output, one.secretAt)
		}
	}
}

// onlyName gives the name of a value that is nothing else, also as "${name}", or nil.
func onlyName(e syntax.Expr) *syntax.Name {
	if name, ok := e.(*syntax.Name); ok {
		return name
	}
	if text, ok := e.(*syntax.Text); ok {
		return onlyPart(text.Parts)
	}
	return nil
}

func onlyPart(parts []syntax.Part) *syntax.Name {
	if len(parts) != 1 {
		return nil
	}
	return parts[0].Name
}
