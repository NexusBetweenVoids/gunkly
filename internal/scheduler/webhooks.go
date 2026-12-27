package scheduler

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/store"
	"github.com/NexusBetweenVoids/gunkly/internal/webhook"
)

const (
	webhookSlots   = 16 // sent at the same time
	webhookPerHook = 2  // of them to one webhook: a slow server leaves room for the others
)

// WebhookSender sends one signed webhook delivery (webhook.Sender).
type WebhookSender interface {
	Send(ctx context.Context, rawURL, secret string, d webhook.Delivery) (res store.WebhookResult, retry bool)
}

// sendWebhooks claims and sends due webhook deliveries. While the admin
// setting is off nothing is sent; pending deliveries are dropped once when it
// turns (or is found) off, so stale events are not replayed later.
func (w *Worker) sendWebhooks(ctx context.Context) {
	st := w.cfg.Store
	if w.cfg.Webhooks == nil {
		return
	}
	set, err := st.InstanceSettings(ctx)
	if err != nil {
		w.log.Error("scheduler: webhook settings", "err", err)
		return
	}
	was := w.webhooksOn
	w.webhooksOn = &set.WebhooksEnabled
	if !set.WebhooksEnabled {
		if was == nil || *was {
			if err := st.DropPendingWebhookDeliveries(ctx); err != nil {
				w.log.Error("scheduler: drop webhook deliveries", "err", err)
			}
		}
		return
	}
	sendCtx := context.WithoutCancel(ctx)
	busy := map[string]int{} // sends under way per webhook
	n := 0
	done := make(chan string, webhookSlots)
	finished := func(hook string) {
		n--
		if busy[hook]--; busy[hook] == 0 {
			delete(busy, hook)
		}
	}
	defer func() {
		for n > 0 {
			finished(<-done)
		}
	}()
	for ctx.Err() == nil {
		// Each send that ends makes room for the next one: no webhook waits for another.
		ds, err := st.ClaimWebhookDeliveries(ctx, w.cfg.Now(), claimLease, webhookSlots-n, webhookPerHook, slices.Collect(maps.Keys(busy))...)
		if err != nil {
			if ctx.Err() == nil {
				w.log.Error("scheduler: claim webhook deliveries", "err", err)
			}
			return
		}
		for _, d := range ds {
			n++
			busy[d.WebhookID]++
			go func() {
				defer func() { done <- d.WebhookID }()
				w.deliverWebhook(sendCtx, d)
			}()
		}
		if n == 0 {
			return
		}
		for wait := true; wait; wait = n == webhookSlots {
			select {
			case hook := <-done:
				finished(hook)
			case <-time.After(w.cfg.Tick): // something new may be due meanwhile
			}
		}
	}
}

func (w *Worker) deliverWebhook(ctx context.Context, d store.ClaimedWebhookDelivery) {
	log := w.log.With("webhook_delivery", d.ID, "webhook", d.WebhookID)
	finish := func(res store.WebhookResult, retry bool) {
		if !res.OK && retry && d.Attempts+1 < maxAttempts {
			res.RetryAt = w.cfg.Now().Add(Backoff(d.Attempts + 1))
		}
		off, err := w.cfg.Store.FinishWebhookDelivery(ctx, d.ID, res)
		if err != nil {
			log.Error("scheduler: record webhook delivery", "err", err)
			return
		}
		if off {
			log.Warn("scheduler: webhook switched off after repeated failures")
		}
		if w.cfg.OnDelivery != nil {
			w.cfg.OnDelivery("webhook", res.OK)
		}
	}
	rawURL, err := webhook.OpenURL(w.cfg.Keyring, d.WebhookID, d.URLCiphertext)
	if err != nil {
		log.Error("scheduler: cannot decrypt webhook URL", "err", err)
		finish(store.WebhookResult{Error: "cannot decrypt webhook"}, false)
		return
	}
	secret, err := webhook.OpenSecret(w.cfg.Keyring, d.WebhookID, d.SecretCiphertext)
	if err != nil {
		log.Error("scheduler: cannot decrypt webhook secret", "err", err)
		finish(store.WebhookResult{Error: "cannot decrypt webhook"}, false)
		return
	}
	sctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	res, retry := w.cfg.Webhooks.Send(sctx, rawURL, secret, webhook.Delivery{ID: d.ID, EventType: d.EventType, Body: []byte(d.Payload)})
	if !res.OK {
		log.Warn("scheduler: webhook failed", "attempt", d.Attempts+1, "http", res.HTTPStatus, "err", res.Error)
	}
	finish(res, retry)
}
