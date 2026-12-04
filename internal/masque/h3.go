package masque

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/quic-go/qpack"
	"github.com/quic-go/quic-go/quicvarint"
)

// Just enough HTTP/3 (RFC 9114) for one Extended CONNECT request and HTTP
// Datagrams (RFC 9297). A general HTTP/3 client is not used on purpose:
// Cloudflare's MASQUE edge does not announce Extended CONNECT in its
// SETTINGS, and generic clients refuse to send the request then.

const (
	frameData     = 0x0
	frameHeaders  = 0x1
	frameSettings = 0x4

	streamTypeControl = 0x0

	settingMaxFieldSectionSize = 0x6
	settingH3Datagram          = 0x33
	// SETTINGS_H3_DATAGRAM from draft-ietf-masque-h3-datagram-00; the
	// official client still sends it next to the RFC value.
	settingH3DatagramDraft00 = 0x276

	// maxHeaderFrame bounds the response HEADERS frame we accept.
	maxHeaderFrame = 64 << 10
)

// controlStream is written once on our HTTP/3 control stream: the stream
// type and our SETTINGS.
func controlStream() []byte {
	var s []byte
	s = quicvarint.Append(s, settingMaxFieldSectionSize)
	s = quicvarint.Append(s, maxHeaderFrame)
	s = quicvarint.Append(s, settingH3Datagram)
	s = quicvarint.Append(s, 1)
	s = quicvarint.Append(s, settingH3DatagramDraft00)
	s = quicvarint.Append(s, 1)
	b := quicvarint.Append(nil, streamTypeControl)
	b = quicvarint.Append(b, frameSettings)
	b = quicvarint.Append(b, uint64(len(s)))
	return append(b, s...)
}

// connectRequest encodes the HEADERS frame of the CONNECT-IP request, with
// the header order of common HTTP/3 clients and no User-Agent.
func connectRequest(authority, protocol string) ([]byte, error) {
	var hdr bytes.Buffer
	enc := qpack.NewEncoder(&hdr)
	for _, f := range []qpack.HeaderField{
		{Name: ":authority", Value: authority},
		{Name: ":method", Value: "CONNECT"},
		{Name: ":path", Value: "/"},
		{Name: ":scheme", Value: "https"},
		{Name: ":protocol", Value: protocol},
		{Name: "capsule-protocol", Value: "?1"},
	} {
		if err := enc.WriteField(f); err != nil {
			return nil, err
		}
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	b := quicvarint.Append(nil, frameHeaders)
	b = quicvarint.Append(b, uint64(hdr.Len()))
	return append(b, hdr.Bytes()...), nil
}

// readResponse reads frames up to the response HEADERS and returns the
// status code. Unknown and reserved frame types are skipped as RFC 9114
// requires; 1xx responses are skipped too.
func readResponse(r quicvarint.Reader) (int, error) {
	for {
		typ, err := quicvarint.Read(r)
		if err != nil {
			return 0, err
		}
		n, err := quicvarint.Read(r)
		if err != nil {
			return 0, err
		}
		switch typ {
		case frameHeaders:
			if n > maxHeaderFrame {
				return 0, fmt.Errorf("response header too large (%d bytes)", n)
			}
			buf := make([]byte, n)
			if _, err := io.ReadFull(r, buf); err != nil {
				return 0, err
			}
			status, err := statusOf(buf)
			if err != nil {
				return 0, err
			}
			if status >= 100 && status < 200 {
				continue
			}
			return status, nil
		case frameData:
			return 0, errors.New("DATA frame before the response headers")
		default:
			if _, err := io.CopyN(io.Discard, r, int64(n)); err != nil {
				return 0, err
			}
		}
	}
}

func statusOf(block []byte) (int, error) {
	next := qpack.NewDecoder().Decode(block)
	for {
		f, err := next()
		if errors.Is(err, io.EOF) {
			return 0, errors.New("response without :status")
		}
		if err != nil {
			return 0, fmt.Errorf("decode response headers: %w", err)
		}
		if f.Name == ":status" {
			code, err := strconv.Atoi(f.Value)
			if err != nil {
				return 0, fmt.Errorf("bad :status %q", f.Value)
			}
			return code, nil
		}
	}
}
