package server

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// upgrader podnosi połączenie HTTP do WebSocket.
var upgrader = websocket.Upgrader{}

// clientMsg to wiadomość sterująca od klienta UI.
// Typy: "start" | "pause" | "reset" | "set_params" | "reset_params" | "run_batch".
type clientMsg struct {
	Type     string         `json:"type"`
	Params   *SessionConfig `json:"params,omitempty"`   // wymagane przy set_params
	ResetSim bool           `json:"resetSim,omitempty"` // po set_params/reset_params: Reset() lotu
}

// recordingMsg to odpowiedź na run_batch: pełny przebieg do scrubbera i odtwarzania w UI.
type recordingMsg struct {
	Type    string     `json:"type"` // "recording"
	Samples []StateMsg `json:"samples"`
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

		var writeMu sync.Mutex
		writeJSON := func(v any) error {
			writeMu.Lock()
			defer writeMu.Unlock()
			return conn.WriteJSON(v)
		}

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
				case "run_batch":
					// Liczy cały lot poza czasem rzeczywistym; writeMu chroni przed
					// równoległym WriteJSON z pętli telemetrii 60 Hz.
					s.Pause()
					samples := s.SimulateBatch(0, 0, 0)
					if err := writeJSON(recordingMsg{Type: "recording", Samples: samples}); err != nil {
						log.Println("ws write recording:", err)
						return
					}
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
				if err := writeJSON(s.State()); err != nil {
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
