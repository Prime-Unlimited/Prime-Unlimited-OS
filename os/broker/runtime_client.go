package main

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"time"
)

type rtClient struct {
	path string
	conn net.Conn
	n    int
}

func (c *rtClient) subscribe() error {
	if c.path == "" {
		return errors.New("restart required")
	}
	if c.conn == nil {
		conn, err := net.DialTimeout("unix", c.path, 300*time.Millisecond)
		if err != nil {
			return errors.New("restart required")
		}
		got, err := rtCommand(conn, 1, helloBody())
		if err != nil || got != 1 {
			_ = conn.Close()
			return errors.New("restart required")
		}
		c.conn = conn
	}
	got, err := rtCommand(c.conn, 2, streamBody(streamCapture))
	if err != nil || got != 2 {
		if c.n == 0 {
			c.reset()
		}
		return errors.New("restart required")
	}
	c.n++
	return nil
}

func (c *rtClient) unsubscribe() {
	if c.n == 0 {
		return
	}
	if c.conn != nil {
		_, _ = rtCommand(c.conn, 3, streamBody(streamCapture))
	}
	c.n--
	if c.n == 0 {
		c.reset()
	}
}

func (c *rtClient) reset() {
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.n = 0
}

func helloBody() []byte {
	body := make([]byte, 12)
	binary.LittleEndian.PutUint32(body[0:4], 0x00010000)
	copy(body[4:], "broker")
	return body
}

func streamBody(stream uint16) []byte {
	body := make([]byte, 2)
	binary.LittleEndian.PutUint16(body, stream)
	return body
}

func rtCommand(conn net.Conn, kind uint32, body []byte) (uint32, error) {
	_ = conn.SetDeadline(time.Now().Add(300 * time.Millisecond))
	head := make([]byte, 8)
	binary.LittleEndian.PutUint32(head[0:4], uint32(len(body)))
	binary.LittleEndian.PutUint32(head[4:8], kind)
	if _, err := conn.Write(head); err != nil {
		return 0, err
	}
	if len(body) > 0 {
		if _, err := conn.Write(body); err != nil {
			return 0, err
		}
	}
	if _, err := io.ReadFull(conn, head); err != nil {
		return 0, err
	}
	size := binary.LittleEndian.Uint32(head[0:4])
	got := binary.LittleEndian.Uint32(head[4:8])
	if size > 4088 {
		return 0, errors.New("restart required")
	}
	if size > 0 {
		if _, err := io.ReadFull(conn, make([]byte, size)); err != nil {
			return 0, err
		}
	}
	return got, nil
}
