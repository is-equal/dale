package page

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"bench/work/index"
	"bench/work/text"
)

func TestThePageHasEachDocumentThatIsFound(t *testing.T) {
	documents := text.Documents(2000, 200)
	handler := Handler(index.New(documents), documents)
	for i := range 3000 {
		document := documents[i%len(documents)]
		search := strings.Fields(document)[0]
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, httptest.NewRequest("GET", "/?search="+url.QueryEscape(search), nil))
		if !strings.Contains(answer.Body.String(), "<li>"+document+"</li>") {
			t.Fatalf("the page of %q does not have document %d", search, i)
		}
	}
}

func TestThePageEscapesTheSearch(t *testing.T) {
	answer := httptest.NewRecorder()
	Handler(index.New(nil), nil).ServeHTTP(answer, httptest.NewRequest("GET", "/?search=%3Cb%3E", nil))
	if strings.Contains(answer.Body.String(), "<b>") {
		t.Error("the search is in the page as HTML")
	}
}
