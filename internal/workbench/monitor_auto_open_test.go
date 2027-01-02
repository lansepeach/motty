package workbench

import (
	"errors"
	"testing"

	"motty/internal/sshconn"

	"github.com/vivaui/viva/gfx"
)

// turnOnMonitorAutoOpen enables the Connection setting the way a user does:
// open settings on its page and press the switch row.
func turnOnMonitorAutoOpen(t *testing.T, state *State) {
	t.Helper()
	state.Click(hitSettings)
	state.selectSettingsCategory(settingsConnection)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 1200})
	if _, ok := hitByID(&canvas, hitSettingsMonitorAutoOpen); !ok {
		t.Fatal("the Connection page painted no monitor auto-open switch")
	}
	state.Click(hitSettingsMonitorAutoOpen)
	if !state.monitorPanelAutoOpen {
		t.Fatal("pressing the switch did not turn monitor auto-open on")
	}
	state.Click(hitHosts)
}

func connectStatus(fake *fakeConn, phase sshconn.Phase) {
	fake.set(func(status *sshconn.Status) {
		status.Phase = phase
		status.ServerVersion = "SSH-2.0-Test"
		status.Method = "password"
	})
}

func TestMonitorAutoOpenSettingPersistsAndResetClearsIt(t *testing.T) {
	options := freshOptions(t)
	state := newTestState(t, options)
	if state.monitorPanelAutoOpen {
		t.Fatal("monitor auto-open is on before anyone chose it")
	}
	found := false
	state.eachSettingsEntry(func(entry settingsEntry) {
		if entry.category == settingsConnection && entry.label == state.messages.SettingsMonitorAutoOpen {
			found = true
		}
	})
	if !found {
		t.Fatal("monitor auto-open setting is missing from settings search")
	}
	turnOnMonitorAutoOpen(t, state)
	restored := newTestState(t, options)
	if !restored.monitorPanelAutoOpen {
		t.Fatal("monitor auto-open choice was not saved")
	}
	restored.restoreSettingsDefaults(settingsConnection, settingsTabNone)
	if restored.monitorPanelAutoOpen {
		t.Fatal("restore defaults left monitor auto-open on")
	}
	again := newTestState(t, options)
	if again.monitorPanelAutoOpen {
		t.Fatal("restored monitor auto-open choice was not saved")
	}
}

