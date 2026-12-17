package view

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

const skippedFilter = 3 // index in the status selector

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
	case skippedFilter:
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
	ui.Row().Key("pagination").Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(locales.ActivityHint()).Style(s.Grow(1), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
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
		add(locales.ActionPreview(), ic.preview, func() { a.openPreview(e) })
	}
	if canCopyPath(e) {
		add(locales.ActionCopyPath(), ic.copy, func() { a.copyPath(e.ID) })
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

func canCopyPath(e store.HistoryEntry) bool {
	return e.Status == store.StatusUploaded && e.RemotePath != ""
}

func (a *App) copyPath(id int64) {
	c := ui.Current()
	a.ctrl.CopyRemotePath(id, func(err error) {
		if err == nil {
			c.AddToast(ui.Toast{ID: "path-copied", Title: locales.PathCopied(), Timeout: 1500 * time.Millisecond})
		}
	})
}

func (a *App) openPreview(e store.HistoryEntry) {
	if previewable(e) {
		a.activity.selected.Set(e.ID)
		a.activity.previewOpen.Set(true)
	}
}

func (a *App) activityPage() {
	vm := &a.activity
	rows := ui.NewMemoFunc(func() []store.HistoryEntry { return a.state.Get().History }, slices.Equal[[]store.HistoryEntry])
	// Skipped captures can arrive before the first server is saved. Keep
	// the setup shortcut available without hiding any history or filters.
	firstRun := func() bool {
		st := a.state.Get()
		return len(st.Profiles) == 0 && len(st.History) == 0 && sameHistoryCriteria(st.Filter, store.Filter{})
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		Heading(locales.ActivityTitle(), 24).Style(s.Grow(1))
		ui.Show(func() bool { return !firstRun() }, a.activitySummary)
	})
	ui.Show(firstRun, a.setupServer, func() {
		a.activityFilters()
		ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
			a.historyTable(rows)
			a.activityPagination()
		}, a.activityEmpty)
	})
	ui.WatchFunc(vm.filter, func(f, _ store.Filter) {
		if !sameHistoryCriteria(vm.sent, f) {
			vm.sent = f
			a.requestHistory(f)
		}
	}, sameHistoryCriteria)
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

func (a *App) activitySummary() {
	t := s.Palette
	ui.DynamicOn(func() store.Summary { return a.state.Get().Summary }, func(sum store.Summary) {
		ui.Row().Style(s.Gap(18), s.Align(s.Center), s.Wrap(true)).Role(ui.RoleStatus).Children(func() {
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
}

func (a *App) activityFilters() {
	vm := &a.activity
	size := ui.Current().Size()
	clearOpen := ui.NewSignal(false)
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			search := ui.SearchField(vm.search)
			search.Placeholder(locales.ActivitySearch()).Label(locales.ActivitySearch()).
				Style(s.Width(func() float32 { return min(360, max(220, size.Get().Width-760)) }), s.Background(panelColor))
			search.KeyShortcuts(ui.Cmd, ui.KeyF)
			ui.Shortcut(ui.Cmd, ui.KeyF, func() {
				search.Focus()
				search.SetTextSelection(0, utf8.RuneCountInString(vm.search.Peek()))
			})
			ui.Checkbox(vm.hideSkipped, locales.HideSkipped()).OnChange(func() {
				if vm.hideSkipped.Peek() && vm.status.Peek() == skippedFilter {
					vm.status.Set(0)
				}
			})
			ui.Show(func() bool {
				return vm.search.Get() != "" || vm.status.Get() != 0 || vm.kind.Get() != 0 || vm.hideSkipped.Get()
			}, func() {
				button(iconX, locales.ResetFilters()).OnClick(func() {
					vm.search.Set("")
					vm.status.Set(0)
					vm.kind.Set(0)
					vm.hideSkipped.Set(false)
					search.Focus()
				})
			})
			ui.Spacer()
			ui.Show(func() bool { return len(a.state.Get().Profiles) == 0 }, func() {
				button(iconPlus, locales.ServersAdd()).OnClick(a.openFirstServer)
			})
			clear := locales.ActionClearHistory()
			ui.Button("").Label(clear).Tooltip(clear).Style(s.TextColor(s.Palette.TextMuted), s.Padding(7, 10)).
				OnClick(func() { clearOpen.Set(true) }).Children(func() {
				icon(iconTrash)
				ui.Show(func() bool { return len(a.state.Get().Profiles) != 0 }, func() { ui.Text(clear).Style(s.SingleLine(true)) })
			})
		})
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Segmented(vm.status, locales.FilterAll(), locales.FilterUploaded(), locales.FilterFailed(),
				locales.FilterSkipped(), locales.FilterInProgress()).Label(locales.ColStatus()).OnChange(func() {
				if vm.status.Peek() == skippedFilter {
					vm.hideSkipped.Set(false)
				}
			})
			ui.Segmented(vm.kind, locales.KindAll(), locales.KindImages(), locales.KindFiles(), locales.KindText()).
				Label(locales.KindAll())
		})
	})
	localizedAlert(func(m locales.Messages) {
		ui.AlertDialog(clearOpen, m.ClearTitle(), m.ClearMessage(), ui.AlertButton{Label: m.Cancel()},
			ui.AlertButton{Label: m.ClearConfirm(), Destructive: true, OnClick: func() { a.ctrl.ClearHistory(nil) }})
	})
}

