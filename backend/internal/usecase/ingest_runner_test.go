package usecase

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/entity"
)

func blk(h int64) adapters.Block { return adapters.Block{Height: h, Hash: fmt.Sprintf("hash%d", h)} }

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// runnerFakeSource scripts one block list per Blocks() call. After a list is
// drained the channel stays open until the stream ctx is cancelled (like a
// live stream), unless closeWhenDrained is set.
type runnerFakeSource struct {
	mu               sync.Mutex
	streams          [][]adapters.Block
	closeWhenDrained bool
	froms            []int64
	ctxs             []context.Context
}

func (s *runnerFakeSource) Blocks(ctx context.Context, from int64) (<-chan adapters.Block, error) {
	s.mu.Lock()
	idx := len(s.froms)
	s.froms = append(s.froms, from)
	s.ctxs = append(s.ctxs, ctx)
	var blocks []adapters.Block
	if idx < len(s.streams) {
		blocks = s.streams[idx]
	}
	s.mu.Unlock()

	ch := make(chan adapters.Block)
	go func() {
		defer close(ch)
		for _, b := range blocks {
			select {
			case ch <- b:
			case <-ctx.Done():
				return
			}
		}
		if s.closeWhenDrained {
			return
		}
		<-ctx.Done()
	}()
	return ch, nil
}

func (s *runnerFakeSource) fromsSnapshot() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int64(nil), s.froms...)
}

func (s *runnerFakeSource) ctxsSnapshot() []context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]context.Context(nil), s.ctxs...)
}

type runnerFakeState struct {
	mu     sync.Mutex
	halted bool
	height int64
	errs   []string
}

func (s *runnerFakeState) ChainSyncState(context.Context, string) (string, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.halted {
		return SyncStatusHalted, s.height, nil
	}
	return SyncStatusHealthy, s.height, nil
}

func (s *runnerFakeState) RecordSyncError(_ context.Context, _, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errs = append(s.errs, msg)
	return nil
}

func (s *runnerFakeState) setHalted(v bool)  { s.mu.Lock(); s.halted = v; s.mu.Unlock() }
func (s *runnerFakeState) setHeight(h int64) { s.mu.Lock(); s.height = h; s.mu.Unlock() }
func (s *runnerFakeState) errors() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.errs...)
}

type runnerFakeProcessor struct {
	state        *runnerFakeState
	mu           sync.Mutex
	processed    []int64
	failures     map[int64]int // remaining forced failures per height
	afterProcess func(height int64)
}

func (p *runnerFakeProcessor) ProcessBlock(_ context.Context, _ string, height int64, _ string, _ []entity.Transfer) error {
	p.mu.Lock()
	if p.failures[height] > 0 {
		p.failures[height]--
		p.mu.Unlock()
		return errors.New("forced process failure")
	}
	p.processed = append(p.processed, height)
	p.mu.Unlock()
	p.state.setHeight(height) // simulates AdvanceCursor in the same commit
	if p.afterProcess != nil {
		p.afterProcess(height)
	}
	return nil
}

func (p *runnerFakeProcessor) processedHeights() []int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]int64(nil), p.processed...)
}

type runnerFakeMapper struct {
	mu       sync.Mutex
	failures map[int64]int
}

func (m *runnerFakeMapper) MapBlock(_ context.Context, b adapters.Block) ([]entity.Transfer, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failures[b.Height] > 0 {
		m.failures[b.Height]--
		return nil, 0, errors.New("forced map failure")
	}
	return nil, 0, nil
}

func startRunner(t *testing.T, src *runnerFakeSource, st *runnerFakeState, p *runnerFakeProcessor, m *runnerFakeMapper) (stop func()) {
	t.Helper()
	cfg := RunnerConfig{HaltPollInterval: 5 * time.Millisecond, RetryBaseDelay: time.Millisecond, RetryMaxDelay: 5 * time.Millisecond}
	r := NewIngestRunner(cfg, src, st, p, m, "chain-1", testLog())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("runner did not stop after cancel")
		}
	}
}

func joinErrs(errs []string) string { return strings.Join(errs, " | ") }

func TestIngestRunner_ResumesFromPersistedCursor(t *testing.T) {
	src := &runnerFakeSource{streams: [][]adapters.Block{{blk(41), blk(42)}}}
	st := &runnerFakeState{height: 40}
	p := &runnerFakeProcessor{state: st}
	stop := startRunner(t, src, st, p, &runnerFakeMapper{})
	defer stop()

	waitFor(t, func() bool { return len(p.processedHeights()) == 2 })
	if froms := src.fromsSnapshot(); froms[0] != 41 {
		t.Fatalf("expected the first stream to start at cursor+1=41, got %v", froms)
	}
}

