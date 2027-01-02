package workbench

import (
	"github.com/vivaui/viva/gfx"
	"motty/internal/remotestats"
	"motty/internal/sshconn"
	"testing"
)

func TestCompactMonitorToolbarDetailsAndClose(t *testing.T) {
	world, opts := newWorld(t)
	opts.Invalidate = func() {}
	state := newTestState(t, opts)
	state.sshMonitorAutoOpenOff = true // Exercise manual opening with the SSH default disabled.
	fake := connect(t, state, world)
	connectStatus(fake, sshconn.PhaseConnected)
	state.Wake()
	fake.shell(t).say("ready")
	state.Wake()
	s, _ := state.sessionByIDPointer(state.activeSessionID)
	before, _ := state.terminalChromeForSession(s.ID)
	state.Click(hitRemoteStats)
	after, _ := state.terminalChromeForSession(s.ID)
	if s.stats == nil || !s.compactMonitor || after.top-before.top != 24 || state.monitorShown(state.deck.ActiveWorkspace()) {
		t.Fatal("expected just one strip")
	}
	v := s.stats
	v.state = remoteStatsReady
	v.panel.data.CPUCount = 4
	v.panel.data.Disks = []remotestats.Disk{{Path: "/", Used: 10 << 30, Total: 40 << 30, Percent: 25}}
	state.sampleMonitor(v, remotestats.Sample{CPUPercent: 12, MemoryUsedBytes: 1 << 30, MemoryTotalBytes: 4 << 30, ReceiveBytesPerSecond: 2048, SendBytesPerSecond: 10})
	want := []string{"12.0% (4C)", "1.0/4.0G", "10.0/40.0G (25%)", "2.0K/s", "10B/s"}
	got := state.compactMetrics(s)
	for i, w := range want {
		if got[i].text != w {
			t.Fatalf("field %d %q want %q", i, got[i].text, w)
		}
	}
	detail := hitCompactDetails.At(int(s.ID))
	closeID := hitCompactClose.At(int(s.ID))
	for _, width := range []float32{1280, 740, 440, 1280} {
		var canvas gfx.Canvas
		state.Paint(&canvas, gfx.Size{Width: width, Height: 760})
		bar, ok := hitByID(&canvas, detail)
		x, xok := hitByID(&canvas, closeID)
		if !ok || !xok || bar.Bounds.Height > 24 || bar.Bounds.X+bar.Bounds.Width > x.Bounds.X+1 {
			t.Fatalf("width %v: bar=%+v close=%+v", width, bar.Bounds, x.Bounds)
		}
	}
	state.Click(compactHitScopes[1].At(int(s.ID)))
	if !state.monitorShown(state.deck.ActiveWorkspace()) || s.stats != v {
		t.Fatal("details did not share sampler")
	}
	state.Click(hitMonitorClose)
	if state.monitorShown(state.deck.ActiveWorkspace()) || s.stats != v || !s.compactMonitor {
		t.Fatal("close details lost strip")
	}
	state.Click(closeID)
	if s.stats != nil || s.compactMonitor {
		t.Fatal("close left sampler running")
	}
	end, _ := state.terminalChromeForSession(s.ID)
	if end.top != before.top {
		t.Fatal("close did not restore terminal height")
	}
}

func TestCompactMonitorSSHLatency(t *testing.T) {
	state := newTestState(t, freshOptions(t))
	state.terminalShowLatency = true
	s := &Session{compactMonitor: true, HostID: 42, phase: sshconn.PhaseConnected, sessionLatency: &sessionLatency{rttMs: 7, rttAvailable: 1}, stats: &remoteStatsView{state: remoteStatsReady, panel: monitorView{count: 1}}}
	items := state.compactMetrics(s)
	if len(items) != 6 || items[5].text != "7ms" {
		t.Fatal("SSH RTT missing")
	}
	state.terminalShowLatency = false
	if !state.needsTerminalRTT(s) || state.latencyAvailable(s) || state.compactMetrics(s)[5].text != "7ms" {
		t.Fatal("strip should work independently of toolbar")
	}
	s.sessionLatency.rttAvailable = 0
	if state.compactMetrics(s)[5].text != "— ms" {
		t.Fatal("missing sample must not look like zero")
	}
	s.compactMonitor = false
	if state.needsTerminalRTT(s) || len(state.compactMetrics(s)) != 5 {
		t.Fatal("unwanted latency probe")
	}
}

func TestCompactMemoryAndOrdering(t *testing.T) {
	parts := memoryParts(remotestats.MemoryDetail{Total: 80, Free: 16, Buffers: 4, Cached: 28})
	if parts != [4]uint64{32, 4, 28, 16} {
		t.Fatal(parts)
	}
	parts = memoryParts(remotestats.MemoryDetail{Total: 64, Free: 50, Buffers: 20, Cached: 50})
	if parts != [4]uint64{0, 14, 0, 50} {
		t.Fatal("overlapping pools", parts)
	}
	rows := make([]remotestats.Process, 12)
	for i := range rows {
		rows[i] = remotestats.Process{PID: i, MemoryPercent: float64(i), CPUPercent: float64(11 - i)}
	}
	byMem := compactTopProcesses(rows, true)
	byCPU := compactTopProcesses(rows, false)
	if len(byMem) != 10 || byMem[0].PID != 11 || byCPU[0].PID != 0 || rows[0].PID != 0 {
		t.Fatal("wrong ordering or original process list changed")
	}
}
