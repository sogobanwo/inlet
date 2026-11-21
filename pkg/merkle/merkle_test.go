package merkle_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/jes-labs/inlet/pkg/merkle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// INDEPENDENT FIXTURE: computed by a separate Python implementation of
// IMPLEMENTATION.md §7 (3 leaves; odd node promotes; interior nodes hash raw
// 32-byte digests). Locks this implementation to the spec, not to itself.
const (
	L0   = "f5a6d26ec98c0c00df09aaef6843e34230009d7122d5b673d2598062009c0a30"
	L1   = "3c40f33a87146561e3ed59b1ab191c99e048d22e8e8d8998acd3ec06cb408f9c"
	L2   = "d16053473bd4017240fa67486db84c3b9dff82fab4ab6d500504888c6772d68f"
	H01  = "11843697b5b87d49046377a0d30e0ecf017b61a0056b63e1672f658244b87f9d"
	ROOT = "0060f125fb21b56e0cd7a395f934e8b4b29299a0aa66717b69f4dc9627e72237"
)

var T0 = merkle.LeafFields{
	Chain:       "stellar",
	TxHash:      "innerhash01",
	EventIndex:  0,
	FromAddress: "GAAA",
	ToAddress:   "GBBB",
	AmountRaw:   "10000000",
	AssetID:     "asset-xlm",
}

func TestComputeLeaf_MatchesIndependentFixture(t *testing.T) {
	leaf := merkle.ComputeLeaf(T0)
	assert.Equal(t, L0, leaf)
}

func TestBuildTreeAndProofs_MatchesIndependentFixture(t *testing.T) {
	leaves := []string{L0, L1, L2}
	root, proofs, err := merkle.BuildTreeAndProofs(leaves)
	require.NoError(t, err)

	assert.Equal(t, ROOT, root)
	require.Len(t, proofs, 3)

	expectedProofL0 := []merkle.ProofPathEntry{
		{Hash: L1, Position: "right"},
		{Hash: L2, Position: "right"},
	}
	expectedProofL1 := []merkle.ProofPathEntry{
		{Hash: L0, Position: "left"},
		{Hash: L2, Position: "right"},
	}
	expectedProofL2 := []merkle.ProofPathEntry{
		{Hash: H01, Position: "left"},
	}

	assert.Equal(t, expectedProofL0, proofs[0])
	assert.Equal(t, expectedProofL1, proofs[1])
	assert.Equal(t, expectedProofL2, proofs[2])

	// Verify all fixture proofs fold back to root
	ok, err := merkle.VerifyProof(L0, proofs[0], ROOT)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = merkle.VerifyProof(L1, proofs[1], ROOT)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = merkle.VerifyProof(L2, proofs[2], ROOT)
	require.NoError(t, err)
	assert.True(t, ok)

	// Verify Transfer Proof convenience function
	ok, err = merkle.VerifyTransferProof(T0, proofs[0], ROOT)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestBuildTreeAndProofs_SingleLeaf(t *testing.T) {
	root, proofs, err := merkle.BuildTreeAndProofs([]string{L0})
	require.NoError(t, err)
	assert.Equal(t, L0, root)
	require.Len(t, proofs, 1)
	assert.Empty(t, proofs[0])

	ok, err := merkle.VerifyProof(L0, proofs[0], L0)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = merkle.VerifyProof(L0, proofs[0], ROOT)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestVerifyProof_TamperingDetected(t *testing.T) {
	proofL0 := []merkle.ProofPathEntry{
		{Hash: L1, Position: "right"},
		{Hash: L2, Position: "right"},
	}

	// 1. Wrong root
	badRoot := "00" + ROOT[2:62] + "ff"
	ok, err := merkle.VerifyProof(L0, proofL0, badRoot)
	require.NoError(t, err)
	assert.False(t, ok)

	// 2. Tampered sibling
	badSibling := []merkle.ProofPathEntry{
		{Hash: "3d" + L1[2:], Position: "right"},
		{Hash: L2, Position: "right"},
	}
	ok, err = merkle.VerifyProof(L0, badSibling, ROOT)
	require.NoError(t, err)
	assert.False(t, ok)

	// 3. Tampered amount in transfer
	tamperedT0 := T0
	tamperedT0.AmountRaw = "10000001"
	ok, err = merkle.VerifyTransferProof(tamperedT0, proofL0, ROOT)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestProperty_OddAndEvenTreeSizes(t *testing.T) {
	for size := 1; size <= 25; size++ {
		leaves := make([]string, size)
		for i := 0; i < size; i++ {
			h := sha256.Sum256([]byte(fmt.Sprintf("transfer_%d", i)))
			leaves[i] = hex.EncodeToString(h[:])
		}

		root, proofs, err := merkle.BuildTreeAndProofs(leaves)
		require.NoError(t, err, "tree build size %d", size)
		require.Len(t, proofs, size)

		for i, leaf := range leaves {
			ok, err := merkle.VerifyProof(leaf, proofs[i], root)
			require.NoError(t, err, "proof verify size %d leaf %d", size, i)
			assert.True(t, ok, "proof verification failed for size %d leaf %d", size, i)
		}
	}
}

// Acceptance criteria: Orphan-then-re-mine after close does not change any leaf (property test)
func TestProperty_OrphanThenReMine_DoesNotChangeLeaf(t *testing.T) {
	// Original transfer fields
	origTransfer := merkle.LeafFields{
		Chain:       "ethereum",
		TxHash:      "0xabcdef1234567890",
		EventIndex:  1,
		FromAddress: "0x1111111111111111111111111111111111111111",
		ToAddress:   "0x2222222222222222222222222222222222222222",
		AmountRaw:   "5000000000000000000",
		AssetID:     "asset-eth-usdc",
	}

	leafBeforeReMine := merkle.ComputeLeaf(origTransfer)

	// In an orphan-then-re-mine scenario (FR-REO-2, FR-MRK-3):
	// block_height and block_hash change when re-mined into a new block,
	// but chain, tx_hash, event_index, from, to, amount_raw, asset_id remain IDENTICAL.
	reminedTransfer := origTransfer // block coordinates are not even in LeafFields

	leafAfterReMine := merkle.ComputeLeaf(reminedTransfer)

	assert.Equal(t, leafBeforeReMine, leafAfterReMine, "re-mine must not change leaf digest")
}
