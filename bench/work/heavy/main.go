// The work of bench/parallel.py: a small web server that uses only the standard library of Go. It never changes, so that
// the numbers of two versions of dale come from the same work.
package main

import (
	"flag"
	"log"
	"net/http"

	"bench/work/index"
	"bench/work/page"
	"bench/work/text"
)

func main() {
	address := flag.String("address", "127.0.0.1:8080", "where the server listens")
	size := flag.Int("documents", 1000, "how many documents the server makes")
	flag.Parse()

	documents := text.Documents(*size, 200)
	log.Fatal(http.ListenAndServe(*address, page.Handler(index.New(documents), documents)))
}
