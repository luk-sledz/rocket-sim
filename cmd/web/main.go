// Program web uruchamia serwer HTTP/WebSocket z UI Three.js (katalog web/).
//
//	go run ./cmd/web
//	# albo: ./run-web.sh
package main

import (
	"log"
	"rocket-sim/internal/server"
)

func main() {
	if err := server.ListenAndServe(":8080", "web"); err != nil {
		log.Fatal(err)
	}
}
