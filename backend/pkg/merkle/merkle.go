package merkle

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
)

// ProofPathEntry represents one step in the Merkle proof path.
// Sibling position indicates whether the sibling is on the "left" or "right" of the current hash.
type ProofPathEntry struct {
	Hash     string `json:"hash"`
	Position string `json:"position"` // "left" | "right"
}

// LeafFields holds the values used to compute a transfer leaf digest.
// IMPLEMENTATION.md §7:
// leaf = SHA-256( chain.name || "|" || tx_hash || "|" || event_index || "|" ||
//
//	from_address || "|" || to_address || "|" ||
//	amount_raw || "|" || asset.id || "|" ||
//	customer_id || "|" || salt ) UTF-8, no trailing sep.
//
// The customer is the wallet the deposit was credited to. The salt is random
// per deposit: everything else can be read off the public chain, so without it
// anyone holding a sibling hash could test guesses about who was credited.
//
// Block coordinates are deliberately excluded so post-anchor re-mines cannot invalidate proofs.
type LeafFields struct {
	Chain       string
	TxHash      string
	EventIndex  int
	FromAddress string
	ToAddress   string
	AmountRaw   string
	AssetID     string
	CustomerID  string
	Salt        string
}

// ComputeLeaf computes the 32-byte SHA-256 leaf digest as a lowercase hex string.
func ComputeLeaf(f LeafFields) string {
	preimage := f.Chain + "|" +
		f.TxHash + "|" +
		strconv.Itoa(f.EventIndex) + "|" +
		f.FromAddress + "|" +
		f.ToAddress + "|" +
		f.AmountRaw + "|" +
		f.AssetID + "|" +
		f.CustomerID + "|" +
		f.Salt

	digest := sha256.Sum256([]byte(preimage))
	return hex.EncodeToString(digest[:])
}

// BuildTreeAndProofs takes a list of 32-byte hex leaf digests and builds the Merkle tree.
// Interior nodes are computed as SHA-256(rawBytes(left) || rawBytes(right)).
// Odd nodes promote unchanged.
// Returns the Merkle root (64-char lowercase hex) and a proof path for each input leaf.
// For a single-leaf tree (len == 1), root == leaf, and proof path is empty.
func BuildTreeAndProofs(leafHexes []string) (string, [][]ProofPathEntry, error) {
	if len(leafHexes) == 0 {
		return "", nil, errors.New("cannot build tree with 0 leaves")
	}

	leaves := make([][32]byte, len(leafHexes))
	for i, h := range leafHexes {
		raw, err := hex.DecodeString(h)
		if err != nil || len(raw) != 32 {
			return "", nil, fmt.Errorf("invalid leaf hash %q at index %d: %w", h, i, err)
		}
		copy(leaves[i][:], raw)
	}

	if len(leaves) == 1 {
		return leafHexes[0], [][]ProofPathEntry{{}}, nil
	}

	proofs := make([][]ProofPathEntry, len(leaves))
	for i := range proofs {
		proofs[i] = make([]ProofPathEntry, 0)
	}

	type node struct {
		hash    [32]byte
		indices []int
	}

	currentLevel := make([]node, len(leaves))
	for i, l := range leaves {
		currentLevel[i] = node{
			hash:    l,
			indices: []int{i},
		}
	}

	for len(currentLevel) > 1 {
		var nextLevel []node
		n := len(currentLevel)
		i := 0
		for i < n {
			if i+1 < n {
				left := currentLevel[i]
				right := currentLevel[i+1]

				leftHex := hex.EncodeToString(left.hash[:])
				rightHex := hex.EncodeToString(right.hash[:])

				for _, idx := range left.indices {
					proofs[idx] = append(proofs[idx], ProofPathEntry{
						Hash:     rightHex,
						Position: "right",
					})
				}
				for _, idx := range right.indices {
					proofs[idx] = append(proofs[idx], ProofPathEntry{
						Hash:     leftHex,
						Position: "left",
					})
				}

				var combined [64]byte
				copy(combined[0:32], left.hash[:])
				copy(combined[32:64], right.hash[:])
				parentHash := sha256.Sum256(combined[:])

				combinedIndices := make([]int, 0, len(left.indices)+len(right.indices))
				combinedIndices = append(combinedIndices, left.indices...)
				combinedIndices = append(combinedIndices, right.indices...)

				nextLevel = append(nextLevel, node{
					hash:    parentHash,
					indices: combinedIndices,
				})
				i += 2
			} else {
				// Odd node promotes unchanged to the next level
				nextLevel = append(nextLevel, currentLevel[i])
				i++
			}
		}
		currentLevel = nextLevel
	}

	rootHex := hex.EncodeToString(currentLevel[0].hash[:])
	return rootHex, proofs, nil
}

// VerifyProof verifies that a leaf folds up to the root along proofPath.
func VerifyProof(leafHex string, proofPath []ProofPathEntry, rootHex string) (bool, error) {
	currBytes, err := hex.DecodeString(leafHex)
	if err != nil || len(currBytes) != 32 {
		return false, fmt.Errorf("invalid leaf hex: %w", err)
	}

	for _, step := range proofPath {
		sibBytes, err := hex.DecodeString(step.Hash)
		if err != nil || len(sibBytes) != 32 {
			return false, fmt.Errorf("invalid sibling hex %q: %w", step.Hash, err)
		}

		var combined [64]byte
		if step.Position == "left" {
			copy(combined[0:32], sibBytes)
			copy(combined[32:64], currBytes)
		} else if step.Position == "right" {
			copy(combined[0:32], currBytes)
			copy(combined[32:64], sibBytes)
		} else {
			return false, fmt.Errorf("unknown position: %q", step.Position)
		}

		digest := sha256.Sum256(combined[:])
		currBytes = digest[:]
	}

	return hex.EncodeToString(currBytes) == rootHex, nil
}

// VerifyTransferProof computes the leaf from fields and verifies the proofPath against rootHex.
func VerifyTransferProof(f LeafFields, proofPath []ProofPathEntry, rootHex string) (bool, error) {
	leaf := ComputeLeaf(f)
	return VerifyProof(leaf, proofPath, rootHex)
}
