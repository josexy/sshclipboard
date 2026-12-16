package view

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

type activityVM struct {
	search               *ui.Signal[string]
	status, kind         *ui.Signal[int]
	hideSkipped          *ui.Signal[bool]
	selected             *ui.Signal[int64] // history ID, zero for no selection
	sent                 store.Filter      // last criteria sent from the controls
	shown                store.Filter      // criteria and offset of the last rendered page
	requestID            uint64
	pending, previewOpen *ui.Signal[bool]
}

func newActivity() activityVM {
	return activityVM{
		search: ui.NewSignal(""), status: ui.NewSignal(0), kind: ui.NewSignal(0),
		hideSkipped: ui.NewSignal(false), selected: ui.NewSignal(int64(0)),
		pending: ui.NewSignal(false), previewOpen: ui.NewSignal(false),
	}
}

// filter returns the history filter the controls describe.
func (vm *activityVM) filter() store.Filter {
	f := store.Filter{Search: vm.search.Get(), HideSkipped: vm.hideSkipped.Get(), Limit: core.HistoryPageSize}
	switch vm.status.Get() {
	case 1:
		f.Statuses = []store.Status{store.StatusUploaded}
	case 2:
		f.Statuses = []store.Status{store.StatusFailed}
	case 3:
		f.Statuses = []store.Status{store.StatusSkipped}
	case 4:
		f.Statuses = []store.Status{store.StatusQueued, store.StatusUploading}
	}
	switch vm.kind.Get() {
	case 1:
		f.Kinds = []store.Kind{store.KindImage}
	case 2:
		f.Kinds = []store.Kind{store.KindFile}
	case 3:
		f.Kinds = []store.Kind{store.KindText}
	}
	return f
}

func sameHistoryCriteria(a, b store.Filter) bool {
	return a.Search == b.Search && a.HideSkipped == b.HideSkipped &&
		slices.Equal(a.Statuses, b.Statuses) && slices.Equal(a.Kinds, b.Kinds)
}

func (a *App) requestHistory(f store.Filter) {
	vm := &a.activity
	vm.requestID++
	id := vm.requestID
	vm.pending.Set(true)
	a.ctrl.SetHistoryFilter(f, func(error) {
		if vm.requestID == id {
			vm.pending.Set(false)
		}
	})
}

func (a *App) activityPagination() {
	pending := a.activity.pending
	page := func() int { return a.state.Get().Filter.Offset/core.HistoryPageSize + 1 }
	pages := func() int { return (a.state.Get().HistoryTotal-1)/core.HistoryPageSize + 1 }
	changePage := func(delta int) {
		if pending.Peek() {
			return
		}
		f := a.state.Peek().Filter
		f.Limit = core.HistoryPageSize
		f.Offset += delta * core.HistoryPageSize
		a.requestHistory(f)
	}
	ui.Row().Key("pagination").Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
		prev, next := locales.ActivityPreviousPage(), locales.ActivityNextPage()
		iconButton(iconChevronLeft, prev, prev).Key("previous-page").
			Disabled(func() bool { return pending.Get() || page() <= 1 }).OnClick(func() { changePage(-1) })
		ui.Text(func() string { return locales.ActivityPageNumber(page(), pages()) }).Style(s.TextColor(s.Palette.TextMuted)).Role(ui.RoleStatus)
		iconButton(iconChevronRight, next, next).Key("next-page").
			Disabled(func() bool { return pending.Get() || page() >= pages() }).OnClick(func() { changePage(1) })
	})
}

