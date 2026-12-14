// VERSE Connect: passive Star Citizen Game.log companion for VERSE-TRADE.
// It recognizes the ship, location and commodity trades (what was
// bought/sold, how much, for how much) and sends them to the server,
// which advances the active mission. Events queue while offline.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Hondraz/VERSE-Connect/internal/client"
	"github.com/Hondraz/VERSE-Connect/internal/config"
	"github.com/Hondraz/VERSE-Connect/internal/names"
	"github.com/Hondraz/VERSE-Connect/internal/parser"
	"github.com/Hondraz/VERSE-Connect/internal/queue"
	"github.com/Hondraz/VERSE-Connect/internal/update"
)

// State is what the window shows.
type State struct {
	mu          *sync.Mutex
	Connected   bool
	QueueLen    int
	GameRunning bool
	Ship        string
	Location    string
	LastEvent   string
	Mission     string
	UpdateInfo  string
	PendingExe  []byte
	PendingVer  string
}

func (s *State) set(fn func(*State)) { s.mu.Lock(); fn(s); s.mu.Unlock() }
func (s *State) get() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s
}

type App struct {
	cfg   config.Config
	queue *queue.Queue
	state State
}

func NewApp() *App {
	q, _ := queue.Open(config.Dir())
	a := &App{cfg: config.Load(), queue: q}
	a.state.mu = &sync.Mutex{}
	a.state.UpdateInfo = "Kontroluji aktualizace…"
	a.state.Mission = "–"
	return a
}

// Run starts the log watcher, sender and update check.
func (a *App) Run() {
	go a.watchLog()
	go a.sender()
	go a.checkUpdates(false)
}

// watchLog tails Game.log, parsing new lines into the queue.
func (a *App) watchLog() {
	dedup := parser.NewDeduper()
	var offset int64
	var lastSize int64
	for {
		f, err := os.Open(a.cfg.GameLog)
		if err != nil {
			time.Sleep(3 * time.Second)
			continue
		}
		info, _ := f.Stat()
		if info.Size() < offset { // log rotated on game start
			offset = 0
			dedup = parser.NewDeduper()
		}
		if offset == 0 && info.Size() > 0 {
			// First sight: parse the whole current log so ship,
			// location and trades of this session are known.
		}
		f.Seek(offset, io.SeekStart)
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			events := dedup.Filter(parser.ParseLine(line))
			if len(events) == 0 {
				continue
			}
			a.queue.Add(events)
			for _, e := range events {
				a.state.set(func(s *State) {
					s.LastEvent = humanEvent(e)
					if e.Kind == "ship" {
						s.Ship = names.Ship(e.Code)
					}
					if e.Kind == "location" || e.Kind == "quantum_target" {
						s.Location = names.Location(e.Code)
					}
				})
			}
		}
		offset, _ = f.Seek(0, io.SeekCurrent)
		f.Close()
		a.state.set(func(s *State) {
			s.QueueLen = a.queue.Len()
			s.GameRunning = info.Size() != lastSize ||
				time.Since(info.ModTime()) < 90*time.Second
		})
		lastSize = info.Size()
		time.Sleep(2 * time.Second)
	}
}

// sender flushes the queue in batches and heartbeats when idle.
func (a *App) sender() {
	for {
		st := a.state.get()
		events := a.queue.Peek(100)
		cl := client.New(a.cfg.ServerURL, a.cfg.Token)
		resp, err := cl.Send(events, st.GameRunning, logReadable(a.cfg.GameLog))
		if err != nil {
			a.state.set(func(s *State) { s.Connected = false; s.QueueLen = a.queue.Len() })
			time.Sleep(10 * time.Second)
			continue
		}
		if len(events) > 0 {
			a.queue.Drop(len(events))
		}
		a.state.set(func(s *State) {
			s.Connected = true
			s.QueueLen = a.queue.Len()
			if resp.Mission != nil {
				s.Mission = resp.Mission.Name + " · " + resp.Mission.Phase
			} else {
				s.Mission = "–"
			}
			if v := resp.Last["ship"]; v != "" && s.Ship == "" {
				s.Ship = names.Ship(v)
			}
			if v := resp.Last["location"]; v != "" && s.Location == "" {
				s.Location = names.Location(v)
			}
		})
		if a.queue.Len() > 0 {
			continue
		}
		time.Sleep(15 * time.Second)
	}
}