func (a *App) activityEmpty() {
	ui.DynamicOn(func() bool { return !sameHistoryCriteria(a.state.Get().Filter, store.Filter{}) }, func(filtered bool) {
		svg := iconClipboardList
		if filtered {
			svg = iconSearchX
		}
		ui.Column().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center), s.Gap(12), s.TextColor(s.Palette.TextMuted)).Children(func() {
			ui.Icon(svg).Style(s.Width(40), s.Height(40))
			ui.Text(func() string {
				st := a.state.Get()
				switch {
				case filtered:
					return locales.ActivityNoMatch()
				case st.Active == nil:
					return locales.ActivityChooseServer()
				case !st.Monitoring() || st.Settings.CaptureMode == store.CaptureManual:
					return locales.ActivityManual()
				}
				return locales.ActivityEmpty()
			}).Style(s.MaxWidth(360), s.TextAlign(s.Center))
		})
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
		{Title: locales.ColPreview(), Width: 74, Align: s.Center},
		{Title: locales.ColName()},
		{Title: locales.ColStatus(), Width: 114},
		{Title: locales.ColRemotePath()},
		{Title: locales.ColSize(), Width: 76, Align: s.End},
		{Title: locales.ColTime(), MinWidth: 76},
		{Title: locales.ColAction(), Width: 68, Align: s.Center},
	}

	table := ui.Table(rows.Get, func(e store.HistoryEntry) int64 { return e.ID }, cols, func(e store.HistoryEntry, col int) {
		if col == 6 {
			a.entryAction(e, func(m *ui.Menu) { a.activityEntryMenu(m, e, files.Peek()[e.LocalPath]) })
			return
		}
		if col == 0 {
			a.activityCell(e, col)
			return
		}
		ui.Column().Style(s.Gap(2), s.Width(s.Fill)).Children(func() { a.activityCell(e, col) })
	}).RowHeight(0).Select(vm.selected).OnActivate(a.openPreview).RowLabel(func(e store.HistoryEntry) string { return e.OriginalName }).
		CellMenu(func(m *ui.Menu, e store.HistoryEntry, _ int) {
			a.activityEntryMenu(m, e, files.Peek()[e.LocalPath])
		}).KeepScrollbars(true).Label(locales.ActivityTitle())
	table.Key("history-table").Style(panelStyle, s.Grow(1), s.MinHeight(0)).Busy(vm.pending)
	table.HeaderCell(func(cell ui.Element, _ int) { cell.Style(s.Background(s.Palette.Surface)) })
	table.Rows.SelectionColor(selectedColor)

	// Scroll on an arrival or a page change, not on every progress tick.
	ui.Watch(a.state.Get, func(st, prev *core.State) {
		if prev == nil || prev.HistoryArrival != st.HistoryArrival || prev.Filter.Offset != st.Filter.Offset || !sameHistoryCriteria(prev.Filter, st.Filter) {
			table.Rows.ScrollTo(0, s.Start)
		}
	})
	// Always consume Space here, including repeats after closing the
	// preview. Otherwise the list uses it for paging or type-ahead.
	table.Rows.OnKey(func(k ui.KeyEvent) bool {
		preview := k.Key == ui.KeySpace && k.Mods == 0
		copyPath := k.Key == ui.KeyC && k.Mods == ui.Cmd
		if !preview && !copyPath {
			return false
		}
		list := rows.Peek()
		if i := entryIndex(list, vm.selected.Peek()); !k.Repeat && i >= 0 {
			e := list[i]
			if preview {
				a.openPreview(e)
			} else if canCopyPath(e) {
				a.copyPath(e.ID)
			}
		}
		return true
	})
	a.previewDialog(rows, func(i int) { table.Rows.ScrollTo(i, 0) })
}

