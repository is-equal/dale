// Package page shows the search of the documents as HTML.
package page

import (
	"html/template"
	"net/http"
	"strings"

	"bench/work/index"
)

var results = template.Must(template.New("results").Parse(`<!doctype html>
<title>{{.Search}}</title>
<h1>{{len .Documents}} documents with {{.Search}}</h1>
<ol>{{range .Documents}}<li>{{.}}</li>{{end}}</ol>
`))

// Handler answers /?search=WORDS with the documents that have all the words.
func Handler(x *index.Index, documents []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		search := r.URL.Query().Get("search")
		var found []string
		for _, place := range x.Find(strings.Fields(search)...) {
			found = append(found, documents[place])
		}
		answer := struct {
			Search    string
			Documents []string
		}{search, found}
		if err := results.Execute(w, answer); err != nil {
			http.Error(w, "the page failed", http.StatusInternalServerError)
		}
	})
}
