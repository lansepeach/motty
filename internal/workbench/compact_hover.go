// Hover cards share the monitor's immutable readings. No remote calls on hover.
package workbench

import (
	"fmt"
	"slices"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/remotestats"
)

var compactHitScopes = [...]gfx.Scope{
	tree.Sub(shellHits, tree.Name("compact-cpu")),
	tree.Sub(shellHits, tree.Name("compact-memory")),
	tree.Sub(shellHits, tree.Name("compact-disk")),
	tree.Sub(shellHits, tree.Name("compact-down")),
	tree.Sub(shellHits, tree.Name("compact-up")),
	tree.Sub(shellHits, tree.Name("compact-rtt")),
}
var compactCardScope = tree.Sub(shellHits, tree.Name("compact-preview"))

type compactPreview struct {
	intent components.HoverIntent
	kind   int
	open   bool
	leave  time.Duration
}

func (state *State) compactTitle(kind int) string {
	switch kind {
	case 0:
		return state.noteText("CPU usage", "CPU 详情", "Загрузка ЦП")
	case 1:
		return state.noteText("Memory usage", "内存详情", "Память")
	case 2:
		return state.noteText("Disk usage", "磁盘分区", "Диски")
	default:
		return state.noteText("Network interfaces", "网络接口", "Сетевые интерфейсы")
	}
}

func (state *State) declareCompactPreview(s *Session, anchors [6]ui.Box) {
	if s.stats == nil {
		return
	}
	h := &s.stats.compactPreview
	canvas := ui.Canvas()
	if state.modal != modalNone || !canvas.Pressed().IsZero() || s.stats.panel.paused {
		*h = compactPreview{}
		return
	}
	sid := int(s.ID)
	cardID := compactCardScope.At(sid)
	hovered, now := canvas.Hovered(), canvas.Now()
	k := -1
	for i, scope := range compactHitScopes {
		if anchors[i].Valid() && hovered == scope.At(sid) {
			k = i
			break
		}
	}
	switch {
	case k >= 0:
		h.leave = 0
		ready, wait := h.intent.Rest(hovered, time.Time{}.Add(now), 190*time.Millisecond)
		if wait > 0 {
			canvas.RequestFrameIn(wait)
		}
		if ready.IsZero() && !h.open {
			return
		}
		h.kind = k
	case h.open && hovered == cardID:
		h.leave = 0
	default:
		h.intent.Reset()
		if !h.open {
			return
		}
		if h.leave == 0 {
			h.leave = now + 120*time.Millisecond
		}
		if now >= h.leave {
			*h = compactPreview{}
			return
		}
		canvas.RequestFrameIn(h.leave - now)
	}
	if !anchors[h.kind].Valid() {
		*h = compactPreview{}
		return
	}
	h.open = true
	c := state.monitorColors()
	width := float32(334)
	if h.kind >= 3 {
		width = 272
	}
	width = min(width, max(state.windowRect().Width-20, 160))
	spec := ui.PopoverSpec{Align: ui.Start, Offset: 5, Padding: 12, Radius: 9, Width: width,
		Fill: c.surface, Border: c.border, NoDismiss: true, KeepOpenOnAnchor: true, Instant: true}
	ui.Popover(anchors[h.kind], &h.open, spec, func() {
		title := state.compactTitle(h.kind)
		ui.Column().FillWidth().HitWith(cardID, title, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).Children(func() {
			ui.Scroll().FillWidth().MaxHeight(max(90, min(316, state.windowRect().Height-105))).Scrollbars().Children(func() {
				gap := float32(5)
				if h.kind == 0 {
					gap = 3
				}
				ui.Column().FillWidth().Gap(gap).Children(func() {
					state.compactCardBody(s, h.kind, title, c)
				})
			})
		})
	})
}

func compactRow(label, value string, tint gfx.Color, c monitorColors) {
	ui.Row().Height(18).FillWidth().Items(ui.Center).Gap(6).Children(func() {
		ui.Text(label).FontSize(11).LineHeight(16).Color(c.muted).Ellipsis().Grow(1).MinWidth(0)
		ui.Text(value).FontSize(11).LineHeight(16).Weight(gfx.WeightMedium).Color(tint).Shrink(0)
	})
}