// Only copying and retrying have a one-click shortcut. In particular,
// uploading a skipped entry still requires choosing Upload anyway.
func (a *App) entryAction(e store.HistoryEntry, menu func(*ui.Menu)) {
	action := func(label func() string) func() string {
		return func() string { return locales.ActionFor(label(), e.OriginalName) }
	}
	switch {
	case canCopyPath(e):
		iconButton(iconCopy, action(locales.ActionCopyPath), locales.ActionCopyPath()).
			OnClick(func() { a.copyPath(e.ID) })
	case e.Status == store.StatusFailed || e.Status == store.StatusCancelled:
		iconButton(iconRotateCw, action(locales.ActionRetry), locales.ActionRetry()).
			OnClick(func() { a.ctrl.Retry(e.ID, nil) })
	default:
		ui.MenuButton("", menu).Label(action(locales.ColAction)).Tooltip(locales.ColAction()).Style(s.Padding(8))
	}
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

// The quiet selection background preserves status and progress colors.
func (a *App) activityCell(e store.HistoryEntry, col int) {
	t := s.Palette
	switch col {
	case 0:
		fallback := func() {
			ui.Icon(kindIcon(e.Kind)).Style(s.Width(20), s.Height(20), s.TextColor(t.TextMuted)).Label(kindLabel(e.Kind))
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
		ui.Text(e.OriginalName).Style(s.FontWeight(s.Semibold), s.SingleLine(true)).TruncateMiddle().TooltipTruncated()
		if e.Error != "" || e.RuleName != "" {
			ui.Text(func() string {
				if e.Error != "" {
					return ReasonText(e.Error)
				}
				return locales.EntryRule(RuleText(e.RuleName))
			}).Style(s.TextColor(t.TextMuted), s.FontSize(12), s.SingleLine(true)).TooltipTruncated()
		}
	case 2:
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(StatusColor(e.Status))).Children(func() {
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
				}).Style(s.FontSize(11), s.TextColor(t.TextMuted))
			})
		}
	case 3:
		path, color := e.RemotePath, t.Text
		if path == "" && e.RemoteName != "" {
			path, color = e.RemoteDir+"/"+e.RemoteName, t.TextMuted
		}
		ui.Text(path).Style(s.TextColor(color), s.SingleLine(true)).TruncateMiddle().TooltipTruncated()
	case 4:
		if e.Size > 0 {
			ui.Text(HumanSize(e.Size)).Style(s.SingleLine(true), s.TextAlign(s.End)).TooltipTruncated()
		}
	case 5:
		// Keep the clock visible when the user narrows the column.
		ui.Text(TimeText(e.CapturedAt, a.plat.Now())).
			Style(s.TextColor(t.TextMuted), s.SingleLine(true)).TruncateStart().TooltipTruncated()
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
