package tui

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/ohp1x/saleh-cli/internal/config"
	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/player"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

func currentLang() i18n.Lang { return i18n.Current() }

func libSubLabels() []string {
	return []string{t("tui.library"), t("tui.queue"), t("tui.downloads")}
}

func (m *Model) drawLibrary(c *Canvas, r Rect) {
	r = m.subtabBar(c, r, libSubLabels(), m.libSub)
	switch m.libSub {
	case LibLibrary:
		m.drawBrowse(c, r, BLibrary, true)
	case LibQueue:
		m.drawQueue(c, r, &m.playList, listQueue, true)
	case LibDownloads:
		m.drawDownloads(c, r)
	}
}

// queueRows describes the play queue.
func (m *Model) queueRows() []Row {
	if m.ctl == nil {
		return nil
	}
	rows := make([]Row, len(m.ctl.Playlist.Tracks))
	for i, tr := range m.ctl.Playlist.Tracks {
		mark := "  "
		if i == m.ctl.Playlist.Index {
			mark = glyphPlay() + " "
		}
		num := ""
		if tr.Surah > 0 {
			num = fmt.Sprintf("%3d", tr.Surah)
		}
		rows[i] = Row{Cells: []string{mark + strconv.Itoa(i+1), num, tr.Title(), tr.ReciterName, tr.OriginLabel()}}
	}
	return rows
}

func (m *Model) drawQueue(c *Canvas, r Rect, ls *listState, id int, focused bool) {
	rows := m.queueRows()
	header := t("tui.queueHeader", len(rows), m.repeatMode().Label())
	cur := -1
	if m.ctl != nil {
		cur = m.ctl.Playlist.Index
	}
	m.drawTable(c, r, rows, ls, tableOpts{
		header: header, titles: []string{"#", "", t("tui.col.name"), t("tui.col.reciter"), t("tui.col.source")},
		cols:    []Col{{5, false, 0, false}, {3, false, 3, true}, {14, true, 0, false}, {14, true, 1, false}, {15, false, 2, false}},
		focused: focused, listID: id, empty: t("tui.queueEmpty"),
		rowStyle: func(i int) (Sty, bool) {
			if i == cur {
				return fg(theme.Acc).bold(), true
			}
			if i < cur {
				return fg(theme.Dim), true
			}
			return Sty{}, false
		},
	})
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func (m *Model) drawDownloads(c *Canvas, r Rect) {
	items := m.dl.items
	rows := make([]Row, len(items))
	done, failed := 0, 0
	for i, it := range items {
		b, e := it.bytes.Load(), it.expected.Load()
		prog := humanBytes(b)
		if e > 0 {
			prog = fmt.Sprintf("%s / %s", humanBytes(b), humanBytes(e))
		}
		if it.done {
			done++
		}
		if it.failed {
			failed++
		}
		rows[i] = Row{Cells: []string{it.name, it.status, prog}}
	}
	header := t("tui.downloads")
	switch {
	case m.dl.running:
		header = fmt.Sprintf("%s %s · %d/%d", spinner(), t("tui.dl.running"), done, len(items))
	case m.dl.counts != nil:
		cn := m.dl.counts
		header = t("tui.dl.finished", cn.OK, cn.Skipped, cn.Failed, cn.Stopped)
	}
	m.drawTable(c, r, rows, &m.dl.list, tableOpts{
		header: header, titles: []string{t("tui.col.file"), t("tui.col.status"), t("tui.col.progress")},
		cols:    []Col{{20, true, 0, false}, {12, false, 1, false}, {21, false, 2, true}},
		focused: true, listID: listDownloads, empty: t("tui.dl.none", filepath.Join(m.settings.OutPath(), "audio")),
		rowStyle: func(i int) (Sty, bool) {
			if items[i].failed {
				return fg(theme.Danger), true
			}
			if items[i].done {
				return fg(theme.Dim), true
			}
			return Sty{}, false
		},
	})
}

func (m *Model) drawSettings(c *Canvas, r Rect) {
	rows := make([]Row, len(SettingKeys))
	labelW := 0
	for i, k := range SettingKeys {
		rows[i] = Row{Cells: []string{t("set." + k), m.settingValue(i), t("set.desc." + k)}}
		labelW = max(labelW, min(width(rows[i].Cells[0]), 28))
	}
	inner := Rect{r.X, r.Y, r.W, max(r.H-2, 1)}
	m.drawTable(c, inner, rows, &m.setList, tableOpts{
		header: t("tab.settings"), titles: []string{t("tui.col.setting"), t("tui.col.value"), ""},
		cols:    []Col{{labelW, false, 0, false}, {16, true, 0, false}, {20, true, 1, false}},
		focused: true, listID: listSettings,
	})
	if r.H > 4 {
		info := fmt.Sprintf("%s · %s · %s %s", config.SettingsPath(), m.backendLabel(), t("tui.colors"), theme.CurrentProfile().Label())
		c.Put(r.X+1, r.Bottom()-1, info, fg(theme.Dim), r.W-2)
	}
}

func (m *Model) backendLabel() string {
	if m.eng != nil {
		if k := m.eng.BackendKind(); k != "" {
			return t("tui.player", k)
		}
		return t("tui.noPlayer")
	}
	if b, ok := player.Detect(m.opt.Backend); ok {
		return t("tui.player", b.Kind)
	}
	return t("tui.noPlayer")
}
