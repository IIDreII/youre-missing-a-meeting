package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// running_engine is an engine on a feed with one reminder due now, which
// posts to the given webhooks.
func running_engine(t *testing.T, hooks ...config.WebhookConfig) *Engine {
	t.Helper()
	cal_srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(ics_reminder_now()))
	}))
	t.Cleanup(cal_srv.Close)
	s, _ := calendar.LoadState(t.TempDir())
	e := New(config.Settings{
		CheckIntervalSeconds: 1,
		LateWindowMinutes:    10,
		Calendars:            []config.CalendarConfig{{URL: cal_srv.URL, ReminderMinutes: []int{5}}},
		Webhooks:             hooks,
	}, s, nil, "")
	return e
}

// A webhook that never answers must not hold up the dispatch loop, desktop
// notifications or another webhook.
func TestDispatch_SlowWebhookDoesNotBlockOthers(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	fast_hit := make(chan struct{}, 4)
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fast_hit <- struct{}{}
	}))
	e := running_engine(t,
		config.WebhookConfig{URL: slow.URL, Format: config.FormatJSON},
		config.WebhookConfig{URL: fast.URL, Format: config.FormatJSON})
	// Cleanups run last first. Stop gives a send in flight time to finish
	// (#193), so the stuck one is released before the engine stops.
	t.Cleanup(slow.Close)
	t.Cleanup(fast.Close)
	t.Cleanup(e.Stop)
	t.Cleanup(func() { close(release) })

	e.Start()
	select {
	case <-fast_hit:
	case <-time.After(3 * time.Second):
		t.Fatal("a webhook behind a stuck one was not called")
	}
}

// An alert that is still being delivered when the engine stops is delivered
// all the same, before Stop returns. The state file recorded it as sent when
// it was queued, so cancelling the send lost it for good, which in headless
// mode was the only channel (#193).
func TestStop_LetsARetryingWebhookFinish(t *testing.T) {
	var hits atomic.Int32
	var delivered_at atomic.Int64
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			// The first attempt fails; the sender waits before it retries.
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		delivered_at.Store(time.Now().UnixNano())
	}))
	t.Cleanup(hook.Close)
	e := running_engine(t, config.WebhookConfig{URL: hook.URL, Format: config.FormatJSON})
	e.Start()

	deadline := time.Now().Add(3 * time.Second)
	for hits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if hits.Load() == 0 {
		t.Fatal("the webhook was not called")
	}

	e.Stop()
	stopped_at := time.Now().UnixNano()

	if got := delivered_at.Load(); got == 0 {
		t.Fatal("the alert was lost when the engine stopped mid-retry")
	} else if got > stopped_at {
		t.Error("the alert arrived after Stop returned")
	}
}

func TestWebhookSender_KeepsOrderPerWebhook(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := new_webhook_sender(ctx)
	var mu sync.Mutex
	got := map[string][]string{}
	done := make(chan struct{}, 8)
	s.send = func(_ context.Context, cfg config.WebhookConfig, body []byte) error {
		mu.Lock()
		got[cfg.URL] = append(got[cfg.URL], string(body))
		mu.Unlock()
		done <- struct{}{}
		return nil
	}
	a, b := config.WebhookConfig{URL: "http://a"}, config.WebhookConfig{URL: "http://b"}
	for _, body := range []string{"1", "2", "3"} {
		s.submit(a, []byte(body))
	}
	s.submit(b, []byte("x"))
	for i := 0; i < 4; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("sends did not finish")
		}
	}
	cancel()
	s.drains.Wait()
	mu.Lock()
	defer mu.Unlock()
	if g := got["http://a"]; len(g) != 3 || g[0] != "1" || g[1] != "2" || g[2] != "3" {
		t.Errorf("order for a = %v, want 1 2 3", g)
	}
	if g := got["http://b"]; len(g) != 1 {
		t.Errorf("b = %v", g)
	}
}

func TestWebhookSender_BoundedQueueDropsNewest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := new_webhook_sender(ctx)
	started := make(chan struct{})
	block := make(chan struct{})
	var mu sync.Mutex
	sent := 0
	s.send = func(ctx context.Context, _ config.WebhookConfig, _ []byte) error {
		mu.Lock()
		sent++
		first := sent == 1
		mu.Unlock()
		if first {
			close(started)
			select {
			case <-block:
			case <-ctx.Done():
			}
		}
		return nil
	}
	wh := config.WebhookConfig{URL: "http://dead"}
	s.submit(wh, []byte("0"))
	<-started
	// One job is in flight; the queue holds webhook_queue_size more and the
	// rest are dropped without blocking.
	for i := 0; i < webhook_queue_size+10; i++ {
		s.submit(wh, []byte("n"))
	}
	close(block)
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := sent
		mu.Unlock()
		if n == 1+webhook_queue_size {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sent %d, want %d", n, 1+webhook_queue_size)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	s.drains.Wait()
}

// flush delivers what was queued when the engine stopped, giving a send
// that is still going the time to finish (#193).
func TestWebhookSender_FlushDeliversWhatWasQueued(t *testing.T) {
	s := new_webhook_sender(context.Background())
	release := make(chan struct{})
	var mu sync.Mutex
	var got []string
	s.send = func(_ context.Context, _ config.WebhookConfig, body []byte) error {
		if string(body) == "1" {
			<-release
		}
		mu.Lock()
		got = append(got, string(body))
		mu.Unlock()
		return nil
	}
	wh := config.WebhookConfig{URL: "http://a"}
	for _, body := range []string{"1", "2", "3"} {
		s.submit(wh, []byte(body))
	}

	flushed := make(chan struct{})
	go func() {
		s.flush(2 * time.Second)
		close(flushed)
	}()
	// Let flush close the queue while the first send is still going.
	time.Sleep(20 * time.Millisecond)
	close(release)

	select {
	case <-flushed:
	case <-time.After(3 * time.Second):
		t.Fatal("flush did not return")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 {
		t.Errorf("delivered %v, want 1 2 3", got)
	}
}

// flush gives up once its grace is over and aborts what is still going.
func TestWebhookSender_FlushGivesUpAfterGrace(t *testing.T) {
	s := new_webhook_sender(context.Background())
	started := make(chan struct{})
	var aborted atomic.Bool
	s.send = func(ctx context.Context, _ config.WebhookConfig, _ []byte) error {
		close(started)
		<-ctx.Done()
		aborted.Store(true)
		return ctx.Err()
	}
	s.submit(config.WebhookConfig{URL: "http://stuck"}, []byte("x"))
	<-started

	began := time.Now()
	s.flush(40 * time.Millisecond)
	s.drains.Wait() // the aborted send ends on its goroutine
	if took := time.Since(began); took < 30*time.Millisecond || took > 2*time.Second {
		t.Errorf("flush took %v, want about its grace", took)
	}
	if !aborted.Load() {
		t.Error("the send that was still going was not aborted")
	}
}

// A job that arrives after flush, from a dispatch outside the engine's
// loop, is sent at once rather than left in a queue nobody drains.
func TestWebhookSender_SubmitAfterFlushSendsInline(t *testing.T) {
	s := new_webhook_sender(context.Background())
	s.flush(0)
	sent := make(chan string, 1)
	s.send = func(_ context.Context, _ config.WebhookConfig, body []byte) error {
		sent <- string(body)
		return nil
	}

	s.submit(config.WebhookConfig{URL: "http://a"}, []byte("late"))

	select {
	case got := <-sent:
		if got != "late" {
			t.Errorf("sent %q, want %q", got, "late")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the late job was not sent")
	}
}