// activityEntryMenu fills the context menu of the entry under the pointer.
func (a *App) activityEntryMenu(m *ui.Menu, e store.HistoryEntry, local bool) {
	ic := entryMenuIcons()
	add := func(label string, img ui.MenuIcon, run func()) {
		m.Item(label).Icon(img).OnClick(run)
	}
	if previewable(e) {
		// The preview follows the table's choice, as Space opens it.
		add(locales.ActionPreview(), ic.preview, func() {
			a.activity.selected.Set(e.ID)
			a.activity.previewOpen.Set(true)
		})
	}
	if e.Status == store.StatusUploaded && e.RemotePath != "" {
		add(locales.ActionCopyPath(), ic.copy, func() { a.ctrl.CopyRemotePath(e.ID, nil) })
	}
	if e.Status == store.StatusFailed || e.Status == store.StatusCancelled {
		add(locales.ActionRetry(), ic.retry, func() { a.ctrl.Retry(e.ID, nil) })
	}
	if e.Status == store.StatusSkipped && e.LocalPath != "" && e.Error != store.ReasonFolder {
		add(locales.ActionUploadAnyway(), ic.upload, func() { a.ctrl.UploadAnyway(e.ID, nil) })
	}
	if e.Status.Active() {
		add(locales.ActionCancel(), ic.cancel, func() { a.ctrl.Cancel(e.ID) })
	}
	if a.plat.OpenFile != nil && local {
		add(locales.ActionOpenFile(), ic.open, func() { a.plat.OpenFile(e.LocalPath) })
	}
	if a.plat.ShowInFolder != nil && local {
		add(locales.ActionShowInFolder(), ic.folder, func() { a.plat.ShowInFolder(e.LocalPath) })
	}
	add(locales.ActionDelete(), ic.delete, func() { a.ctrl.DeleteEntry(e.ID, nil) })
}

func (a *App) activityPage() {
	vm, t := &a.activity, s.Palette
	Heading(locales.ActivityTitle(), 24)
	ui.DynamicOn(func() store.Summary { return a.state.Get().Summary }, func(sum store.Summary) {
		ui.Row().Style(s.Gap(24)).Role(ui.RoleStatus).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				icon(iconCircleCheck).Style(s.TextColor(t.Success))
				ui.Text(locales.SummaryUploaded(sum.Uploaded)).Style(s.FontWeight(s.Bold))
			})
			iconText(iconHardDriveUpload, func() string { return locales.SummaryBytes(HumanSize(sum.Bytes)) }, t.TextMuted)
			failed := t.TextMuted
			if sum.Failed > 0 {
				failed = t.Danger
			}
			iconText(iconCircleX, locales.SummaryFailed(sum.Failed), failed)
		})
	})
	clearOpen := ui.NewSignal(false)
	// Search and filters.
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.SearchField(vm.search).Placeholder(locales.ActivitySearch()).Label(locales.ActivitySearch()).Style(s.Width(240))
		ui.Segmented(vm.status, locales.FilterAll(), locales.FilterUploaded(), locales.FilterFailed(),
			locales.FilterSkipped(), locales.FilterInProgress()).Label(locales.ColStatus())
		ui.Segmented(vm.kind, locales.KindAll(), locales.KindImages(), locales.KindFiles(), locales.KindText()).
			Label(locales.KindAll())
		ui.Checkbox(vm.hideSkipped, locales.HideSkipped())
		ui.Spacer()
		button(iconTrash, locales.ActionClearHistory()).OnClick(func() {
			clearOpen.Set(true)
		})
	})

	ui.WatchFunc(vm.filter, func(f, _ store.Filter) {
		if !sameHistoryCriteria(vm.sent, f) {
			vm.sent = f
			a.requestHistory(f)
		}
	}, sameHistoryCriteria)

	rows := ui.NewMemoFunc(func() []store.HistoryEntry { return a.state.Get().History }, slices.Equal[[]store.HistoryEntry])
	ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
		a.historyTable(rows)
		a.activityPagination()
	}, func() {
		ui.DynamicOn(func() bool { return !sameHistoryCriteria(a.state.Get().Filter, store.Filter{}) }, func(filtered bool) {
			msg, svg := locales.ActivityEmpty, iconClipboardList
			if filtered {
				msg, svg = locales.ActivityNoMatch, iconSearchX
			}
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(12), s.Padding(24, 0), s.TextColor(t.TextMuted)).Children(func() {
				ui.Icon(svg).Style(s.Width(40), s.Height(40))
				ui.Text(msg).Style(s.MaxWidth(360), s.TextAlign(s.Center))
			})
		})
	})
	localizedAlert(func(m locales.Messages) {
		ui.AlertDialog(clearOpen, m.ClearTitle(), m.ClearMessage(), ui.AlertButton{Label: m.Cancel()},
			ui.AlertButton{Label: m.ClearConfirm(), Destructive: true, OnClick: func() { a.ctrl.ClearHistory(nil) }})
	})
	// Selections are keys. The table stops highlighting a missing key but
	// leaves the signal unchanged, so clear it before a later page can reuse it.
	ui.Watch(a.state.Get, func(st, _ *core.State) {
		changed := vm.shown.Offset != st.Filter.Offset || !sameHistoryCriteria(vm.shown, st.Filter)
		if changed || entryIndex(st.History, vm.selected.Peek()) < 0 {
			vm.selected.Set(0)
			vm.previewOpen.Set(false)
		}
		vm.shown = st.Filter
	})
}

