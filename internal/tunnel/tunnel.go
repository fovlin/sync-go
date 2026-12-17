package tunnel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
)

const maxFrame = 1 << 20

type Conn struct {
	conn net.Conn
	aead cipher.AEAD
	buf  []byte
	kind byte
}

func SendHello(conn net.Conn, name string, check bool) error {
	data, err := json.Marshal(struct {
		Name  string `json:"name"`
		Check bool   `json:"check"`
	}{Name: name, Check: check})
	if err != nil {
		return err
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := conn.Write(header[:]); err != nil {
		return err
	}
	_, err = conn.Write(data)
	return err
}

func ReceiveHello(conn net.Conn) (string, bool, error) {
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return "", false, err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > 4096 {
		return "", false, fmt.Errorf("invalid hello size: %d", size)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(conn, data); err != nil {
		return "", false, err
	}
	var hello struct {
		Name  string `json:"name"`
		Check bool   `json:"check"`
	}
	if err := json.Unmarshal(data, &hello); err != nil {
		return "", false, err
	}
	return hello.Name, hello.Check, nil
}

func Wrap(conn net.Conn, token string) (*Conn, error) {
	block, err := aes.NewCipher(key(token))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Conn{conn: conn, aead: aead}, nil
}

func Dial(addr, token string) (*Conn, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	tunnel, err := Wrap(conn, token)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return tunnel, nil
}

func key(token string) []byte {
	sum := sha256.Sum256([]byte("sync-go:" + token))
	return sum[:]
}

func (c *Conn) Close() error {
	return c.conn.Close()
}

func (c *Conn) WriteJSON(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.frame('J', data)
}

func (c *Conn) ReadJSON(value any) error {
	if err := c.next(); err != nil {
		return err
	}
	if c.kind != 'J' {
		return fmt.Errorf("expected json frame")
	}
	if err := json.Unmarshal(c.buf, value); err != nil {
		return err
	}
	c.buf = nil
	return nil
}

func (c *Conn) WriteBinary(data []byte) error {
	return c.frame('B', data)
}

func (c *Conn) ReadBinary(target []byte) (int, error) {
	total := 0
	for total < len(target) {
		if len(c.buf) == 0 {
			if total > 0 {
				return total, nil
			}
			if err := c.next(); err != nil {
				return total, err
			}
			if c.kind != 'B' {
				return total, fmt.Errorf("expected binary frame")
			}
		}
		size := copy(target[total:], c.buf)
		c.buf = c.buf[size:]
		total += size
	}
	return total, nil
}

func (c *Conn) frame(kind byte, data []byte) error {
	plain := make([]byte, 1+len(data))
	plain[0] = kind
	copy(plain[1:], data)

	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	sealed := c.aead.Seal(nonce, nonce, plain, nil)

	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(sealed)))
	if _, err := c.conn.Write(header[:]); err != nil {
		return err
	}
	_, err := c.conn.Write(sealed)
	return err
}

func (c *Conn) next() error {
	var header [4]byte
	if _, err := io.ReadFull(c.conn, header[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > maxFrame {
		return fmt.Errorf("invalid frame size: %d", size)
	}
	frame := make([]byte, size)
	if _, err := io.ReadFull(c.conn, frame); err != nil {
		return err
	}

	nonceSize := c.aead.NonceSize()
	if len(frame) <= nonceSize {
		return fmt.Errorf("invalid frame")
	}
	plain, err := c.aead.Open(nil, frame[:nonceSize], frame[nonceSize:], nil)
	if err != nil {
		return fmt.Errorf("decrypt frame: %w", err)
	}
	if len(plain) == 0 {
		return fmt.Errorf("empty frame")
	}
	c.kind = plain[0]
	c.buf = plain[1:]
	return nil
}