func logReadable(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// checkUpdates queries GitHub Releases; installs when auto is on.
func (a *App) checkUpdates(manual bool) {
	rel, err := update.CheckGitHub(client.Version)
	if err != nil {
		a.state.set(func(s *State) { s.UpdateInfo = "Kontrola selhala: " + err.Error() })
		return
	}
	if rel == nil {
		a.state.set(func(s *State) {
			s.UpdateInfo = "Máte nejnovější verzi " + client.Version + "."
		})
		return
	}
	a.state.set(func(s *State) {
		s.UpdateInfo = "Dostupná verze " + rel.Version + ". Stahuji a ověřuji…"
	})
	exe, err := rel.DownloadVerified()
	if err != nil {
		a.state.set(func(s *State) { s.UpdateInfo = "Stažení selhalo: " + err.Error() })
		return
	}
	a.state.set(func(s *State) {
		s.PendingExe, s.PendingVer = exe, rel.Version
		s.UpdateInfo = "Verze " + rel.Version + " stažena a ověřena. Klikněte Nainstalovat."
	})
	if a.cfg.AutoUpdateEnabled() {
		a.installUpdate()
	}
}

// installUpdate hands the verified exe to the update helper, which
// replaces this binary after exit and restarts it.
func (a *App) installUpdate() {
	st := a.state.get()
	if len(st.PendingExe) == 0 {
		a.state.set(func(s *State) { s.UpdateInfo = "Žádná stažená aktualizace." })
		return
	}
	dir := config.Dir()
	newExe := filepath.Join(dir, "VERSE-Connect.new.exe")
	if err := os.WriteFile(newExe, st.PendingExe, 0o755); err != nil {
		a.state.set(func(s *State) { s.UpdateInfo = "Instalace selhala: " + err.Error() })
		return
	}
	self, _ := os.Executable()
	if err := launchHelper(newExe, self); err != nil {
		a.state.set(func(s *State) { s.UpdateInfo = "Helper selhal: " + err.Error() })
		return
	}
	os.Exit(0)
}

// signReleaseZIP produces a signed package for the server channel.
func (a *App) signReleaseZIP() string {
	self, err := os.Executable()
	if err != nil {
		return err.Error()
	}
	zipData, fp, err := update.SignReleaseZIP(self, client.Version,
		filepath.Join(config.Dir(), "release-key.pem"))
	if err != nil {
		return "Podpis selhal: " + err.Error()
	}
	out := filepath.Join(config.Dir(), "VERSE-Connect-"+client.Version+"-release.zip")
	if err := os.WriteFile(out, zipData, 0o644); err != nil {
		return err.Error()
	}
	return "Podepsaný ZIP: " + out + " · otisk klíče " + fp[:16] + "…"
}

func (a *App) saveSettings(serverURL, gameLog, token string, autoUpdate bool) {
	a.cfg.ServerURL = strings.TrimSpace(serverURL)
	a.cfg.GameLog = strings.TrimSpace(gameLog)
	if strings.TrimSpace(token) != "" {
		a.cfg.Token = strings.TrimSpace(token)
	}
	a.cfg.AutoUpdate = &autoUpdate
	_ = a.cfg.Save()
}

// applyUpdateMode is the helper: wait, replace target, restart it.
func applyUpdateMode(newExe, target string) {
	time.Sleep(1500 * time.Millisecond)
	for i := 0; i < 30; i++ {
		if err := os.Rename(newExe, target); err == nil {
			break
		}
		// Target may still be locked; copy over as fallback.
		if data, err := os.ReadFile(newExe); err == nil {
			if os.WriteFile(target, data, 0o755) == nil {
				break
			}
		}
		time.Sleep(time.Second)
	}
	restart(target)
}

func main() {
	if len(os.Args) == 4 && os.Args[1] == "--apply-update" {
		applyUpdateMode(os.Args[2], os.Args[3])
		return
	}
	app := NewApp()
	app.Run()
	runUI(app)
	fmt.Println("VERSE Connect", client.Version)
}

// humanEvent renders an event in plain language, no internal codes.
func humanEvent(e parser.Event) string {
	t := e.Time
	if parsed, err := time.Parse(time.RFC3339Nano, e.Time); err == nil {
		t = parsed.Local().Format("15:04:05")
	}
	switch e.Kind {
	case "buy_request":
		return fmt.Sprintf("%s · Nákup %.0f SCU za %.0f aUEC", t, e.SCU, e.Amount)
	case "sell_request":
		return fmt.Sprintf("%s · Prodej %.0f SCU za %.0f aUEC", t, e.SCU, e.Amount)
	case "ship":
		return t + " · Loď " + names.Ship(e.Code)
	case "location", "quantum_target", "quantum_arrival":
		return t + " · " + names.EventKind(e.Kind) + ": " + names.Location(e.Code)
	default:
		return t + " · " + names.EventKind(e.Kind)
	}
}
