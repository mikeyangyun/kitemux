package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/mikeyangyun/kitemux/internal/remote"
)

type size struct {
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

func (s size) valid() bool { return s.Cols >= 2 && s.Cols <= 500 && s.Rows >= 2 && s.Rows <= 250 }

func (c *Console) terminal(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(w, r) || !c.authorized(w, r) {
		return
	}
	record, ok := c.allowed[r.PathValue("name")]
	if c.workspace != nil {
		record, ok = c.workspace.Attachment(r.PathValue("name"))
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	query := r.URL.Query()
	cols, colErr := strconv.ParseUint(query.Get("cols"), 10, 16)
	rows, rowErr := strconv.ParseUint(query.Get("rows"), 10, 16)
	initial := size{uint16(cols), uint16(rows)}
	if colErr != nil || rowErr != nil || !initial.valid() {
		http.Error(w, "Invalid terminal dimensions", http.StatusBadRequest)
		return
	}

	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(64 << 10)
	if _, busy := c.writers.LoadOrStore(record.ID, struct{}{}); busy {
		ws.Close(4009, "Already open in another tab")
		return
	}
	defer c.writers.Delete(record.ID)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	term, err := remote.OpenTerminal(ctx, record, initial.Cols, initial.Rows)
	if err != nil {
		ws.Close(websocket.StatusInternalError, "Could not open SSH client")
		return
	}
	defer term.Close()

	// Both directions must stop when either endpoint disappears. One bounded
	// write at a time lets a slow browser apply backpressure to the PTY.
	done := make(chan websocket.StatusCode, 2)
	go func() { done <- readBrowser(ctx, ws, term) }()
	go func() { done <- sendOutput(ctx, ws, term) }()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case status := <-done:
			term.Close()
			if status != 0 {
				ws.Close(status, "Terminal detached")
			}
			return
		case <-ticker.C:
			timeout, stop := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(timeout)
			stop()
			if err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func readBrowser(ctx context.Context, ws *websocket.Conn, term *remote.Terminal) websocket.StatusCode {
	for {
		kind, data, err := ws.Read(ctx)
		if err != nil {
			return 0
		}
		if kind == websocket.MessageText {
			var next size
			if len(data) > 128 || json.Unmarshal(data, &next) != nil || !next.valid() {
				return websocket.StatusPolicyViolation
			}
			if term.Resize(next.Cols, next.Rows) != nil {
				return websocket.StatusInternalError
			}
			continue
		}
		if _, err := term.Write(data); err != nil {
			return websocket.StatusInternalError
		}
	}
}

func sendOutput(ctx context.Context, ws *websocket.Conn, term *remote.Terminal) websocket.StatusCode {
	buf := make([]byte, 16<<10)
	for {
		n, readErr := term.Read(buf)
		if n > 0 {
			timeout, stop := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Write(timeout, websocket.MessageBinary, buf[:n])
			stop()
			if err != nil {
				return 0
			}
		}
		if errors.Is(readErr, io.EOF) {
			return websocket.StatusNormalClosure
		}
		if readErr != nil {
			return websocket.StatusInternalError
		}
	}
}