func compactBar(value float64, color, track gfx.Color) {
	ui.Slot().Height(5).FillWidth().Draw(func(d *ui.DrawContext) {
		r := d.Rect
		d.Canvas.Rounded(r, 2.5, track)
		r.Width *= float32(min(max(value, 0), 100) / 100)
		if r.Width > 0 {
			d.Canvas.Rounded(r, min(2.5, r.Width/2), color)
		}
	})
}

func compactTopProcesses(data []remotestats.Process, mem bool) []remotestats.Process {
	rows := slices.Clone(data)
	slices.SortStableFunc(rows, func(a, b remotestats.Process) int {
		x, y := a.CPUPercent, b.CPUPercent
		if mem {
			x, y = a.MemoryPercent, b.MemoryPercent
		}
		if x > y {
			return -1
		}
		if x < y {
			return 1
		}
		return 0
	})
	return rows[:min(10, len(rows))]
}

func (state *State) compactProcesses(p *monitorView, mem bool, c monitorColors) {
	if p.detailsFailed || len(p.data.Processes) == 0 {
		return
	}
	title, color := state.noteText("Top processes by CPU", "CPU 占用前十进程", "Процессы по ЦП"), c.cpu
	if mem {
		title = state.noteText("Top processes by memory", "内存占用前十进程", "Процессы по памяти")
		color = c.memory
	}
	ui.Text(title).FontSize(11).Weight(gfx.WeightSemibold).LineHeight(18).Color(c.muted).MarginTop(3)
	for _, proc := range compactTopProcesses(p.data.Processes, mem) {
		value := proc.CPUPercent
		if mem {
			value = proc.MemoryPercent
		}
		ui.Row().Height(16).FillWidth().Items(ui.Center).Gap(7).Children(func() {
			ui.Text(fmt.Sprintf("%.1f%%", value)).Width(49).FontSize(10.5).LineHeight(15).Color(c.muted).Shrink(0)
			ui.Column().Grow(1).Basis(0).MinWidth(0).Children(func() { compactBar(value, color, c.track) })
			ui.Text(proc.Name).Width(104).Ellipsis().FontSize(11).LineHeight(15).Color(c.text).Shrink(1)
		})
	}
}

func memoryParts(m remotestats.MemoryDetail) [4]uint64 {
	free := min(m.Total, m.Free)
	buf := min(m.Total-free, m.Buffers)
	cache := min(m.Total-free-buf, m.Cached)
	return [4]uint64{m.Total - free - buf - cache, buf, cache, free}
}

func (state *State) compactMemory(p *monitorView, c monitorColors) {
	m := p.data.Memory
	if m.Total == 0 || p.detailsFailed {
		if p.sample.MemoryTotalBytes > 0 {
			compactBar(100*float64(p.sample.MemoryUsedBytes)/float64(p.sample.MemoryTotalBytes), c.memory, c.track)
			compactRow(state.messages.Monitor.MemoryAvailable, p.availableMemory, c.text, c)
		}
	} else {
		parts := memoryParts(m)
		colors := [4]gfx.Color{c.memory, gfx.RGB(62, 137, 241), gfx.RGB(236, 155, 31), c.track}
		labels := [4]string{state.noteText("Used", "已用", "Занято"), state.noteText("Buffers", "缓冲", "Буферы"), state.noteText("Cache", "缓存", "Кэш"), state.noteText("Free", "空闲", "Своб.")}
		ui.Row().Height(10).Radius(4).FillWidth().Clip().Children(func() {
			for i, v := range parts {
				if v > 0 {
					ui.Slot().Grow(float32(v) / float32(m.Total) * 100).Basis(0).FillHeight().Background(colors[i])
				}
			}
		})
		ui.Row().FillWidth().Height(17).Items(ui.Center).Children(func() {
			for i, v := range parts {
				if i > 0 {
					ui.Spacer()
				}
				ui.Slot().Size(7, 7).Radius(4).Background(colors[i]).Shrink(0)
				ui.Text(labels[i] + " " + formatCompactBytes(v)).MarginLeft(3).FontSize(10).LineHeight(15).Color(c.muted).Shrink(1).Ellipsis()
			}
		})
	}
	state.compactProcesses(p, true, c)
}

