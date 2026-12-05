package httprewrite_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"runtime/debug"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/irbis-sh/zen-desktop/internal/httprewrite"
)

// The tests in this file check the lists of idle decoders, which are package-level state, so they don't
// run in parallel.

func TestDecoderReuseGivesCorrectOutput(t *testing.T) {
	// Page A is larger than the 2 MiB window, so in that case the first decode wraps the decoder's history.
	pageA := genAlphanumByteArray(3 << 20)
	pageB := genAlphanumByteArray(1 << 20)
	half := len(pageB) / 2
	multiFrameB := append(zstdStreamFrame(t, pageB[:half], 2<<20), zstdStreamFrame(t, pageB[half:], 8<<20)...)

	tests := []struct {
		name     string
		encoding string
		first    []byte
		second   []byte
	}{
		{"zstd larger window first", "zstd", zstdStreamFrame(t, pageA, 8<<20), zstdStreamFrame(t, pageB, 2<<20)},
		{"zstd smaller window first", "zstd", zstdStreamFrame(t, pageA, 2<<20), zstdStreamFrame(t, pageB, 8<<20)},
		{"zstd multi-frame body second", "zstd", zstdStreamFrame(t, pageA, 8<<20), multiFrameB},
		{"brotli larger window first", "br", brotliCompress(t, pageA, 24), brotliCompress(t, pageB, 16)},
		{"brotli smaller window first", "br", brotliCompress(t, pageA, 16), brotliCompress(t, pageB, 24)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateIdleDecoders(t)

			if err := httprewrite.BufferRewrite(newEncodedHTTPResponse(tt.encoding, tt.first), func(src []byte) []byte { return src }); err != nil {
				t.Fatalf("BufferRewrite error: %v", err)
			}
			idle := httprewrite.IdleDecoders(tt.encoding)
			if len(idle) != 1 {
				t.Fatalf("got %d idle decoders after the first body, want 1", len(idle))
			}

			res := newEncodedHTTPResponse(tt.encoding, tt.second)
			err := httprewrite.BufferRewrite(res, func(src []byte) []byte {
				// BufferRewrite closes the body after the processor returns, so the decoder is still in use.
				// A decoder in use must not be listed, or another response could take it too.
				if n := len(httprewrite.IdleDecoders(tt.encoding)); n != 0 {
					t.Errorf("got %d idle decoders while the second body is decoding, want 0", n)
				}
				return src
			})
			if err != nil {
				t.Fatalf("BufferRewrite error: %v", err)
			}
			got, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if !bytes.Equal(got, pageB) {
				t.Errorf("second body differs from the original page")
			}

			// idle holds the first decoder, so a new decoder can't have the same address.
			if after := httprewrite.IdleDecoders(tt.encoding); len(after) != 1 || after[0] != idle[0] {
				t.Errorf("second body didn't reuse the first body's decoder")
			}
		})
	}
}

func TestDecoderStoppedPartWayIsNotReused(t *testing.T) {
	// The processor's io.Copy stops at the first write after the client closes the body, so the decoder
	// is mid-body when it's closed.
	page := genAlphanumByteArray(4 << 20)

	tests := []struct {
		name     string
		encoding string
		body     []byte
	}{
		{"zstd", "zstd", zstdStreamFrame(t, page, 8<<20)},
		{"brotli", "br", brotliCompress(t, page, 24)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateIdleDecoders(t)

			res := newEncodedHTTPResponse(tt.encoding, tt.body)
			// The processor closes its source after the client has seen the end of the body, so wait for
			// it before checking the list.
			done := make(chan struct{})
			err := httprewrite.StreamRewriteHTML(res, func(src io.ReadCloser, dst *io.PipeWriter) {
				defer close(done)
				defer src.Close()
				_, err := io.Copy(dst, src)
				dst.CloseWithError(err)
			})
			if err != nil {
				t.Fatalf("StreamRewriteHTML error: %v", err)
			}
			if _, err := io.ReadFull(res.Body, make([]byte, 1024)); err != nil {
				t.Fatalf("read body: %v", err)
			}
			res.Body.Close()
			<-done

			if n := len(httprewrite.IdleDecoders(tt.encoding)); n != 0 {
				t.Errorf("got %d idle decoders, want 0", n)
			}
		})
	}
}

func TestFailedDecoderIsNotReused(t *testing.T) {
	brotliBody := brotliCompress(t, genAlphanumByteArray(1<<20), 24)

	tests := []struct {
		name     string
		encoding string
		body     []byte
	}{
		{"zstd window over the limit", "zstd", zstdStreamFrame(t, bytes.Repeat([]byte("<p>Hello, world!</p>"), 1<<16), 16<<20)},
		{"truncated brotli", "br", brotliBody[:len(brotliBody)/2]},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateIdleDecoders(t)

			res := newEncodedHTTPResponse(tt.encoding, tt.body)
			if err := httprewrite.BufferRewrite(res, func(src []byte) []byte { return src }); err == nil {
				t.Fatalf("BufferRewrite succeeded, want an error")
			}

			if n := len(httprewrite.IdleDecoders(tt.encoding)); n != 0 {
				t.Errorf("got %d idle decoders, want 0", n)
			}
		})
	}
}

func TestDecoderReadAfterCloseFails(t *testing.T) {
	page := genAlphanumByteArray(1 << 20)

	tests := []struct {
		name     string
		encoding string
		body     []byte
	}{
		{"zstd", "zstd", zstdStreamFrame(t, page, 8<<20)},
		{"brotli", "br", brotliCompress(t, page, 24)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateIdleDecoders(t)

			dec, err := httprewrite.DecompressReader(bytes.NewReader(tt.body), tt.encoding)
			if err != nil {
				t.Fatalf("create decoder: %v", err)
			}
			if _, err := io.ReadAll(dec); err != nil {
				t.Fatalf("read body: %v", err)
			}
			dec.Close()
			// A second Close must not give the decoder back again, or two responses could share it.
			dec.Close()

			if _, err := dec.Read(make([]byte, 1)); !errors.Is(err, http.ErrBodyReadAfterClose) {
				t.Errorf("Read after Close error = %v, want %v", err, http.ErrBodyReadAfterClose)
			}
			if n := len(httprewrite.IdleDecoders(tt.encoding)); n != 1 {
				t.Errorf("got %d idle decoders, want 1", n)
			}
		})
	}
}

// isolateIdleDecoders empties the lists of idle decoders and turns GC off until the test ends, because a
// GC frees idle decoders.
func isolateIdleDecoders(t *testing.T) {
	t.Helper()

	httprewrite.ResetIdleDecoders()
	gcPercent := debug.SetGCPercent(-1)
	t.Cleanup(func() {
		debug.SetGCPercent(gcPercent)
	})
}

func newEncodedHTTPResponse(encoding string, body []byte) *http.Response {
	res := newHTTPResponse(body)
	res.Header.Set("Content-Encoding", encoding)
	return res
}

// brotliCompress compresses body with the given window, as a base-2 logarithm.
func brotliCompress(tb testing.TB, body []byte, lgwin int) []byte {
	tb.Helper()

	var buf bytes.Buffer
	bw := brotli.NewWriterOptions(&buf, brotli.WriterOptions{Quality: 5, LGWin: lgwin})
	if _, err := bw.Write(body); err != nil {
		tb.Fatalf("brotli write: %v", err)
	}
	if err := bw.Close(); err != nil {
		tb.Fatalf("brotli close: %v", err)
	}
	return buf.Bytes()
}