func entryIndex(rows []store.HistoryEntry, id int64) int {
	return slices.IndexFunc(rows, func(e store.HistoryEntry) bool { return e.ID == id })
}

// File metadata can involve a network drive. Check the current page off
// the UI thread, including when returning from Explorer. Progress updates
// leave the set of paths alone and don't restart the checks.
func localFiles(rows ui.Reader[[]store.HistoryEntry]) *ui.Async[map[string]bool] {
	active := ui.Current().WindowActive()
	paths := func() []string {
		if !active.Get() {
			return nil
		}
		var paths []string
		for _, e := range rows.Get() {
			if e.LocalPath != "" {
				paths = append(paths, e.LocalPath)
			}
		}
		return paths
	}
	return ui.NewAsyncFunc(paths, func(ctx context.Context, paths []string) (map[string]bool, error) {
		found := make(map[string]bool, len(paths))
		for _, path := range paths {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			found[path] = core.LocalFileExists(store.HistoryEntry{LocalPath: path})
		}
		return found, nil
	}, slices.Equal[[]string])
}

func (a *App) historyTable(rows ui.Reader[[]store.HistoryEntry]) {
	vm := &a.activity
	files := localFiles(rows)
	cols := []ui.TableColumn{
		{Title: locales.ColPreview(), Width: 80},
		{Title: locales.ColName()},
		{Title: locales.ColStatus(), Width: 120},
		{Title: locales.ColRemotePath()},
		{Title: locales.ColSize(), Width: 72, Align: s.End},
		{Title: locales.ColTime(), Width: 92},
	}

	table := ui.Table(rows.Get, func(e store.HistoryEntry) int64 { return e.ID }, cols, func(e store.HistoryEntry, col int) {
		if col == 0 {
			a.activityCell(e, col)
			return
		}
		ui.Column().Style(s.Gap(2), s.Width(s.Fill)).Children(func() { a.activityCell(e, col) })
	}).RowHeight(0).Select(vm.selected).RowLabel(func(e store.HistoryEntry) string { return e.OriginalName }).
		CellMenu(func(m *ui.Menu, e store.HistoryEntry, _ int) {
			a.activityEntryMenu(m, e, files.Peek()[e.LocalPath])
		}).KeepScrollbars(true).Label(locales.ActivityTitle())
	table.Key("history-table").Style(s.Grow(1), s.MinHeight(0)).Busy(vm.pending)
	table.Rows.KeepAccent()

	// Scroll on an arrival or a page change, not on every progress tick.
	ui.Watch(a.state.Get, func(st, prev *core.State) {
		if prev == nil || prev.HistoryArrival != st.HistoryArrival || prev.Filter.Offset != st.Filter.Offset || !sameHistoryCriteria(prev.Filter, st.Filter) {
			table.Rows.ScrollTo(0, s.Start)
		}
	})
	// Always consume Space here, including repeats after closing the
	// preview. Otherwise the list uses it for paging or type-ahead.
	table.Rows.OnKey(func(k ui.KeyEvent) bool {
		if k.Key != ui.KeySpace || k.Mods != 0 {
			return false
		}
		list := rows.Peek()
		if i := entryIndex(list, vm.selected.Peek()); !k.Repeat && i >= 0 && previewable(list[i]) {
			vm.previewOpen.Set(true)
		}
		return true
	})
	a.previewDialog(rows, func(i int) { table.Rows.ScrollTo(i, 0) })
}

// previewable tells whether an entry has a preview: text and images the
// app staged, not files.
func previewable(e store.HistoryEntry) bool {
	return e.Kind == store.KindText || e.Kind == store.KindImage
}

