// Package webui serves vectl's embedded browser editor: list/edit/run
// routines with a live step log over SSE.
package webui

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/devbot"
	"github.com/wassupjay/vectl/internal/engine"
	"github.com/wassupjay/vectl/internal/routine"
	"github.com/wassupjay/vectl/internal/wirepod"
)

//go:embed static/*
var static embed.FS

// Server is the web UI HTTP server.
type Server struct {
	Cfg config.Config

	mu   sync.Mutex
	runs map[string]*run // run id -> live run
	next int
}

// run buffers events for one routine execution and fans them out to SSE clients.
type run struct {
	mu     sync.Mutex
	events []event
	done   bool
	subs   []chan event
}

type event struct {
	Kind string `json:"kind"`
	Msg  string `json:"msg"`
}

func (r *run) emit(e event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
	if e.Kind == "done" || e.Kind == "error" {
		r.done = true
	}
	for _, ch := range r.subs {
		select {
		case ch <- e:
		default: // slow client: drop rather than block the engine
		}
	}
}

// Event implements engine.EventSink.
func (r *run) Event(kind, msg string) { r.emit(event{kind, msg}) }

// New builds the server.
func New(cfg config.Config) *Server {
	return &Server{Cfg: cfg, runs: map[string]*run{}}
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	staticFS, _ := fs.Sub(static, "static")
	mux.Handle("/", http.FileServer(http.FS(staticFS)))
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/routines", s.handleRoutines)
	mux.HandleFunc("/api/routines/", s.handleRoutine)
	mux.HandleFunc("/api/sync", s.handleSync)
	mux.HandleFunc("/api/runs/", s.handleRunEvents)
	return mux
}

func (s *Server) wp() *wirepod.Client {
	return wirepod.New(s.Cfg.WirepodURL, s.Cfg.Robot.Serial)
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	status := map[string]any{
		"robot":  s.Cfg.Robot.Serial,
		"ip":     s.Cfg.Robot.IP,
		"dev":    s.Cfg.Robot.DevServer,
		"online": false,
	}
	if err := s.wp().ConnTest(); err == nil {
		status["online"] = true
		if bat, err := s.wp().GetBattery(); err == nil {
			status["battery_level"] = bat.BatteryLevel
			status["on_charger"] = bat.IsOnChargerPlatform
		}
	}
	writeJSON(w, status)
}

func (s *Server) handleRoutines(w http.ResponseWriter, _ *http.Request) {
	routines, errs := routine.LoadDir(s.Cfg.RoutinesDir)
	type item struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Utterances  []string `json:"utterances"`
		NeedsDev    bool     `json:"needs_dev"`
	}
	out := struct {
		Routines []item   `json:"routines"`
		Errors   []string `json:"errors"`
	}{Routines: []item{}, Errors: []string{}}
	for _, r := range routines {
		out.Routines = append(out.Routines, item{r.Name, r.Description, r.Utterances, r.NeedsDev()})
	}
	for _, e := range errs {
		out.Errors = append(out.Errors, e.Error())
	}
	writeJSON(w, out)
}

// handleRoutine: GET (raw YAML) / PUT (save YAML) / DELETE / POST .../run
func (s *Server) handleRoutine(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/routines/")
	name, isRun := strings.CutSuffix(rest, "/run")
	if strings.ContainsAny(name, "/\\.") {
		http.Error(w, "bad routine name", http.StatusBadRequest)
		return
	}
	path := filepath.Join(s.Cfg.RoutinesDir, name+".yaml")

	switch {
	case isRun && r.Method == http.MethodPost:
		s.startRun(w, name)

	case r.Method == http.MethodGet:
		data, err := os.ReadFile(path)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/yaml")
		w.Write(data)

	case r.Method == http.MethodPut:
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, err := routine.Parse(name, data); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]string{"status": "saved"})

	case r.Method == http.MethodDelete:
		if err := os.Remove(path); err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]string{"status": "deleted"})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) startRun(w http.ResponseWriter, name string) {
	r, err := routine.LoadFile(filepath.Join(s.Cfg.RoutinesDir, name+".yaml"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.mu.Lock()
	s.next++
	id := fmt.Sprintf("r%d", s.next)
	rn := &run{}
	s.runs[id] = rn
	s.mu.Unlock()

	eng := &engine.Engine{WP: s.wp(), Sink: rn, Opts: engine.Options{SkipUnsupported: true}}
	if s.Cfg.Robot.DevServer {
		eng.Dev = devbot.New(s.Cfg.Robot.IP)
	}
	go func() {
		if err := eng.Run(r); err != nil {
			rn.emit(event{"error", err.Error()})
		}
	}()
	writeJSON(w, map[string]string{"run_id": id})
}

// handleRunEvents streams a run's events as SSE: /api/runs/{id}/events
func (s *Server) handleRunEvents(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/runs/"), "/events")
	s.mu.Lock()
	rn := s.runs[id]
	s.mu.Unlock()
	if rn == nil {
		http.Error(w, "unknown run", http.StatusNotFound)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")

	// Replay buffered events, then follow live ones.
	ch := make(chan event, 64)
	rn.mu.Lock()
	past := append([]event(nil), rn.events...)
	done := rn.done
	if !done {
		rn.subs = append(rn.subs, ch)
	}
	rn.mu.Unlock()

	send := func(e event) {
		data, _ := json.Marshal(e)
		fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()
	}
	for _, e := range past {
		send(e)
	}
	if done {
		return
	}
	for {
		select {
		case e := <-ch:
			send(e)
			if e.Kind == "done" || e.Kind == "error" {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Sync is CLI logic; shelling out keeps one implementation. The web UI
	// runs on the same machine as the binary, so exec self is safe.
	exe, err := os.Executable()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out, err := execCommand(exe, "sync", "--prune")
	if err != nil {
		http.Error(w, out+"\n"+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"output": out})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
