package engine

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/webhook"
)

// webhook_queue_size bounds how many alerts wait for one slow webhook. Past
// it the newest alert for that webhook is dropped (and logged) rather than
// letting memory grow without limit behind a dead endpoint.
const webhook_queue_size = 32

// webhook_grace is how long Stop waits for queued webhook alerts to go out
// once the engine has stopped. The state file recorded them as sent when
// they were queued, so one dropped at a stop was lost for good (#193). A var
// so tests can shorten it.
var webhook_grace = 5 * time.Second

type webhook_job struct {
	cfg  config.WebhookConfig
	body []byte
}

// webhook_sender sends webhook bodies off the dispatch path. Each webhook
// (by URL) gets its own bounded queue and goroutine: a slow or dead endpoint
// then delays only its own later alerts, never reminders, desktop
// notifications or other webhooks, and alerts to one webhook still go out in
// the order they were queued. Send errors are logged by the sender.
//
// The sender has a lifetime of its own, apart from the engine's run: when
// the engine stops, flush gives the queues time to finish instead of
// cancelling a send in flight (#193).
type webhook_sender struct {
	ctx   context.Context
	abort context.CancelFunc
	send  func(context.Context, config.WebhookConfig, []byte) error

	// drains counts the queue goroutines, so Stop can wait for them
	// separately from the engine's own goroutines.
	drains sync.WaitGroup

	mu        sync.Mutex
	queues    map[string]chan webhook_job
	stop      chan struct{} // closed by flush: nothing more will be queued
	stop_once sync.Once
	stopped   bool
}

// new_webhook_sender returns a sender whose sends end when ctx is done.
func new_webhook_sender(ctx context.Context) *webhook_sender {
	ctx, abort := context.WithCancel(ctx)
	return &webhook_sender{
		ctx:    ctx,
		abort:  abort,
		send:   webhook.Send,
		queues: map[string]chan webhook_job{},
		stop:   make(chan struct{}),
	}
}

// submit queues body for cfg and returns at once. While the engine runs it
// is called from a goroutine the engine's wait group counts, so a new queue
// goroutine is registered before Stop can flush.
func (s *webhook_sender) submit(cfg config.WebhookConfig, body []byte) {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		// Queued after the engine stopped, by a dispatch from outside its
		// loop: no goroutine drains the queue now, so send it from here.
		ctx, cancel := context.WithTimeout(s.ctx, webhook_grace)
		defer cancel()
		if err := s.send(ctx, cfg, body); err != nil {
			log.Printf("send webhook: %v", err)
		}
		return
	}
	q, ok := s.queues[cfg.URL]
	if !ok {
		q = make(chan webhook_job, webhook_queue_size)
		s.queues[cfg.URL] = q
		s.drains.Add(1)
		go s.drain(q)
	}
	s.mu.Unlock()

	select {
	case q <- webhook_job{cfg, body}:
	default:
		// The URL may hold a token, so it is not logged.
		log.Printf("webhook queue full (%d waiting): dropping an alert for a webhook that is not answering", webhook_queue_size)
	}
}

func (s *webhook_sender) drain(q chan webhook_job) {
	defer s.drains.Done()
	for {
		j, ok := s.next(q)
		if !ok {
			return
		}
		if err := s.send(s.ctx, j.cfg, j.body); err != nil {
			log.Printf("send webhook: %v", err)
		}
	}
}

// next takes the next job for q. It waits until one arrives, the sender is
// aborted, or, once nothing more will be queued, the queue is empty.
func (s *webhook_sender) next(q chan webhook_job) (webhook_job, bool) {
	select {
	case j := <-q:
		return j, true
	case <-s.ctx.Done():
		return webhook_job{}, false
	default:
	}
	select {
	case j := <-q:
		return j, true
	case <-s.ctx.Done():
		return webhook_job{}, false
	case <-s.stop:
		select {
		case j := <-q:
			return j, true
		default:
			return webhook_job{}, false
		}
	}
}

// flush ends the sender. Nothing more is queued, and the queues get up to
// grace to finish what they hold; a send still going on then is aborted.
// The engine's run has already stopped by the time this is called, so the
// sends run on the sender's own context (#193).
func (s *webhook_sender) flush(grace time.Duration) {
	s.mu.Lock()
	s.stopped = true
	s.stop_once.Do(func() { close(s.stop) })
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		s.drains.Wait()
		close(done)
	}()
	if grace <= 0 {
		s.abort()
		<-done
		return
	}
	select {
	case <-done:
	case <-time.After(grace):
		log.Printf("webhook: stopped waiting for queued alerts after %v", grace)
		s.abort()
	}
}

// send_webhook delivers body to wh: queued in the background while the engine
// runs, sent inline when it is not running (a direct tick, as in tests).
func (e *Engine) send_webhook(ctx context.Context, wh config.WebhookConfig, body []byte) {
	if s := e.webhooks.Load(); s != nil {
		s.submit(wh, body)
		return
	}
	if err := webhook.Send(ctx, wh, body); err != nil {
		log.Printf("send webhook: %v", err)
	}
}
