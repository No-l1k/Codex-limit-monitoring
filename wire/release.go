package wire

import (
	"crypto/sha256"
	"fmt"
)

type Release struct {
	Version   int64
	Digest    [32]byte
	Signature []byte
}

func (r Release) Message() []byte {
	return fmt.Appendf(nil, "LimitMonitor/windows/amd64/%d/%x", r.Version, r.Digest)
}
func (r Release) Matches(data []byte) bool { return sha256.Sum256(data) == r.Digest }