// Keep the panel and close button mounted while browsing. Only the
// selected file's body and metadata change as asynchronous reads arrive.
func (a *App) previewDialog(rows ui.Reader[[]store.HistoryEntry], reveal func(int)) {
	vm := &a.activity
	c := ui.Current()
	current := ui.NewMemo(func() store.HistoryEntry {
		if !vm.previewOpen.Get() {
			return store.HistoryEntry{}
		}
		list := rows.Get()
		if i := entryIndex(list, vm.selected.Get()); i >= 0 {
			return list[i]
		}
		return store.HistoryEntry{}
	})
	ui.Watch(current.Get, func(e, _ store.HistoryEntry) {
		if previewable(e) {
			a.preview.get(e)
		} else if e.ID == 0 {
			// Browsing over a file keeps the last preview available when
			// going back. Closing or losing the selection releases it.
			a.preview.reset()
			vm.previewOpen.Set(false)
		}
	})
	ui.OnCleanup(a.preview.reset)
	ui.Dialog(vm.previewOpen, func(panel ui.Element) {
		size := c.Size()
		panel.Style(s.Width(func() float32 { return size.Get().Width - 40 }), s.Height(func() float32 { return size.Get().Height - 40 }))
		closePreview := func() { vm.previewOpen.Set(false) }
		browse := func(delta int) {
			list := rows.Peek()
			i := entryIndex(list, vm.selected.Peek())
			if i < 0 {
				return
			}
			i = max(0, min(i+delta, len(list)-1))
			vm.selected.Set(list[i].ID)
			reveal(i)
		}
		// Claim bare arrows and Space before the focused control. Keep
		// modified arrows and copy shortcuts available to read-only text.
		keys := func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeySpace:
				if !k.Repeat {
					closePreview()
				}
			case ui.KeyUp:
				browse(-1)
			case ui.KeyDown:
				browse(1)
			default:
				return false
			}
			return true
		}
		t := s.Palette
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(func() store.Kind { return current.Get().Kind }, func(kind store.Kind) {
				icon(kindIcon(kind)).Style(s.TextColor(t.TextMuted), s.NoShrink(true))
			})
			title := Heading(func() string { return current.Get().OriginalName }, 18).Style(s.SingleLine(true), s.Grow(1))
			panel.LabelledBy(title)
			// A tooltip on the close button would take Escape first.
			closeButton := iconButton(iconX, locales.PreviewClose(), "").Key("preview-close").AutoFocus().
				Style(s.NoShrink(true)).OnKey(keys).OnClick(closePreview)
			ui.Watch(vm.selected.Get, func(id, prev int64) {
				if prev != 0 && id != 0 {
					closeButton.Focus()
				}
			})
		})
		ui.Dynamic(func() {
			e := current.Get()
			result := a.preview.content.Get()
			ready := result != nil && previewable(e)
			var pc previewContent
			if ready {
				pc = *result
			}
			ui.Column().Key("preview-body").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
				switch {
				case !previewable(e):
					previewNote(iconFile, locales.PreviewNoFiles())
				case !ready:
					previewNote(nil, locales.PreviewLoading())
				case pc.unavailable:
					previewNote(iconTriangleAlert, locales.PreviewUnavailable())
				case pc.bitmap != nil:
					iw, ih := ui.ImageSize(pc.bitmap)
					ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(8), s.Radius(panelRadius), s.Background(t.Surface), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
						ui.Image(pc.bitmap).Fit(ui.Contain).Key(e.ID).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MaxWidth(iw), s.MaxHeight(ih)).Label(e.OriginalName)
					})
				case pc.text != nil:
					if pc.truncated {
						ui.Text(func() string { return locales.PreviewTruncated(HumanSize(previewTextLimit), HumanSize(pc.size)) }).
							Style(s.TextColor(t.TextMuted)).Role(ui.RoleStatus)
					}
					// Keyed by entry, a text starts at its top with nothing
					// selected.
					ui.TextAreaBuffer(pc.text).ReadOnly(true).Key(e.ID).OnKey(keys).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).
						Label(e.OriginalName)
				}
			})
			ui.Row().Style(s.Gap(16), s.Align(s.Center), s.TextColor(t.TextMuted)).Children(func() {
				w, h := e.Width, e.Height
				if w <= 0 || h <= 0 {
					w, h = pc.width, pc.height
				}
				if e.Kind == store.KindImage && w > 0 && h > 0 {
					ui.Text(locales.PreviewDimensions(strconv.Itoa(w), strconv.Itoa(h))).Style(s.SingleLine(true))
				}
				if size := cmp.Or(e.Size, pc.size); size > 0 {
					ui.Text(HumanSize(size)).Style(s.SingleLine(true))
				}
				ui.Spacer()
				ui.Text(locales.PreviewHint()).Style(s.SingleLine(true))
			})
		})
	})
}

