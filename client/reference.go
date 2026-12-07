package client

import (
	"crypto/rand"
	"math/big"
)

// Character pools, matching the PHP package's TransRef pools.
const (
	PoolAlnum    = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	PoolAlpha    = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	PoolHexdec   = "0123456789abcdef"
	PoolNumeric  = "0123456789"
	PoolNozero   = "123456789"
	PoolDistinct = "2345679ACDEFHJKLMNPRSTUVWXYZ"
)

// ReferenceLength is the default length of a generated reference.
const ReferenceLength = 25

// GenTranxRef returns a unique, cryptographically random 25-character
// alphanumeric transaction reference, like Paystack::genTranxRef().
func GenTranxRef() string {
	return GenerateReference(ReferenceLength, PoolAlnum)
}

// GenerateReference returns a random string of length characters drawn
// uniformly from pool, using crypto/rand. It panics only if the system's
// secure random source fails, which crypto/rand treats as fatal.
func GenerateReference(length int, pool string) string {
	if length <= 0 || pool == "" {
		return ""
	}

	max := big.NewInt(int64(len(pool)))
	out := make([]byte, length)
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("paystack: secure random source failed: " + err.Error())
		}
		out[i] = pool[n.Int64()]
	}

	return string(out)
}
