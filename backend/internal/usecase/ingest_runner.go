package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/entity"
)

const (
	SyncStatusHealthy = "healthy"
	SyncStatusLagging = "lagging"
	SyncStatusHalted  = "halted"
)

type BlockSource interface {
	Blocks(ctx context.Context, from int64) (<-chan adapters.Block, error)
}

type ChainSyncStore interface {
	ChainSyncState(ctx context.Context, chainID string) (syncStatus string, lastProcessedHeight int64, err error)
	RecordSyncError(ctx context.Context, chainID, message string) error
}

type BlockProcessor interface {
	ProcessBlock(ctx context.Context, chainID string, blockHeight int64, blockHash string, transfers []entity.Transfer) error
}

type BlockWithParentProcessor interface {
	ProcessBlockWithParent(ctx context.Context, chainID string, blockHeight int64, blockHash, parentHash string, transfers []entity.Transfer) error
}

type BlockMapper interface {
	MapBlock(ctx context.Context, block adapters.Block) (transfers []entity.Transfer, skippedUnmonitored int, err error)
}

type RunnerConfig struct {
	HaltPollInterval time.Duration // how often to re-check sync_status
	RetryBaseDelay   time.Duration // first restart delay after a failure
	RetryMaxDelay    time.Duration // cap for exponential backoff
}

func DefaultRunnerConfig() RunnerConfig {
	return RunnerConfig{HaltPollInterval: 2 * time.Second, RetryBaseDelay: time.Second, RetryMaxDelay: time.Minute}
}

// IngestRunner owns the block loop (FR-CHN-4):
//   - sync_status is checked before every block; 'halted' stops the stream at
//     that boundary (the in-flight block, if any, still commits, and
//     AdvanceCursor preserves the halt).
//   - while halted no stream is open; when resumed the loop re-reads the
//     persisted cursor and restarts from cursor+1.
//   - a failed block (map or process) aborts the stream and replays from the
//     persisted cursor with backoff. The idempotent insert makes replay safe;
//     skipping ahead would lose that block's deposits for good.
type IngestRunner struct {
	cfg        RunnerConfig
	source     BlockSource
	state      ChainSyncStore
	process    BlockProcessor
	mapper     BlockMapper
	reconciler *ReorgReconciler
	chainID    string
	log        *slog.Logger
}

func NewIngestRunner(cfg RunnerConfig, source BlockSource, state ChainSyncStore, process BlockProcessor, mapper BlockMapper, chainID string, log *slog.Logger) *IngestRunner {
	return &IngestRunner{cfg: cfg, source: source, state: state, process: process, mapper: mapper, chainID: chainID, log: log}
}

func (r *IngestRunner) WithReconciler(reconciler *ReorgReconciler) *IngestRunner {
	r.reconciler = reconciler
	return r
}

func (r *IngestRunner) Run(ctx context.Context) {
	failures := 0
	for ctx.Err() == nil {
		status, height, err := r.state.ChainSyncState(ctx, r.chainID)
		if err != nil {
			failures++
			r.log.Error("read chain sync state", "chain_id", r.chainID, "err", err)
			sleepCtx(ctx, r.backoff(failures))
			continue
		}
		if status == SyncStatusHalted {
			sleepCtx(ctx, r.cfg.HaltPollInterval)
			continue
		}

		processed, err := r.runStream(ctx, height+1)
		if ctx.Err() != nil {
			return
		}
		if processed > 0 {
			failures = 0
		}
		if err != nil {
			failures++
			r.log.Error("ingest stream failed; will restart from cursor",
				"chain_id", r.chainID, "failures", failures, "err", err)
			if recErr := r.state.RecordSyncError(ctx, r.chainID, err.Error()); recErr != nil {
				r.log.Error("record sync error", "chain_id", r.chainID, "err", recErr)
			}
			sleepCtx(ctx, r.backoff(failures))
		}
	}
}

// runStream returns a nil error when it stopped because of a halt or ctx
// cancel, and an error for anything that should be retried.
func (r *IngestRunner) runStream(ctx context.Context, from int64) (int, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel() // stops the adapter's stream goroutine

	blocks, err := r.source.Blocks(streamCtx, from)
	if err != nil {
		return 0, fmt.Errorf("start block stream from %d: %w", from, err)
	}
	r.log.Info("block stream started", "chain_id", r.chainID, "from_height", from)

	haltTick := time.NewTicker(r.cfg.HaltPollInterval)
	defer haltTick.Stop()

	processed := 0
	for {
		select {
		case <-streamCtx.Done():
			return processed, nil

		case <-haltTick.C: // halt must work even if the stream goes quiet
			halted, err := r.isHalted(ctx)
			if err != nil {
				return processed, err
			}
			if halted {
				r.log.Info("chain halted; stopping stream", "chain_id", r.chainID)
				return processed, nil
			}

		case block, ok := <-blocks:
			if !ok {
				if streamCtx.Err() != nil {
					return processed, nil
				}
				return processed, errors.New("block stream closed unexpectedly")
			}

			// Block boundary: a halt takes effect before this block is
			// processed. The unprocessed block is re-fetched on resume
			// because the cursor never moved past it.
			halted, err := r.isHalted(ctx)
			if err != nil {
				return processed, err
			}
			if halted {
				r.log.Info("chain halted; stopping at block boundary", "chain_id", r.chainID, "next_height", block.Height)
				return processed, nil
			}

			// Reorg check (EVM family §4.1): parent-hash mismatch detection
			if r.reconciler != nil {
				detected, err := r.reconciler.Detect(ctx, r.chainID, block.Height, block.Parent)
				if err != nil {
					return processed, fmt.Errorf("detect reorg at block %d: %w", block.Height, err)
				}
				if detected {
					forkPoint, abandoned, err := r.reconciler.Reconcile(ctx, r.chainID, block)
					if err != nil {
						return processed, fmt.Errorf("reconcile reorg at block %d: %w", block.Height, err)
					}
					r.log.Warn("reorg reconciled: restarting stream from fork point",
						"chain_id", r.chainID, "fork_point", forkPoint, "abandoned_blocks", len(abandoned))
					// Exiting stream causes runner to re-read cursor from DB and restart from forkPoint+1
					return processed, nil
				}
			}

			transfers, skipped, err := r.mapper.MapBlock(ctx, block)
			if err != nil {
				return processed, fmt.Errorf("map block %d: %w", block.Height, err)
			}
			if proc, ok := r.process.(BlockWithParentProcessor); ok {
				if err := proc.ProcessBlockWithParent(ctx, r.chainID, block.Height, block.Hash, block.Parent, transfers); err != nil {
					return processed, fmt.Errorf("process block %d: %w", block.Height, err)
				}
			} else {
				if err := r.process.ProcessBlock(ctx, r.chainID, block.Height, block.Hash, transfers); err != nil {
					return processed, fmt.Errorf("process block %d: %w", block.Height, err)
				}
			}
			processed++
			r.log.Info("block processed", "chain_id", r.chainID, "height", block.Height,
				"transfers", len(transfers), "skipped_unmonitored", skipped)
		}
	}
}

func (r *IngestRunner) isHalted(ctx context.Context) (bool, error) {
	status, _, err := r.state.ChainSyncState(ctx, r.chainID)
	return status == SyncStatusHalted, err
}

func (r *IngestRunner) backoff(failures int) time.Duration {
	d := r.cfg.RetryBaseDelay
	for i := 1; i < failures && d < r.cfg.RetryMaxDelay; i++ {
		d *= 2
	}
	if d > r.cfg.RetryMaxDelay {
		d = r.cfg.RetryMaxDelay
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
