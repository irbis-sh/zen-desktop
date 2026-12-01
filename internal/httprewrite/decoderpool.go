package httprewrite

import (
	"io"
	"net/http"
	"sync"
	"weak"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

// Decoders of finished responses, kept for the next ones. A new decoder allocates its window again for
// every response: megabytes for zstd, and hundreds of kilobytes for brotli.
//
// A zstd decoder created inside a synctest bubble must never reach this list. It uses a channel
// internally, and reusing it outside the bubble crashes the test binary ("receive on synctest channel
// from outside bubble"). The crash is intermittent, because a GC may free the decoder first. So a bubble
// test that reads a zstd body to the end must not run in parallel, and must empty the list after
// synctest.Test returns, for example with runtime.GC(), which clears the weak pointers.
var (
	zstdDecoders   idleDecoders[zstd.Decoder]
	brotliDecoders idleDecoders[brotli.Reader]
)

// zstdMaxWindow is 8 MiB, the largest window RFC 9659 allows in HTTP and the limit Chromium and Firefox
// enforce. A frame sets its own window and the decoder allocates it up front, so without a limit a
// few bytes can cost hundreds of MiB, and a reused decoder would keep that window.
const zstdMaxWindow = 8 << 20

func newZstdDecoder(src io.Reader) (io.ReadCloser, error) {
	dec := zstdDecoders.take()
	if dec == nil {
		var err error
		// One goroutine, so decoding runs inside Read. The default starts goroutines that keep running until
		// the body ends or the decoder is closed, and both Close and Reset wait for them, so they hang while
		// upstream stalls. Bodies arrive slower than they decode, so the extra goroutines wouldn't speed
		// anything up.
		dec, err = zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(zstdMaxWindow))
		if err != nil {
			return nil, err
		}
	}
	if err := dec.Reset(src); err != nil {
		return nil, err
	}
	return &pooledDecoder{dec: dec, put: func() { zstdDecoders.put(dec) }}, nil
}

func newBrotliDecoder(src io.Reader) io.ReadCloser {
	dec := brotliDecoders.take()
	if dec == nil {
		dec = new(brotli.Reader)
	}
	_ = dec.Reset(src) // Always nil.
	return &pooledDecoder{dec: dec, put: func() { brotliDecoders.put(dec) }}
}

// pooledDecoder reads through a decoder that it gives back for reuse on Close.
// Like the decoders, it must not be used from two goroutines at once.
type pooledDecoder struct {
	// dec is nil after Close.
	dec io.Reader
	eof bool
	put func()
}

func (d *pooledDecoder) Read(p []byte) (int, error) {
	if d.dec == nil {
		// The decoder may already be decoding another response.
		return 0, http.ErrBodyReadAfterClose
	}
	n, err := d.dec.Read(p)
	if err == io.EOF {
		d.eof = true
	}
	return n, err
}

// Close gives the decoder back if the body was read to the end. Otherwise the decoder is dropped.
// Decoders that failed or stopped part-way are rare, so reusing them would save little. And a caller
// that closes the body while another goroutine is still in Read would hand that decoder to the next
// response.
func (d *pooledDecoder) Close() error {
	if d.dec != nil && d.eof {
		d.put()
	}
	d.dec = nil
	// put holds the decoder strongly. Dropping it lets the GC free the decoder even if the closed
	// pooledDecoder stays reachable.
	d.put = nil
	return nil
}

// idleDecoders holds decoders that are free to reuse.
//
// It holds them by weak pointers, so they don't count as memory in use, and the garbage collector
// frees them at its next cycle. The responses between two cycles share them.
//
// sync.Pool isn't used because it keeps a separate cache per CPU. Documents arrive one at a time on
// whichever CPU is free, so many of them would find their cache empty and create another decoder,
// leaving about ten alive at once, each with a window of up to 8 MiB.
type idleDecoders[T any] struct {
	mu   sync.Mutex
	idle []weak.Pointer[T]
}

// take returns an idle decoder, or nil if there is none.
func (i *idleDecoders[T]) take() *T {
	i.mu.Lock()
	defer i.mu.Unlock()

	for len(i.idle) > 0 {
		last := len(i.idle) - 1
		dec := i.idle[last].Value()
		i.idle = i.idle[:last]
		if dec != nil {
			return dec
		}
	}
	return nil
}

func (i *idleDecoders[T]) put(dec *T) {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.idle = append(i.idle, weak.Make(dec))
}
