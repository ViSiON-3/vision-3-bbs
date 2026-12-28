package sshserver

import (
	"bytes"
	"io"
)

// maxPacket is the most output put into one SSH packet, in bytes. SyncTERM up
// to 1.9 can stop reading for good when a larger packet reaches it in pieces,
// as on a slow line: its screen freezes while its keys still arrive. In tests
// it froze with packets of 24000 bytes and not with 16000; x/crypto/ssh would
// otherwise make them up to 32 KB. File transfers already write this much at
// a time (see internal/transfer), so they are sent as before. The session's
// own Write turns \n into \r\n after the split, which can add a little.
const maxPacket = 8 * 1024

// writeSmallPackets sends p through send in packets of at most maxPacket
// bytes and returns how much was sent. A carriage return is kept in the same
// packet as what follows it, because the session's own Write turns a \n
// without one into \r\n.
func writeSmallPackets(p []byte, send func([]byte) (int, error)) (int, error) {
	sent := 0
	for len(p) > 0 {
		size := len(p)
		if size > maxPacket {
			size = len(bytes.TrimRight(p[:maxPacket], "\r"))
			if size == 0 { // nothing but carriage returns: leave one for what follows
				size = maxPacket - 1
			}
		}
		n, err := send(p[:size])
		sent += n
		if err != nil {
			return sent, err
		}
		if n < size {
			return sent, io.ErrShortWrite
		}
		p = p[size:]
	}
	return sent, nil
}
