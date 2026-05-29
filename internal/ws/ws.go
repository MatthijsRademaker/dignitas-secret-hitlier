// Package ws is a small, dependency-free RFC 6455 WebSocket server
// implementation. It only covers what this game needs: a server-side
// upgrade, reading masked text frames from the client, replying to pings,
// and writing unmasked text frames back. No compression, no client mode.
package ws

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

const magicGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// Conn is a single WebSocket connection.
type Conn struct {
	netConn net.Conn
	br      *bufio.Reader
	wmu     sync.Mutex // serialises writes (engine goroutine + ping replies)
	closed  bool
}

// Upgrade performs the WebSocket handshake on an HTTP request and hijacks the
// connection. The returned Conn is ready for ReadMessage / WriteText.
func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	if !strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") ||
		!strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, errors.New("ws: not a websocket upgrade request")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, errors.New("ws: missing Sec-WebSocket-Key")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("ws: response writer does not support hijacking")
	}
	netConn, brw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}

	h := sha1.New()
	h.Write([]byte(key + magicGUID))
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil))

	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := brw.WriteString(resp); err != nil {
		netConn.Close()
		return nil, err
	}
	if err := brw.Flush(); err != nil {
		netConn.Close()
		return nil, err
	}
	return &Conn{netConn: netConn, br: brw.Reader}, nil
}

// ReadMessage blocks until a complete text message arrives, or returns an
// error on close/EOF. Ping frames are answered transparently; control and
// continuation frames are handled internally.
func (c *Conn) ReadMessage() (string, error) {
	var payload []byte
	var msgOpcode byte
	for {
		fin, opcode, data, err := c.readFrame()
		if err != nil {
			return "", err
		}
		switch opcode {
		case 0x0: // continuation
			payload = append(payload, data...)
		case 0x1, 0x2: // text / binary
			msgOpcode = opcode
			payload = append(payload, data...)
		case 0x8: // close
			c.Close()
			return "", io.EOF
		case 0x9: // ping -> pong
			c.writeFrame(0xA, data)
			continue
		case 0xA: // pong
			continue
		default:
			return "", errors.New("ws: unknown opcode")
		}
		if fin && (msgOpcode == 0x1 || msgOpcode == 0x2 || opcode == 0x0) {
			return string(payload), nil
		}
	}
}

func (c *Conn) readFrame() (fin bool, opcode byte, payload []byte, err error) {
	var hdr [2]byte
	if _, err = io.ReadFull(c.br, hdr[:]); err != nil {
		return
	}
	fin = hdr[0]&0x80 != 0
	opcode = hdr[0] & 0x0f
	masked := hdr[1]&0x80 != 0
	length := int(hdr[1] & 0x7f)

	switch length {
	case 126:
		var ext [2]byte
		if _, err = io.ReadFull(c.br, ext[:]); err != nil {
			return
		}
		length = int(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err = io.ReadFull(c.br, ext[:]); err != nil {
			return
		}
		length = int(binary.BigEndian.Uint64(ext[:]))
	}

	var maskKey [4]byte
	if masked {
		if _, err = io.ReadFull(c.br, maskKey[:]); err != nil {
			return
		}
	}
	payload = make([]byte, length)
	if _, err = io.ReadFull(c.br, payload); err != nil {
		return
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return
}

// WriteText sends a single unmasked text frame.
func (c *Conn) WriteText(s string) error {
	return c.writeFrame(0x1, []byte(s))
}

func (c *Conn) writeFrame(opcode byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed {
		return errors.New("ws: connection closed")
	}
	var header []byte
	b0 := byte(0x80) | opcode // FIN + opcode
	n := len(payload)
	switch {
	case n < 126:
		header = []byte{b0, byte(n)}
	case n < 65536:
		header = []byte{b0, 126, byte(n >> 8), byte(n)}
	default:
		header = make([]byte, 10)
		header[0] = b0
		header[1] = 127
		binary.BigEndian.PutUint64(header[2:], uint64(n))
	}
	if _, err := c.netConn.Write(header); err != nil {
		return err
	}
	if _, err := c.netConn.Write(payload); err != nil {
		return err
	}
	return nil
}

// Close shuts down the connection.
func (c *Conn) Close() {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	c.netConn.Close()
}
