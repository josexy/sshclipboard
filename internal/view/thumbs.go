package view

import (
	"net"
	"os"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// Cache work and its result together. Only the window thread touches the
// map and signals. An unreadable file keeps its nil result.
type thumbCache struct {
	redraw  func(func())
	bitmaps map[string]*ui.Signal[*ui.Bitmap]
}

func newThumbCache(redraw func(func())) *thumbCache {
	return &thumbCache{redraw: redraw, bitmaps: make(map[string]*ui.Signal[*ui.Bitmap])}
}

func (tc *thumbCache) get(path string) *ui.Signal[*ui.Bitmap] {
	if path == "" || tc.redraw == nil {
		return nil
	}
	if result := tc.bitmaps[path]; result != nil {
		return result
	}
	result := ui.NewSignal[*ui.Bitmap](nil)
	tc.bitmaps[path] = result
	go func() {
		if data, err := os.ReadFile(path); err == nil {
			if bitmap, err := ui.DecodeBitmap(data); err == nil {
				tc.redraw(func() { result.Set(bitmap) })
			}
		}
	}()
	return result
}

func hostPort(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }
