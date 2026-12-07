// Command serve is a tiny static file server for local development of the
// wasm game. Browsers require the exact application/wasm MIME type for
// WebAssembly.instantiateStreaming, which Go's mime package now knows; we
// also register it explicitly so the server works on any Go version.
package main

import (
	"flag"
	"log"
	"mime"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dir := flag.String("dir", "web", "directory to serve")
	flag.Parse()

	if mime.TypeByExtension(".wasm") == "" {
		_ = mime.AddExtensionType(".wasm", "application/wasm")
	}

	http.Handle("/", http.FileServer(http.Dir(*dir)))
	log.Printf("starfall: serving %s at http://localhost%s/", *dir, *addr)
	if err := http.ListenAndServe(*addr, nil); err != nil {
		log.Fatal(err)
	}
}
