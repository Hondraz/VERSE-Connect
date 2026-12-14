//go:build !windows

package main

import (
	"fmt"
	"os/exec"
	"time"

	"github.com/Hondraz/VERSE-Connect/internal/client"
)

func launchHelper(newExe, target string) error {
	return exec.Command(newExe, "--apply-update", newExe, target).Start()
}

func restart(target string) { _ = exec.Command(target).Start() }

func acquireSingleInstance() bool { return true }

// runUI is a console status view off Windows; the real window is Windows-only.
func runUI(app *App) {
	fmt.Println("VERSE Connect", client.Version, "· konzolový režim (GUI je pro Windows)")
	for {
		st := app.state.get()
		fmt.Printf("připojeno=%v fronta=%d hra=%v loď=%s lokalita=%s událost=%s obchod=%s update=%s\n",
			st.Connected, st.QueueLen, st.GameRunning, st.Ship, st.Location,
			st.LastEvent, st.Mission, st.UpdateInfo)
		time.Sleep(5 * time.Second)
	}
}
