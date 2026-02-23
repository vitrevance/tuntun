package server

import (
	"sync"

	"github.com/gorilla/websocket"
)

type WebsocketConn struct {
	conn *websocket.Conn
	wmux sync.Mutex
	rmux sync.Mutex
}

func (t *WebsocketConn) Close() error {
	return t.Close()
}

func (t *WebsocketConn) WriteMessage(messageType int, data []byte) error {
	t.wmux.Lock()
	defer t.wmux.Unlock()
	return t.conn.WriteMessage(messageType, data)
}

func (t *WebsocketConn) ReadMessage() (int, []byte, error) {
	t.rmux.Lock()
	defer t.rmux.Unlock()
	return t.conn.ReadMessage()
}