// previewNote shows why a preview shows no content, or that it is
// loading, in the middle of the body.
func previewNote(svg *ui.SVG, msg string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(12), s.TextColor(s.Palette.TextMuted)).
		Role(ui.RoleStatus).Children(func() {
		if svg != nil {
			ui.Icon(svg).Style(s.Width(32), s.Height(32))
		}
		ui.Text(msg).Style(s.TextAlign(s.Center))
	})
}

// activityCell binds changing progress and selection independently of the
// row, which the table keeps while its history entry is unchanged.
func (a *App) activityCell(e store.HistoryEntry, col int) {
	t := s.Palette
	fg := func(color s.Color) func() s.Color {
		return func() s.Color {
			if a.activity.selected.Get() == e.ID {
				return t.AccentText
			}
			return color
		}
	}
	switch col {
	case 0:
		fallback := func() {
			ui.Icon(kindIcon(e.Kind)).Style(s.Width(20), s.Height(20), s.TextColor(fg(t.TextMuted))).Label(kindLabel(e.Kind))
		}
		if thumb := a.thumbs.get(e.ThumbPath); thumb != nil {
			ui.DynamicOn(thumb.Get, func(b *ui.Bitmap) {
				if b == nil {
					fallback()
					return
				}
				ui.Image(b).Fit(ui.Contain).Style(s.Height(28), s.MaxWidth(56), s.Radius(4)).Label(e.OriginalName)
			})
		} else {
			fallback()
		}
	case 1:
		ui.Text(e.OriginalName).Style(s.TextColor(fg(t.Text)), s.SingleLine(true))
		if e.Error != "" || e.RuleName != "" {
			ui.Text(func() string {
				if e.Error != "" {
					return ReasonText(e.Error)
				}
				return locales.EntryRule(RuleText(e.RuleName))
			}).Style(s.TextColor(fg(t.TextMuted)), s.FontSize(12), s.SingleLine(true))
		}
	case 2:
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(fg(StatusColor(e.Status)))).Children(func() {
			icon(statusIcon(e.Status))
			ui.Text(StatusLabel(e.Status)).Style(s.FontWeight(600))
		})
		if e.Status == store.StatusUploading {
			progress := ui.NewMemo(func() core.Progress { return a.state.Get().Progress[e.ID] })
			ui.Show(func() bool { return progress.Get().Total > 1024*1024 }, func() {
				ui.ProgressBar(func() float64 {
					p := progress.Get()
					return float64(p.Sent) / float64(max(p.Total, 1))
				}).Style(s.Width(s.Fill), s.MaxWidth(110))
				ui.Text(func() string {
					p := progress.Get()
					return locales.Progress(int(p.Sent*100/max(p.Total, 1)), HumanSize(int64(p.Speed)))
				}).Style(s.FontSize(11), s.TextColor(fg(t.TextMuted)))
			})
		}
	case 3:
		path, color := e.RemotePath, t.Text
		if path == "" && e.RemoteName != "" {
			path, color = e.RemoteDir+"/"+e.RemoteName, t.TextMuted
		}
		ui.Text(path).Style(s.TextColor(fg(color)), s.SingleLine(true)).TruncateMiddle()
	case 4:
		if e.Size > 0 {
			ui.Text(HumanSize(e.Size)).Style(s.TextColor(fg(t.Text)))
		}
	case 5:
		ui.Text(TimeText(e.CapturedAt, a.plat.Now())).Style(s.TextColor(fg(t.TextMuted)))
	}
}

func kindLabel(k store.Kind) string {
	switch k {
	case store.KindImage:
		return locales.KindImages()
	case store.KindFile:
		return locales.KindFiles()
	}
	return locales.KindText()
}
