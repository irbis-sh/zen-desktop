package httprewrite_test

import (
	"bytes"
	"fmt"
	"io"
	"testing"

	"github.com/irbis-sh/zen-desktop/internal/httprewrite"
)

// BenchmarkStreamRewriteHTMLEncoded decodes a 300 KB page through StreamRewriteHTML. Allocations per
// response vary between runs, because a GC frees the idle decoders and the next response creates one.
func BenchmarkStreamRewriteHTMLEncoded(b *testing.B) {
	var page bytes.Buffer
	for i := 0; page.Len() < 300<<10; i++ {
		fmt.Fprintf(&page, `<div class="item item-%d"><a href="/items/%d">Item %d</a></div>`+"\n", i, i*7919, i)
	}

	tests := []struct {
		name     string
		encoding string
		body     []byte
	}{
		{"zstd 8 MiB window", "zstd", zstdStreamFrame(b, page.Bytes(), 8<<20)},
		{"brotli", "br", brotliCompress(b, page.Bytes(), 22)},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				res := newEncodedHTTPResponse(tt.encoding, tt.body)
				err := httprewrite.StreamRewriteHTML(res, func(src io.ReadCloser, dst *io.PipeWriter) {
					defer src.Close()
					_, err := io.Copy(dst, src)
					dst.CloseWithError(err)
				})
				if err != nil {
					b.Fatalf("StreamRewriteHTML error: %v", err)
				}
				if _, err := io.Copy(io.Discard, res.Body); err != nil {
					b.Fatalf("read body: %v", err)
				}
			}
		})
	}
}