func TestIngestRunner_HaltStopsAtNextBlockBoundary_ResumeRestartsFromCursor(t *testing.T) {
	src := &runnerFakeSource{streams: [][]adapters.Block{{blk(1), blk(2), blk(3)}, {blk(2), blk(3)}}}
	st := &runnerFakeState{}
	p := &runnerFakeProcessor{state: st}
	// The halt lands while block 1 is committing, i.e. before block 2's boundary.
	p.afterProcess = func(h int64) {
		if h == 1 {
			st.setHalted(true)
		}
	}
	stop := startRunner(t, src, st, p, &runnerFakeMapper{})
	defer stop()

	waitFor(t, func() bool {
		c := src.ctxsSnapshot()
		return len(c) >= 1 && c[0].Err() != nil // stream cancelled by the halt
	})
	if got := p.processedHeights(); !reflect.DeepEqual(got, []int64{1}) {
		t.Fatalf("expected only block 1 processed before the halt, got %v", got)
	}

	time.Sleep(40 * time.Millisecond)
	if n := len(src.fromsSnapshot()); n != 1 {
		t.Fatalf("no new stream may open while halted, got %d streams", n)
	}

	st.setHalted(false)
	waitFor(t, func() bool { return len(p.processedHeights()) == 3 })
	if froms := src.fromsSnapshot(); len(froms) != 2 || froms[1] != 2 {
		t.Fatalf("expected resume from cursor+1 (froms [1 2]), got %v", froms)
	}
	if got := p.processedHeights(); !reflect.DeepEqual(got, []int64{1, 2, 3}) {
		t.Fatalf("expected [1 2 3] with no gap or duplicate, got %v", got)
	}
}

func TestIngestRunner_StartsHalted_OpensNoStreamUntilResumed(t *testing.T) {
	src := &runnerFakeSource{streams: [][]adapters.Block{{blk(1)}}}
	st := &runnerFakeState{halted: true}
	p := &runnerFakeProcessor{state: st}
	stop := startRunner(t, src, st, p, &runnerFakeMapper{})
	defer stop()

	time.Sleep(40 * time.Millisecond)
	if n := len(src.fromsSnapshot()); n != 0 {
		t.Fatalf("expected no stream while halted, got %d", n)
	}
	st.setHalted(false)
	waitFor(t, func() bool { return len(p.processedHeights()) == 1 })
}

func TestIngestRunner_FailedBlockIsRetriedFromCursorNotSkipped(t *testing.T) {
	src := &runnerFakeSource{streams: [][]adapters.Block{{blk(1), blk(2), blk(3)}, {blk(2), blk(3)}}}
	st := &runnerFakeState{}
	p := &runnerFakeProcessor{state: st, failures: map[int64]int{2: 1}}
	stop := startRunner(t, src, st, p, &runnerFakeMapper{})
	defer stop()

	waitFor(t, func() bool { return len(p.processedHeights()) == 3 })
	// If the runner skipped past the failure we'd see 3 processed before 2.
	if got := p.processedHeights(); !reflect.DeepEqual(got, []int64{1, 2, 3}) {
		t.Fatalf("expected [1 2 3], got %v", got)
	}
	if froms := src.fromsSnapshot(); froms[0] != 1 || froms[1] != 2 {
		t.Fatalf("expected restart from the persisted cursor (1 then 2), got %v", froms)
	}
	if e := joinErrs(st.errors()); !strings.Contains(e, "process block 2") {
		t.Fatalf("expected the failure to be recorded for the dashboard, got %q", e)
	}
}

func TestIngestRunner_MapFailureFailsBlockAndReplays(t *testing.T) {
	src := &runnerFakeSource{streams: [][]adapters.Block{{blk(1), blk(2)}, {blk(2)}}}
	st := &runnerFakeState{}
	p := &runnerFakeProcessor{state: st}
	m := &runnerFakeMapper{failures: map[int64]int{2: 1}}
	stop := startRunner(t, src, st, p, m)
	defer stop()

	waitFor(t, func() bool { return len(p.processedHeights()) == 2 })
	if got := p.processedHeights(); !reflect.DeepEqual(got, []int64{1, 2}) {
		t.Fatalf("expected [1 2], got %v", got)
	}
	if e := joinErrs(st.errors()); !strings.Contains(e, "map block 2") {
		t.Fatalf("expected a recorded map failure, got %q", e)
	}
}

func TestIngestRunner_UnexpectedStreamCloseRestartsFromCursor(t *testing.T) {
	src := &runnerFakeSource{streams: [][]adapters.Block{{blk(1)}, {blk(2)}}, closeWhenDrained: true}
	st := &runnerFakeState{}
	p := &runnerFakeProcessor{state: st}
	stop := startRunner(t, src, st, p, &runnerFakeMapper{})
	defer stop()

	waitFor(t, func() bool { return len(p.processedHeights()) == 2 })
	if froms := src.fromsSnapshot(); froms[0] != 1 || froms[1] != 2 {
		t.Fatalf("expected restarts from 1 then 2, got %v", froms)
	}
	if e := joinErrs(st.errors()); !strings.Contains(e, "closed unexpectedly") {
		t.Fatalf("expected the close to be recorded, got %q", e)
	}
}
