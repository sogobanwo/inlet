package evm

import (
	"context"
	"fmt"
	"time"

	"github.com/jes-labs/inlet/internal/adapters"
)

// StreamBlocks streams blocks sequentially from startHeight over a Go channel.
// Automatically reconnects with exponential backoff on RPC errors.
func (a *Adapter) StreamBlocks(ctx context.Context, startHeight int64) (<-chan adapters.Block, error) {
	blockChan := make(chan adapters.Block)

	go func() {
		defer close(blockChan)

		currentHeight := startHeight
		baseDelay := a.cfg.ReconnectBase
		maxDelay := a.cfg.ReconnectMax
		delay := baseDelay

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			// 1. Fetch block with full transactions (for native transfers)
			block, err := a.GetBlockByNumber(ctx, currentHeight, true)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				fmt.Printf("[WARN] EVM get block %d error: %v. Retrying in %s...\n", currentHeight, err, delay)
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
				if delay *= 2; delay > maxDelay {
					delay = maxDelay
				}
				continue
			}

			// Block not yet mined; wait for next poll tick
			if block == nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(a.cfg.PollInterval):
				}
				continue
			}

			// 2. Fetch ERC-20 transfer logs for this block
			hexHeight := fmt.Sprintf("0x%x", currentHeight)
			filter := LogFilter{
				FromBlock: hexHeight,
				ToBlock:   hexHeight,
				Topics:    [][]string{{erc20TransferTopic}},
			}
			logs, err := a.GetLogs(ctx, filter)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				fmt.Printf("[WARN] EVM get logs for block %d error: %v. Retrying in %s...\n", currentHeight, err, delay)
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
				if delay *= 2; delay > maxDelay {
					delay = maxDelay
				}
				continue
			}

			// 3. Parse block and logs into adapters.Block
			parsedBlock, err := a.ParseBlock(block, logs)
			if err != nil {
				fmt.Printf("[ERROR] EVM parse block %d failed: %v\n", currentHeight, err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
				continue
			}

			// 4. Emit to block channel
			select {
			case <-ctx.Done():
				return
			case blockChan <- *parsedBlock:
				currentHeight++
				delay = baseDelay // Reset backoff on successful block delivery
			}
		}
	}()

	return blockChan, nil
}
