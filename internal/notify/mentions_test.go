package notify

import (
	"strings"
	"testing"
)

func TestDefuseMentions(t *testing.T) {
	m := Message{Title: "<!channel> Dishes", Body: "@everyone <@123> <!here> & @channel are due.\n\nhttps://x.example/done/abc"}
	s := defuseMentions("slack://hook:T0/B0/x", m)
	if strings.Contains(s.Title+s.Body, "<!") || !strings.Contains(s.Body, "&lt;!here&gt; &amp;") || !strings.Contains(s.Body, "https://x.example/done/abc") {
		t.Fatalf("slack: %+v", s)
	}
	for _, u := range []string{"discord://token@channel", "mattermost://host/token", "rocketchat://host/token/channel"} {
		d := defuseMentions(u, m)
		for _, ping := range []string{"@everyone", "@channel", "<@123"} {
			if strings.Contains(d.Body, ping) {
				t.Fatalf("%s still pings %q: %q", u, ping, d.Body)
			}
		}
	}
	for u, ping := range map[string]string{"googlechat://chat.googleapis.com/v1/x": "<users/all>", "zulip://bot:key@host/": "@**all**"} {
		if d := defuseMentions(u, Message{Title: ping, Body: ping}); strings.Contains(d.Title+d.Body, ping) {
			t.Errorf("%s still pings: %+v", u, d)
		}
	}
	if got := defuseMentions("ntfy://ntfy.sh/topic", m); got != m {
		t.Fatalf("ntfy changed: %+v", got)
	}
}
