package server

import (
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

// upgrader podnosi połączenie HTTP do WebSocket.
var upgrader = websocket.Upgrader{}

// clientMsg to wiadomość sterująca od klienta UI.
// Typy: "start" | "pause" | "reset" | "set_params" | "reset_params".
type clientMsg struct {
	Type     string         `json:"type"`
	Params   *SessionConfig `json:"params,omitempty"`   // wymagane przy set_params
	ResetSim bool           `json:"resetSim,omitempty"` // po set_params/reset_params: Reset() lotu
}

// handleWS obsługuje jedno połączenie WebSocket: komendy od klienta
// i telemetrię State() z częstością ~60 Hz.
func handleWS(s *Session) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println("ws upgrade:", err)
			return
		}
		defer conn.Close()

		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				var msg clientMsg
				if err := conn.ReadJSON(&msg); err != nil {
					log.Println("ws read:", err)
					return
				}
				switch msg.Type {
				case "start":
					s.Start()
				case "pause":
					s.Pause()
				case "reset":
					s.Reset()
				case "set_params":
					if msg.Params == nil {
						log.Println("ws set_params: brak payload params")
						continue
					}
					if err := s.SetConfig(*msg.Params); err != nil {
						log.Println("ws set_params:", err)
					}
					if msg.ResetSim {
						s.Reset()
					}
				case "reset_params":
					// Przywraca nastawy regulatorów i warunki początkowe z DefaultSessionConfig.
					s.ResetConfig()
					if msg.ResetSim {
						s.Reset()
					}
				}
			}
		}()
		ticker := time.NewTicker(time.Second / 60)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := conn.WriteJSON(s.State()); err != nil {
					log.Println("ws write:", err)
					return
				}
			}
		}
	}
}

// ListenAndServe uruchamia pętlę sesji, endpoint /ws oraz serwowanie
// plików statycznych z webRoot (np. "web") na adresie addr.
func ListenAndServe(addr, webRoot string) error {
	mux := http.NewServeMux()
	s := NewSession()
	go s.Run(0.005)
	mux.HandleFunc("/ws", handleWS(s))
	mux.Handle("/", http.FileServer(http.Dir(webRoot)))

	return http.ListenAndServe(addr, mux)
}
