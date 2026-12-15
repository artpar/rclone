// Package dbhash implements the dropbox hash as described in
//
// https://www.dropbox.com/developers/reference/content-hash
package dbhash

import (
	"crypto/sha256"
	"encoding"
	"hash"
)

const (
	// BlockSize of the checksum in bytes.
	BlockSize = sha256.BlockSize
	// Size of the checksum in bytes.
	Size          = sha256.BlockSize
	bytesPerBlock = 4 * 1024 * 1024
)

type digest struct {
	n         int // bytes written into blockHash so far
	blockHash hash.Hash
	totalHash hash.Hash
}

// New returns a new hash.Hash computing the Dropbox checksum.
func New() hash.Hash {
	d := &digest{}
	d.Reset()
	return d
}

// writeBlockHash writes the current block hash into the total hash
func (d *digest) writeBlockHash() error {
	if _, err := d.totalHash.Write(d.blockHash.Sum(nil)); err != nil {
		return err
	}
	d.n = 0
	d.blockHash.Reset()
	return nil
}

// Write writes len(p) bytes from p to the underlying data stream. It returns
// the number of bytes written from p (0 <= n <= len(p)) and any error
// encountered that caused the write to stop early. Write must return a non-nil
// error if it returns n < len(p). Write must not modify the slice data, even
// temporarily.
//
// Implementations must not retain p.
func (d *digest) Write(p []byte) (n int, err error) {
	for len(p) > 0 {
		toWrite := min(bytesPerBlock-d.n, len(p))
		written, err := d.blockHash.Write(p[:toWrite])
		n += written
		d.n += written
		if err != nil {
			return n, err
		}
		p = p[written:]
		if d.n == bytesPerBlock {
			if err := d.writeBlockHash(); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}

// Sum appends the current hash to b without changing either SHA-256 state.
func (d *digest) Sum(b []byte) []byte {
	if d.n == 0 {
		return d.totalHash.Sum(b)
	}
	// Both states use crypto/sha256. Snapshot only the completed blocks,
	// because the partial block may get more input after Sum.
	state, err := d.totalHash.(encoding.BinaryMarshaler).MarshalBinary()
	if err != nil {
		return b
	}
	total := sha256.New()
	if err := total.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); err != nil {
		return b
	}
	if _, err := total.Write(d.blockHash.Sum(nil)); err != nil {
		return b
	}
	return total.Sum(b)
}

// Reset resets the Hash to its initial state.
func (d *digest) Reset() {
	d.n = 0
	d.totalHash = sha256.New()
	d.blockHash = sha256.New()
}

// Size returns the number of bytes Sum will return.
func (d *digest) Size() int {
	return d.totalHash.Size()
}

// BlockSize returns the hash's underlying block size.
// The Write method must be able to accept any amount
// of data, but it may operate more efficiently if all writes
// are a multiple of the block size.
func (d *digest) BlockSize() int {
	return d.totalHash.BlockSize()
}

// Sum returns the Dropbox checksum of the data.
func Sum(data []byte) [Size]byte {
	var d digest
	d.Reset()
	_, _ = d.Write(data)
	var out [Size]byte
	d.Sum(out[:0])
	return out
}

// must implement this interface
var _ hash.Hash = (*digest)(nil)
