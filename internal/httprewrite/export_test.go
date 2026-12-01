package httprewrite

var DecompressReader = decompressReader

// IdleDecoders returns the idle decoders for the encoding ("zstd" or "br") that are still alive.
func IdleDecoders(encoding string) []any {
	if encoding == "zstd" {
		return zstdDecoders.alive()
	}
	return brotliDecoders.alive()
}

// ResetIdleDecoders empties both lists of idle decoders.
func ResetIdleDecoders() {
	zstdDecoders.reset()
	brotliDecoders.reset()
}

func (i *idleDecoders[T]) alive() []any {
	i.mu.Lock()
	defer i.mu.Unlock()

	var alive []any
	for _, p := range i.idle {
		if dec := p.Value(); dec != nil {
			alive = append(alive, dec)
		}
	}
	return alive
}

func (i *idleDecoders[T]) reset() {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.idle = nil
}
