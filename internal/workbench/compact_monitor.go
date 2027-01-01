// Compact resource strip for Motty v0.5.24. Uses the session's existing
// sampler and theme. The workspace's detailed monitor remains available.
package workbench

import (
	"fmt"
	"sync/atomic"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/workbench/icons"
	layoutcore "motty/internal/workspace"
)

const compactMonitorHeight = float32(24)

var (
	hitCompactDetails = tree.Sub(shellHits, tree.Name("compact-monitor-details"))
	hitCompactClose   = tree.Sub(shellHits, tree.Name("compact-monitor-close"))
)

func (state *State) visibleCompactMonitor(s *Session) bool {
	ws, _, ok := state.deck.PaneForSession(layoutcore.SessionID(s.ID))
	return ok && ws == state.deck.ActiveWorkspace()
}

func (state *State) hideCompactMonitor(s *Session) {
	if state.monitorShown(state.deck.ActiveWorkspace()) || state.sidePanelDetachedForSession(sidePanelMonitor, s.ID) {
		state.closeMonitor()
	}
	state.stopRemoteStats(s)
	state.fitTerminal(s)
}

type compactMetric struct {
	icon        gfx.Icon
	color       gfx.Color
	text, short string
}

func (state *State) compactRTT(s *Session) string {
	if !s.hasFreshRTT() {
		return "— ms"
	}
	return fmt.Sprintf("%dms", atomic.LoadInt64(&s.rttMs))
}

func (state *State) compactMetrics(s *Session) []compactMetric {
	c := state.monitorColors()
	items := state.compactReadings(s)
	if s.hasServer() && s.compactMonitor {
		text := state.compactRTT(s)
		items = append(items, compactMetric{lucideIcons[iconLatency], c.network, text, text})
	}
	return items
}

func (state *State) compactReadings(s *Session) []compactMetric {
	c := state.monitorColors()
	v := s.stats
	if !monitorShowsBody(s) || v.panel.paused {
		msg := state.messages.StatsMeasuring
		if v != nil {
			msg = state.remoteStatsText(v)
		}
		if v != nil && v.panel.paused {
			return []compactMetric{{lucideIcons[iconPause], c.disk, state.messages.Monitor.Paused, ""}}
		}
		return []compactMetric{{lucideIcons[iconGauge], c.cpu, msg, msg}}
	}
	p := &v.panel
	cpu := p.cpuText
	if n := max(p.data.CPUCount, len(p.sample.Cores)); n > 0 {
		cpu += fmt.Sprintf(" (%dC)", n)
	}
	mem, disk := "—", "—"
	if p.sample.MemoryTotalBytes > 0 {
		mem = formatMemory(p.sample.MemoryUsedBytes, p.sample.MemoryTotalBytes)
	}
	diskShort := "—"
	if p.diskAvailable && !p.detailsFailed {
		for _, d := range p.data.Disks {
			if !d.Virtual && d.Path == p.diskIdentity && d.Total > 0 {
				diskShort = p.diskText
				disk = formatMemory(d.Used, d.Total) + " (" + diskShort + ")"
				break
			}
		}
	}
	down, up := "—", "—"
	if !p.sample.NetworkUnavailable {
		down = formatRate(p.sample.ReceiveBytesPerSecond)
		up = formatRate(p.sample.SendBytesPerSecond)
	}
	items := []compactMetric{
		{icons.Cpu, c.cpu, cpu, p.cpuText},
		{icons.MemoryStick, c.memory, mem, p.memoryText},
		{lucideIcons[iconHardDrive], c.disk, disk, diskShort},
		{icons.ArrowDown, c.memory, down, down},
		{icons.ArrowUp, c.cpu, up, up},
	}
	return items
}

