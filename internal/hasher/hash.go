package hasher

import (
	"hash"
	"io"
	"os"

	"github.com/cespare/xxhash/v2"
)

func HashFile(path string) (uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return HashReader(f)
}

func HashReader(r io.Reader) (uint64, error) {
	h := xxhash.New()
	if _, err := io.Copy(h, r); err != nil {
		return 0, err
	}
	return h.Sum64(), nil
}

func HashBytes(data []byte) uint64 {
	return xxhash.Sum64(data)
}

func New() hash.Hash {
	return xxhash.New()
}
