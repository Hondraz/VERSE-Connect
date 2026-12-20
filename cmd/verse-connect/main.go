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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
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

// tryGet is for the GUI thread: it must never block the Windows
// message loop waiting for a background goroutine. If the state
// is momentarily locked, the refresh is skipped and retried on
// the next timer tick instead of freezing the whole window.
func (s *State) tryGet() (State, bool) {
	if !s.mu.TryLock() {
		return State{}, false
	}
	defer s.mu.Unlock()
	return *s, true
}

type App struct {
	cfgMu sync.RWMutex
	cfg   config.Config
	queue *queue.Queue
	state State
}

func (a *App) getCfg() config.Config {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	return a.cfg
}

func NewApp() *App {
	q, _ := queue.Open(config.Dir())
	a := &App{cfg: config.Load(), queue: q}
	a.state.mu = &sync.Mutex{}
	a.state.UpdateInfo = "Kontroluji aktualizace…"
	a.state.Mission = "–"
	return a
}

// --- diagnostics: log file + UI watchdog ---
// If the window ever freezes again, verse-connect.log in the
// config dir shows when the UI heartbeat stopped and dumps all
// goroutine stacks, so the cause is visible after the fact.
var uiAlive atomic.Int64

func markUIAlive() { uiAlive.Store(time.Now().Unix()) }

var logMu sync.Mutex

func logf(format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	dir := config.Dir()
	_ = os.MkdirAll(dir, 0o700)
	path := filepath.Join(dir, "verse-connect.log")
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		_ = os.Truncate(path, 0)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s "+format+"\n",
		append([]any{time.Now().Format("2006-01-02 15:04:05")}, args...)...)
}

func watchdog() {
	markUIAlive()
	dumped := false
	for {
		time.Sleep(5 * time.Second)
		stale := time.Now().Unix()-uiAlive.Load() > 12
		if stale && !dumped {
			dumped = true
			buf := make([]byte, 1<<20)
			n := runtime.Stack(buf, true)
			logf("UI heartbeat stale >12s, goroutine dump:\n%s", buf[:n])
		}
		if !stale {
			dumped = false
		}
	}
}

// Run starts the log watcher, sender and update check. Heavy
// work is staggered so startup (window creation, first paint,
// first Nastavení click) never competes with the initial
// Game.log scan, the first network round-trip and the GitHub
// update check all at once.
func (a *App) Run() {
	logf("VERSE Connect %s starting", client.Version)
	go watchdog()
	go func() {
		time.Sleep(2 * time.Second)
		a.watchLog()
	}()
	go func() {
		time.Sleep(4 * time.Second)
		a.sender()
	}()
	go func() {
		time.Sleep(30 * time.Second)
		a.checkUpdates(false)
	}()
}

// watchLog tails Game.log, parsing new lines into the queue.
// Events are added in batches: queue.Add rewrites queue.json, so
// adding one event at a time during the initial full-log scan
// meant thousands of full-file rewrites (and state updates)
// back to back, saturating disk/CPU and starving the GUI.
func (a *App) watchLog() {
	dedup := parser.NewDeduper()
	var offset int64
	var lastSize int64
	for {
		cfg := a.getCfg()
		f, err := os.Open(cfg.GameLog)
		if err != nil {
			time.Sleep(3 * time.Second)
			continue
		}
		info, _ := f.Stat()
		if info.Size() < offset { // log rotated on game start
			offset = 0
			dedup = parser.NewDeduper()
		}
		f.Seek(offset, io.SeekStart)
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		var batch []parser.Event
		lines := 0
		flush := func() {
			if len(batch) == 0 {
				return
			}
			a.queue.Add(batch)
			qlen := a.queue.Len() // outside the state lock
			last := batch[len(batch)-1]
			ship, loc := "", ""
			for _, e := range batch {
				if e.Kind == "ship" {
					ship = names.Ship(e.Code)
				}
				// Only real location evidence (and a named arrival)
				// sets the shown location. A quantum target is where
				// you are going, not where you are, and its code can
				// be a bare numeric id.
				if e.Kind == "location" || (e.Kind == "quantum_arrival" && e.Code != "") {
					if name := names.Location(e.Code); name != "" {
						loc = name
					}
				}
			}
			a.state.set(func(s *State) {
				s.LastEvent = humanEvent(last)
				s.QueueLen = qlen
				if ship != "" {
					s.Ship = ship
				}
				if loc != "" {
					s.Location = loc
				}
			})
			batch = batch[:0]
		}
		for scanner.Scan() {
			lines++
			batch = append(batch, dedup.Filter(parser.ParseLine(scanner.Text()))...)
			if len(batch) >= 250 || lines >= 2000 {
				flush()
				lines = 0
				// Yield so a huge initial scan cannot monopolise
				// CPU/disk and make the window unresponsive.
				time.Sleep(25 * time.Millisecond)
			}
		}
		flush()
		offset, _ = f.Seek(0, io.SeekCurrent)
		f.Close()
		qlen := a.queue.Len()
		running := info.Size() != lastSize ||
			time.Since(info.ModTime()) < 90*time.Second
		a.state.set(func(s *State) {
			s.QueueLen = qlen
			s.GameRunning = running
		})
		lastSize = info.Size()
		time.Sleep(2 * time.Second)
	}
}

// sender flushes the queue in batches and heartbeats when idle.
func (a *App) sender() {
	for {
		st := a.state.get()
		cfg := a.getCfg()
		events := a.queue.Peek(100)
		cl := client.New(cfg.ServerURL, cfg.Token)
		resp, err := cl.Send(events, st.GameRunning, logReadable(cfg.GameLog))
		if err != nil {
			qlen := a.queue.Len() // never wait on the queue lock
			// while holding the state lock the GUI reads
			a.state.set(func(s *State) { s.Connected = false; s.QueueLen = qlen })
			time.Sleep(10 * time.Second)
			continue
		}
		if len(events) > 0 {
			a.queue.Drop(len(events))
		}
		qlen := a.queue.Len()
		a.state.set(func(s *State) {
			s.Connected = true
			s.QueueLen = qlen
			if resp.Mission != nil {
				s.Mission = resp.Mission.Name + " · " + resp.Mission.Phase
			} else {
				s.Mission = "–"
			}
			if v := resp.Last["ship"]; v != "" && s.Ship == "" {
				s.Ship = names.Ship(v)
			}
			if v := resp.Last["location"]; v != "" && s.Location == "" {
				if name := names.Location(v); name != "" {
					s.Location = name
				}
			}
		})
		if a.queue.Len() > 0 {
			// Brief pause between batches: a large backlog must
			// not turn into a tight request/disk loop that
			// starves the GUI thread of CPU.
			time.Sleep(200 * time.Millisecond)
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
	if a.getCfg().AutoUpdateEnabled() {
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
	a.cfgMu.Lock()
	a.cfg.ServerURL = strings.TrimSpace(serverURL)
	a.cfg.GameLog = strings.TrimSpace(gameLog)
	if strings.TrimSpace(token) != "" {
		a.cfg.Token = strings.TrimSpace(token)
	}
	a.cfg.AutoUpdate = &autoUpdate
	cfg := a.cfg
	a.cfgMu.Unlock()
	_ = cfg.Save()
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
	if !acquireSingleInstance() {
		return // another copy is already running; it was focused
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
		if name := names.Location(e.Code); name != "" {
			return t + " · " + names.EventKind(e.Kind) + ": " + name
		}
		return t + " · " + names.EventKind(e.Kind)
	default:
		return t + " · " + names.EventKind(e.Kind)
	}
}
