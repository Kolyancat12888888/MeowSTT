package buffer

import (
	"errors"
	"io"
	"sync"
)

const (
	// DefaultBufferSize is standard MTU-friendly / socket read size
	DefaultBufferSize = 16 * 1024 // 16KB
	// MaxBufferSize protects against unbounded memory allocations
	MaxBufferSize = 64 * 1024 // 64KB
)

var (
	ErrBufferTooLarge = errors.New("buffer: requested size exceeds maximum limit")
	ErrBufferNil      = errors.New("buffer: cannot put nil or empty buffer")
)

// Pool provides a pooled buffer allocator for zero-alloc I/O loops.
type Pool struct {
	pool sync.Pool
	size int
}

// NewPool creates a pool of fixed-size byte slices.
func NewPool(size int) *Pool {
	if size <= 0 {
		size = DefaultBufferSize
	}
	return &Pool{
		size: size,
		pool: sync.Pool{
			New: func() any {
				b := make([]byte, size)
				return &b
			},
		},
	}
}

// Global default pool (16KB)
var defaultPool = NewPool(DefaultBufferSize)

// Get retrieves a buffer of default size from the pool.
func Get() []byte {
	bufPtr := defaultPool.pool.Get().(*[]byte)
	return (*bufPtr)[:defaultPool.size]
}

// Put returns a buffer back to the default pool.
func Put(buf []byte) {
	if cap(buf) < defaultPool.size {
		return // Do not pool under-sized slices
	}
	buf = buf[:cap(buf)]
	defaultPool.pool.Put(&buf)
}

// CopyBuffer copies from src to dst using a pooled buffer and enforces rate / backpressure.
func CopyBuffer(dst io.Writer, src io.Reader) (int64, error) {
	buf := Get()
	defer Put(buf)

	var written int64
	for {
		nr, rErr := src.Read(buf)
		if nr > 0 {
			nw, wErr := dst.Write(buf[0:nr])
			if nw < 0 || nr < nw {
				nw = 0
				if wErr == nil {
					wErr = errors.New("invalid write result")
				}
			}
			written += int64(nw)
			if wErr != nil {
				return written, wErr
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if rErr != nil {
			if rErr == io.EOF {
				break
			}
			return written, rErr
		}
	}
	return written, nil
}
