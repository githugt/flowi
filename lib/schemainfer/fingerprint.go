// SPDX-License-Identifier: Apache-2.0

package schemainfer

import (
	"encoding/json"
	"hash/maphash"
)

// seed makes fingerprints differ between runs, so none can be stored or compared across processes.
//
//nolint:gochecknoglobals // one seed for the process, set once
var seed = maphash.MakeSeed()

// Fingerprint is a hash of the shape Infer would describe: the types, the keys of objects, the formats of strings and
// the distinct shapes of array elements, not the values. Two samples with the same fingerprint have the same inferred
// schema, so a schema that already took one in need not take the other: that is the point, since inferring and
// merging a big body allocates a schema node for each of its values. It allocates next to nothing itself.
//
// A collision, about one in 2^64, would skip one widening; the next different shape widens it.
func Fingerprint(sample any) uint64 {
	budget := MaxNodes
	return fingerprint(sample, 0, &budget)
}

// Tags keep a string from hashing like a number, and so on.
const (
	tagNull uint64 = iota + 1
	tagBool
	tagString
	tagInteger
	tagNumber
	tagArray
	tagObject
	tagTruncated
	tagOther
)

func fingerprint(v any, depth int, budget *int) uint64 {
	*budget--
	if depth > MaxDepth || *budget < 0 {
		return mixHash(tagTruncated, 0)
	}
	switch x := v.(type) {
	case nil:
		return mixHash(tagNull, 0)
	case bool:
		return mixHash(tagBool, 0)
	case string:
		return mixHash(tagString, maphash.String(seed, formatOf(x)))
	case json.Number:
		if numberType(x) == "integer" {
			return mixHash(tagInteger, 0)
		}
		return mixHash(tagNumber, 0)
	case float64:
		if floatType(x) == "integer" {
			return mixHash(tagInteger, 0)
		}
		return mixHash(tagNumber, 0)
	case int, int64:
		return mixHash(tagInteger, 0)
	case []any:
		return arrayFingerprint(x, depth, budget)
	case map[string]any:
		// Keys come in any order, so the parts are added, not chained.
		var sum uint64
		for k, val := range x {
			sum += mixHash(maphash.String(seed, k), fingerprint(val, depth+1, budget))
		}
		return mixHash(tagObject, sum)
	}
	return mixHash(tagOther, 0)
}

// arrayFingerprint chains the distinct element shapes in the order they first appear, which is the order Infer
// unites them in.
func arrayFingerprint(items []any, depth int, budget *int) uint64 {
	var seen []uint64
	var seenSet map[uint64]struct{} // only for an array with many shapes
	h := tagArray
	for _, it := range items {
		f := fingerprint(it, depth+1, budget)
		if seenSet != nil {
			if _, dup := seenSet[f]; dup {
				continue
			}
			seenSet[f] = struct{}{}
		} else {
			dup := false
			for _, s := range seen {
				if s == f {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			if seen = append(seen, f); len(seen) > 8 {
				seenSet = make(map[uint64]struct{}, 32)
				for _, s := range seen {
					seenSet[s] = struct{}{}
				}
			}
		}
		h = mixHash(h, f)
	}
	return mixHash(tagArray, h)
}

// mixHash combines two words (the finaliser of splitmix64 over their sum with a odd multiple of one of them).
func mixHash(a, b uint64) uint64 {
	z := a*0x9e3779b97f4a7c15 + b + 0x632be59bd9b4e019
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
