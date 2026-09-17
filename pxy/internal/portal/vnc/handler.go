// Package vnc provides capabilities to proxy RFB VNC websocket streams to a local TCP socket.
package vnc

import (
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	slogctx "github.com/veqryn/slog-context"
)

// ProxyBridge tunnels a WebSocket connection to a local TCP port (RFB/VNC
// protocol) bidirectionally.
func ProxyBridge(ctx context.Context, wsConn *websocket.Conn, tcpAddr string) {
	tcpConn, err := net.DialTimeout("tcp", tcpAddr, 3*time.Second)
	if err != nil {
		slogctx.Error(ctx, "failed to dial TCP VNC server", slog.String("addr", tcpAddr), slogctx.Err(err))
		return
	}
	defer tcpConn.Close()

	var wg sync.WaitGroup
	wg.Add(2)

	// Read from TCP socket -> Write binary messages to WebSocket.
	go func() {
		defer wg.Done()
		defer wsConn.Close()
		buf := make([]byte, 32*1024)
		for {
			n, err := tcpConn.Read(buf)
			if err != nil {
				if err != io.EOF {
					slogctx.Debug(ctx, "tcp read error", slogctx.Err(err))
				}
				break
			}
			if err := wsConn.WriteMessage(websocket.BinaryMessage, buf[:n]); err != nil {
				slogctx.Debug(ctx, "websocket write error", slogctx.Err(err))
				break
			}
		}
	}()

	// Read from WebSocket -> Write to TCP socket.
	go func() {
		defer wg.Done()
		defer tcpConn.Close()
		for {
			msgType, data, err := wsConn.ReadMessage()
			if err != nil {
				if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					slogctx.Debug(ctx, "websocket read error", slogctx.Err(err))
				}
				break
			}
			if msgType == websocket.BinaryMessage {
				if _, err := tcpConn.Write(data); err != nil {
					slogctx.Debug(ctx, "tcp write error", slogctx.Err(err))
					break
				}
			}
		}
	}()

	wg.Wait()
}
