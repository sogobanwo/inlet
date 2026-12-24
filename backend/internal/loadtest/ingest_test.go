//go:build loadtest

package loadtest

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// buildBlock makes one synthetic block: mostly transfers to seeded memo routes,
// 1% with an unknown memo so they are recorded unrouted (the reconciliation
// path), all confirmed with a block height like the Stellar mapper produces.
func buildBlock(runID string, ch *chainFx, height int64, n int, rng *rand.Rand) (string, []entity.Transfer) {
	hash := fmt.Sprintf("lt-hash-%s-%d", runID, height)
	out := make([]entity.Transfer, n)
	for i := range out {
		r := ch.routes[rng.Intn(len(ch.routes))]
		memoType := "id"
		memo := r.memo
		if rng.Intn(100) == 0 {
			memo = strconv.Itoa(900000000 + rng.Intn(1000000))
		}
		h := height
		bh := hash
		out[i] = entity.Transfer{
			ChainID:            ch.id,
			MonitoredAccountID: r.accountID,
			AssetID:            ch.assetID,
			TxHash:             fmt.Sprintf("%s-%d-%d", runID, height, i),
			EventIndex:         0,
			From:               fromAddr,
			To:                 toAddr,
			MemoType:           &memoType,
			Memo:               &memo,
			AmountRaw:          "1000000",
			Status:             "confirmed",
			BlockHeight:        &h,
			BlockHash:          &bh,
			Confirmations:      1,
		}
	}
	return hash, out
}

type chainResult struct {
	lat       []time.Duration
	transfers int
	err       error
}

func driveChain(ctx context.Context, in *usecase.Ingest, ch *chainFx, perBlock int, runID string, stop time.Time, seed int64) chainResult {
	rng := rand.New(rand.NewSource(seed))
	var res chainResult
	for time.Now().Before(stop) {
		ch.nextHeight++
		hash, block := buildBlock(runID, ch, ch.nextHeight, perBlock, rng)
		t0 := time.Now()
		if err := in.ProcessBlock(ctx, ch.id, ch.nextHeight, hash, block); err != nil {
			res.err = fmt.Errorf("chain %s block %d: %w", ch.name, ch.nextHeight, err)
			return res
		}
		res.lat = append(res.lat, time.Since(t0))
		res.transfers += perBlock
	}
	return res
}

// TestIngest_SustainedBlockCommit drives the real ingest path (route
// resolution + batched inserts + cursor advance in one commit) for a fixed time
// per scenario, one writer per chain exactly like production (one ingester per
// chain), and reports commit latency and throughput. It is a closed loop: each
// writer submits the next block as soon as the last commit returns, so the
// latency is service time at saturation and the throughput is the ceiling for
// that block size.
//
// Environment (all optional):
//
//	LOADTEST_TRANSFERS      transfers per block, comma list       (default 0,10,100,500)
//	LOADTEST_CHAIN_COUNTS   concurrent chains, comma list         (default 1,4)
//	LOADTEST_DURATION       time per scenario                     (default 30s)
//	LOADTEST_P95_BUDGET_MS  fail a scenario whose p95 exceeds it  (default off)
func TestIngest_SustainedBlockCommit(t *testing.T) {
	perBlockList := envInts("LOADTEST_TRANSFERS", []int{0, 10, 100, 500})
	chainCounts := envInts("LOADTEST_CHAIN_COUNTS", []int{1, 4})
	duration := envDuration("LOADTEST_DURATION", 30*time.Second)
	budget := time.Duration(envInt("LOADTEST_P95_BUDGET_MS", 0)) * time.Millisecond

	chains := loadChains(t)
	pg := repo.NewPostgres(testDB)
	in := usecase.NewIngest(pg, pg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	runID := strconv.FormatInt(time.Now().UnixNano(), 36)

	rep.addf("## Sustained block commit (real ProcessBlock path)")
	rep.addf("")
	rep.addf("Per scenario: %s of back-to-back blocks per chain, first 5 blocks per chain discarded as warm-up. 1%% of transfers carry an unknown memo (recorded unrouted).", duration)
	rep.addf("")
	rep.addf("| transfers/block | chains | blocks | blocks/s | transfers/s | p50 ms | p95 ms | p99 ms | max ms |")
	rep.addf("|---:|---:|---:|---:|---:|---:|---:|---:|---:|")

	for _, count := range chainCounts {
		if count > len(chains) {
			t.Logf("skipping chain count %d: only %d load chains are seeded", count, len(chains))
			continue
		}
		for _, perBlock := range perBlockList {
			count, perBlock := count, perBlock
			t.Run(fmt.Sprintf("%dchains_%dtransfers", count, perBlock), func(t *testing.T) {
				stop := time.Now().Add(duration)
				results := make([]chainResult, count)
				var wg sync.WaitGroup
				start := time.Now()
				for i := 0; i < count; i++ {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						results[i] = driveChain(context.Background(), in, chains[i], perBlock, runID, stop, int64(i)+1)
					}(i)
				}
				wg.Wait()
				elapsed := time.Since(start)

				var all []time.Duration
				transfers := 0
				for _, r := range results {
					if r.err != nil {
						t.Fatalf("ProcessBlock failed: %v", r.err)
					}
					lat := r.lat
					if len(lat) > 5 {
						lat = lat[5:]
					}
					all = append(all, lat...)
					transfers += r.transfers
				}
				if len(all) == 0 {
					t.Fatal("no blocks were committed")
				}
				sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
				p95 := percentile(all, 95)

				rep.addf("| %d | %d | %d | %.1f | %.0f | %.1f | %.1f | %.1f | %.1f |",
					perBlock, count, len(all),
					float64(len(all))/elapsed.Seconds(), float64(transfers)/elapsed.Seconds(),
					ms(percentile(all, 50)), ms(p95), ms(percentile(all, 99)), ms(all[len(all)-1]))

				if budget > 0 && p95 > budget {
					t.Errorf("p95 block commit %.1f ms exceeds the budget of %.1f ms", ms(p95), ms(budget))
				}
			})
		}
	}
	rep.addf("")
}
