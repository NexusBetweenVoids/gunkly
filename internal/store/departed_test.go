package store_test

import (
	"testing"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/ids"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// What a person set up for a household is paused for review when they leave,
// are removed or lose the role that lets them manage it (AS-01, AS-02).
func TestDepartedPausesChannelsWebhooksAndInvites(t *testing.T) {
	f := newMD(t) // the member m added the household channel
	reminded := func() bool {
		ts := must(f.s.ReminderTargets(f.ctx, f.hid, f.chore.ID))
		for _, x := range ts {
			if x.ChannelID == f.channelID {
				return true
			}
		}
		return false
	}
	chans := must(f.s.ListHouseholdChannels(f.ctx, f.owner, f.hid))
	if len(chans) != 1 || chans[0].AddedBy != "member" || chans[0].NeedsReview || !reminded() {
		t.Fatalf("before: %+v", chans)
	}
	link := f.link(t, "", f.channelID)

	// A second owner p with a webhook and an invite.
	p := mkUser(t, f.s, "partner")
	noErr(t, f.s.AddMember(f.ctx, f.owner, f.hid, p.UserID, store.RoleOwner))
	on := true
	noErr(t, f.s.UpdateInstanceSettings(f.ctx, store.SettingsUpdate{WebhooksEnabled: &on}))
	wh := must(f.s.CreateWebhook(f.ctx, p, f.hid, store.NewWebhook{ID: ids.New(), URLCiphertext: "u", URLHint: "example.com",
		SecretCiphertext: "s", Events: store.WebhookEvents, Max: 5}))
	inv := must(f.s.CreateInvite(f.ctx, p, f.hid, store.NewInvite{Role: store.RoleMember, TokenHash: "hash-p",
		ExpiresAt: f.now.Add(24 * time.Hour), MaxActive: 10, MaxPerDay: 10, MaxUses: 5}))
	ownInv := must(f.s.CreateInvite(f.ctx, f.owner, f.hid, store.NewInvite{Role: store.RoleMember, TokenHash: "hash-o",
		ExpiresAt: f.now.Add(24 * time.Hour), MaxActive: 10, MaxPerDay: 10, MaxUses: 5}))
	_ = ownInv

	// Demoting p to member: webhook off for review, invite revoked; channels stay.
	noErr(t, f.s.ChangeRole(f.ctx, f.owner, f.hid, p.UserID, store.RoleMember))
	w := must(f.s.Webhook(f.ctx, f.owner, f.hid, wh.ID))
	if w.Active || !w.NeedsReview || w.CreatedBy != "partner" {
		t.Fatalf("webhook after demotion: %+v", w)
	}
	newcomer := mkUser(t, f.s, "newcomer")
	if _, err := f.s.AcceptInvite(f.ctx, newcomer.UserID, "hash-p", store.JoinLimits{MaxMembers: 20, MaxHouseholds: 20}); err == nil {
		t.Fatal("a demoted owner's invite still works")
	}
	if _, err := f.s.AcceptInvite(f.ctx, newcomer.UserID, "hash-o", store.JoinLimits{MaxMembers: 20, MaxHouseholds: 20}); err != nil {
		t.Fatalf("the remaining owner's invite stopped working: %v", err)
	}
	_ = inv

	// Removing m: their channel is paused, sends nothing, and its mark-done links stop.
	noErr(t, f.s.RemoveMember(f.ctx, f.owner, f.hid, f.m.UserID))
	chans = must(f.s.ListHouseholdChannels(f.ctx, f.owner, f.hid))
	if !chans[0].NeedsReview || reminded() {
		t.Fatalf("channel after removal: %+v, reminded %v", chans[0], reminded())
	}
	if _, err := f.s.PeekMarkDone(f.ctx, link); err == nil {
		t.Fatal("mark-done link from a paused channel still works")
	}

	// An owner turns it back on and takes it over; a new link works.
	c := must(f.s.UpdateHouseholdChannel(f.ctx, f.owner, f.hid, f.channelID, store.ChannelUpdate{Resume: true}))
	if c.NeedsReview || c.AddedBy != "owner" || !reminded() {
		t.Fatalf("resumed: %+v", c)
	}
	if _, err := f.s.PeekMarkDone(f.ctx, f.link(t, "", f.channelID)); err != nil {
		t.Fatalf("new link: %v", err)
	}
	// The webhook likewise.
	w = must(f.s.UpdateWebhook(f.ctx, f.owner, f.hid, wh.ID, store.WebhookUpdate{Active: &on}))
	if !w.Active || w.NeedsReview || w.CreatedBy != "owner" {
		t.Fatalf("webhook back on: %+v", w)
	}

	// A guest loses channels too; leaving does the same as removal.
	ch2 := must(f.s.CreateHouseholdChannel(f.ctx, p, f.hid, store.NewChannel{ID: ids.New(), Service: "ntfy", Ciphertext: "v1:y", Max: 10}))
	noErr(t, f.s.ChangeRole(f.ctx, f.owner, f.hid, p.UserID, store.RoleGuest))
	for _, c := range must(f.s.ListHouseholdChannels(f.ctx, f.owner, f.hid)) {
		if c.ID == ch2.ID && !c.NeedsReview {
			t.Fatal("a guest's channel was not paused")
		}
	}
	ch3 := must(f.s.CreateHouseholdChannel(f.ctx, newcomer, f.hid, store.NewChannel{ID: ids.New(), Service: "ntfy", Ciphertext: "v1:z", Max: 10}))
	_ = must(f.s.LeaveHousehold(f.ctx, newcomer, f.hid, store.LeaveOptions{}))
	for _, c := range must(f.s.ListHouseholdChannels(f.ctx, f.owner, f.hid)) {
		if c.ID == ch3.ID && !c.NeedsReview {
			t.Fatal("channel of someone who left was not paused")
		}
	}
}