func (state *State) compactCardBody(s *Session, kind int, title string, c monitorColors) {
	p := &s.stats.panel
	summary := ""
	switch kind {
	case 0:
		summary = p.cpuText
	case 1:
		if p.sample.MemoryTotalBytes > 0 {
			summary = formatMemory(p.sample.MemoryUsedBytes, p.sample.MemoryTotalBytes)
		}
	case 2:
		if p.diskAvailable && !p.detailsFailed {
			summary = p.diskText
		}
	}
	ui.Row().FillWidth().Height(21).Items(ui.Center).Children(func() {
		ui.Text(title).FontSize(13).LineHeight(19).Weight(gfx.WeightSemibold).Color(c.text)
		ui.Spacer()
		if summary != "" {
			ui.Text(summary).FontSize(11).LineHeight(17).Weight(gfx.WeightMedium).Color(c.muted)
		}
	})
	missing := func() {
		msg := state.messages.Monitor.Unavailable
		if !p.haveDetails && !p.detailsFailed {
			msg = state.messages.Monitor.WaitingDetails
		}
		ui.Text(msg).Color(c.muted).FontSize(11).LineHeight(18).Ellipsis()
	}
	switch kind {
	case 0:
		if !p.sample.CPUUnavailable {
			compactBar(p.sample.CPUPercent, c.cpu, c.track)
		}
		if n := max(p.data.CPUCount, len(p.sample.Cores)); n > 0 {
			compactRow(state.noteText("Logical CPUs", "逻辑核心", "Логические ЦП"), fmt.Sprint(n), c.text, c)
		}
		if p.haveDetails && !p.detailsFailed && !p.data.LoadUnavailable && p.data.CPUCount > 0 {
			l := p.data.Load
			compactRow(state.noteText("Load · 1 / 5 / 15 min", "负载 · 1 / 5 / 15 分钟", "Нагрузка · 1 / 5 / 15 мин"), fmt.Sprintf("%.2f / %.2f / %.2f", l[0], l[1], l[2]), c.text, c)
		}
		if p.sample.UptimeSeconds > 0 || p.data.Uptime > 0 {
			compactRow(state.noteText("Uptime", "运行时长", "Время работы"), p.uptimeText, c.text, c)
		}
		state.compactProcesses(p, false, c)
	case 1:
		state.compactMemory(p, c)
	case 2:
		shown := 0
		if !p.detailsFailed {
			for _, d := range p.data.Disks {
				if d.Virtual || d.Total == 0 {
					continue
				}
				compactRow(d.Path, fmt.Sprintf("%s  ·  %.0f%%", formatMemory(d.Used, d.Total), d.Percent), c.text, c)
				compactBar(d.Percent, c.disk, c.track)
				if d.HasIO {
					compactRow(state.noteText("Read / write", "读取 / 写入", "Чтение / запись"), formatRate(d.ReadBytesPerSecond)+"  /  "+formatRate(d.WriteBytesPerSecond), c.muted, c)
				}
				shown++
			}
		}
		if shown == 0 {
			missing()
		}
	default:
		if s.hasServer() {
			compactRow(state.noteText("SSH latency", "SSH 网络延迟", "Задержка SSH"), state.compactRTT(s), c.network, c)
		}
		if len(p.data.Networks) == 0 || p.detailsFailed {
			missing()
			return
		}
		for _, n := range p.data.Networks {
			down, up := "—", "—"
			if n.HasRate {
				down = formatRate(n.ReceivePerSecond)
				up = formatRate(n.SendPerSecond)
			}
			ui.Row().FillWidth().Height(18).Items(ui.Center).Gap(9).Children(func() {
				ui.Text(n.Name).FontSize(11).LineHeight(16).Color(c.muted).Grow(1).MinWidth(0).Ellipsis()
				ui.Text("↓ " + down).FontSize(11).LineHeight(16).Color(c.memory).Shrink(0)
				ui.Text("↑ " + up).FontSize(11).LineHeight(16).Color(c.cpu).Shrink(0)
			})
		}
	}
}