// Give up the address first, then capacities, then whole trailing fields.
// Keep units and numbers together even in a narrow split.
func (state *State) declareCompactMonitor(s *Session, width float32, split bool) {
	const font = float32(11)
	c := state.monitorColors()
	canvas := ui.Canvas()
	measure := func(t string) float32 { return canvas.TextWidthWeight(t, font, gfx.WeightMedium) + 2 }
	items := state.compactMetrics(s)
	room := max(width-36, 0)
	total := float32(0)
	for _, it := range items {
		total += measure(it.text) + 25
	}
	if total > room && len(items) >= 5 {
		for i := range items {
			if i >= 3 {
				break
			}
			total += measure(items[i].short) - measure(items[i].text)
			items[i].text = items[i].short
			if total <= room {
				break
			}
		}
	}
	addr := ""
	var addrWidth float32
	if !split && !state.hostPrivacy.addressHidden() && !state.hostPrivacy.userHidden() && !state.hostPrivacy.nameHidden() && room-total >= 95 {
		addr = s.Address
		if addr != "" {
			addrWidth = min(measure(addr)+4, room-total-12, 250)
		}
	}
	hint := state.noteText("Toggle monitor details", "展开或收起监控详情", "Показать или скрыть подробности")
	details := hitCompactDetails.At(int(s.ID))
	closeID := hitCompactClose.At(int(s.ID))
	var anchors [6]ui.Box
	ui.Column().FillWidth().Height(compactMonitorHeight).Shrink(0).Background(c.background).Children(func() {
		ui.Row().Height(compactMonitorHeight - 1).PadX(3).FillWidth().Items(ui.Center).Children(func() {
			ui.Row().Height(22).Grow(1).Shrink(1).MinWidth(0).Items(ui.Center).PadX(4).Children(func() {
				if addr != "" {
					ui.Text(addr).FontSize(font).LineHeight(16).Weight(gfx.WeightSemibold).Color(c.text).Width(addrWidth).Ellipsis().Shrink(0).MarginSides(0, 12, 0, 0)
					room -= addrWidth + 12
				}
				// Keep the RTT visible as the pane narrows. The popup for it also
				// carries the network rates when the two arrow fields no longer fit.
				hasRTT := s.hasServer() && s.compactMonitor
				reserve := float32(0)
				if hasRTT {
					reserve = measure(items[len(items)-1].text) + 25
				}
				for i, it := range items {
					kind := i
					if hasRTT && i == len(items)-1 {
						kind = 5
						reserve = 0
					}
					tw := measure(it.text)
					space := room - reserve
					if space < 22 || (tw+16 > space && len(items) >= 5 && kind != 5) {
						continue
					}
					tw = min(tw, space-16)
					id := compactHitScopes[kind].At(int(s.ID))
					label := state.compactTitle(kind) + " " + it.text
					chip := ui.ButtonBase(label).Height(21).Width(tw+16).Radius(4).Shrink(0).
						Hover(ui.Look{}.Background(state.pal.surfaceHot)).
						HitWith(id, label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
					chip.Children(func() {
						ui.Icon(it.icon).Size(13, 13).Color(it.color).Shrink(0)
						ui.Text(it.text).FontSize(font).LineHeight(16).Weight(gfx.WeightMedium).Color(c.text).Width(tw).Ellipsis().Shrink(0).MarginSides(0, 0, 0, 3)
					})
					if len(items) >= 5 || kind == 5 {
						anchors[kind] = chip
					}
					room -= tw + 16
					if i+1 < len(items) && room > 9 {
						ui.Slot().Width(9).Shrink(0)
						room -= 9
					}
				}
				ui.ButtonBase(hint).Height(21).Grow(1).MinWidth(0).HitWith(details, hint, gfx.HitOptions{Role: gfx.RoleButton, Hint: hint})
			})
			state.declareIconButtonWithOptions(closeID, iconClose, state.messages.TipStatsStop, false, iconButtonQuiet, 13, gfx.HitOptions{}).Size(21, 21).Shrink(0)
		})
		ui.Row().FillWidth().Height(1).Shrink(0).Background(c.border)
	})
	state.declareCompactPreview(s, anchors)
}