func TestMonitorAutoOpenSSHByDefaultAndOnReconnect(t *testing.T) {
	world, options := newWorld(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	fake := connect(t, state, world)
	workspace := state.deck.ActiveWorkspace()
	if workspace == 0 {
		t.Fatal("connecting created no workspace")
	}
	if c, _ := state.deck.Context(workspace); c.MonitorOpen {
		t.Fatal("monitor was shown before the connection succeeded")
	}
	connectStatus(fake, sshconn.PhaseConnecting)
	state.Wake()
	if c, _ := state.deck.Context(workspace); c.MonitorOpen {
		t.Fatal("monitor was shown before the connection succeeded")
	}
	connectStatus(fake, sshconn.PhaseConnected)
	state.Wake()
	session, _ := state.sessionByIDPointer(state.activeSessionID)
	if c, ok := state.deck.Context(workspace); !ok || c.MonitorOpen || !session.compactMonitor {
		t.Fatal("auto-open must show only the compact monitor")
	}
	shell := fake.shell(t)
	shell.say("\x1b[0m")
	state.Wake()
	session, _ = state.sessionByIDPointer(state.activeSessionID)
	if session == nil || session.stats == nil {
		t.Fatal("the auto-opened monitor did not start sampling once the shell spoke")
	}

	// Closing the panel during the connection keeps it closed as the
	// connection reports further status updates.
	state.Click(hitRemoteStats)
	fake.set(func(*sshconn.Status) {})
	state.Wake()
	if c, _ := state.deck.Context(workspace); c.MonitorOpen || session.compactMonitor || session.stats != nil {
		t.Fatal("closing the monitor during a connection did not keep it closed")
	}

	// A reconnection opens it again, since the setting still asks for it.
	connectStatus(fake, sshconn.PhaseConnecting)
	state.Wake()
	connectStatus(fake, sshconn.PhaseConnected)
	state.Wake()
	if c, _ := state.deck.Context(workspace); c.MonitorOpen || !session.compactMonitor {
		t.Fatal("a reconnected session did not open the monitor again")
	}
}

func TestMonitorAutoOpenSSHOptOutSurvivesRestartAndResets(t *testing.T) {
	world, options := newWorld(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	if state.sshMonitorAutoOpenOff || state.monitorPanelAutoOpen {
		t.Fatal("only SSH should be on by default")
	}
	state.Click(hitSettings)
	state.selectSettingsCategory(settingsConnection)
	var canvas gfx.Canvas
	state.Paint(&canvas, gfx.Size{Width: 1400, Height: 1200})
	if _, ok := hitByID(&canvas, hitSettingsSSHMonitorAutoOpen); !ok {
		t.Fatal("missing SSH monitor toggle")
	}
	state.Click(hitSettingsSSHMonitorAutoOpen)
	state.Click(hitHosts)
	state = newTestState(t, options)
	if !state.sshMonitorAutoOpenOff {
		t.Fatal("SSH opt-out was not saved")
	}
	fake := connect(t, state, world)
	workspace := state.deck.ActiveWorkspace()
	connectStatus(fake, sshconn.PhaseConnected)
	state.Wake()
	shell := fake.shell(t)
	shell.say("\x1b[0m")
	state.Wake()
	if c, _ := state.deck.Context(workspace); c.MonitorOpen {
		t.Fatal("monitor opened without the setting")
	}
	session, _ := state.sessionByIDPointer(state.activeSessionID)
	if session == nil || session.stats != nil {
		t.Fatal("a monitor that was not shown started sampling")
	}

	if session.compactMonitor {
		t.Fatal("the SSH opt-out was ignored")
	}
	state.restoreSettingsDefaults(settingsConnection, settingsTabNone)
	if state.sshMonitorAutoOpenOff || newTestState(t, options).sshMonitorAutoOpenOff {
		t.Fatal("reset did not restore SSH auto-open")
	}
	if session.compactMonitor {
		t.Fatal("reset changed a running connection")
	}
}

func TestMonitorAutoOpenSSHExcludesRestrictedAndLocalSessions(t *testing.T) {
	world, options := newWorld(t)
	state := newTestState(t, options)
	fake := connect(t, state, world)
	session, _ := state.sessionByIDPointer(state.activeSessionID)
	session.host.InteractiveOnly = true
	connectStatus(fake, sshconn.PhaseConnected)
	state.Wake()
	if session.compactMonitor {
		t.Fatal("interactive-only session opened a monitor")
	}
	session.host.InteractiveOnly = false
	session.host.Protocol = protocolADB
	state.autoOpenMonitor(session)
	if session.compactMonitor {
		t.Fatal("SSH setting leaked into ADB")
	}
	session.HostID = localHostID
	session.host.Protocol = protocolLocal
	state.autoOpenMonitor(session)
	if session.compactMonitor {
		t.Fatal("SSH setting leaked into local terminal")
	}
	state.monitorPanelAutoOpen = true
	state.autoOpenMonitor(session)
	if !session.compactMonitor {
		t.Fatal("local opt-in was ignored")
	}
}

func TestMonitorAutoOpenIgnoresFailedConnections(t *testing.T) {
	world, options := newWorld(t)
	options.Invalidate = func() {}
	state := newTestState(t, options)
	state.monitorPanelAutoOpen = true
	fake := connect(t, state, world)
	workspace := state.deck.ActiveWorkspace()
	connectStatus(fake, sshconn.PhaseConnecting)
	fake.set(func(status *sshconn.Status) {
		status.Phase = sshconn.PhaseFailed
		status.Err = errors.New("refused")
	})
	state.Wake()
	if c, _ := state.deck.Context(workspace); c.MonitorOpen {
		t.Fatal("a failed connection left the monitor open")
	}
	if s, ok := state.sessionByIDPointer(state.activeSessionID); ok && s.compactMonitor {
		t.Fatal("a failed connection opened the strip")
	}
}
