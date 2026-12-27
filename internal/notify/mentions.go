package notify

import "strings"

// zwsp breaks a mention without changing how the text reads.
const zwsp = "\u200b"

var (
	// Slack: angle brackets are its control syntax (<!channel>, <@U123>,
	// <url|text>); Slack's own escaping rule turns them into plain text.
	slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	// Discord pings @everyone, @here and <@id>/<@&role>; Mattermost and
	// Rocket.Chat ping @channel, @all and @here.
	atMentions = strings.NewReplacer(
		"@everyone", "@"+zwsp+"everyone", "@here", "@"+zwsp+"here",
		"@channel", "@"+zwsp+"channel", "@all", "@"+zwsp+"all",
		"<@", "<"+zwsp+"@",
	)
	// Google Chat mentions with <users/all> and <users/ID>, Zulip with @**all** and @*group*.
	chatMentions  = strings.NewReplacer("<users/", "<"+zwsp+"users/")
	zulipMentions = strings.NewReplacer("@*", "@"+zwsp+"*", "@_*", "@"+zwsp+"_*")
)

// defuseMentions makes chore names and other user text unable to ping a whole
// chat channel or a person (OF-6). Other services get the text unchanged.
func defuseMentions(rawURL string, m Message) Message {
	scheme, _, _ := strings.Cut(rawURL, "://") // not url.Parse: some service URLs are not valid URLs
	switch strings.ToLower(scheme) {
	case KindSlack:
		return Message{Title: slackEscape.Replace(m.Title), Body: slackEscape.Replace(m.Body)}
	case KindDiscord, KindMattermost, KindRocketChat:
		return Message{Title: atMentions.Replace(m.Title), Body: atMentions.Replace(m.Body)}
	case KindGoogleChat, "hangouts":
		return Message{Title: chatMentions.Replace(m.Title), Body: chatMentions.Replace(m.Body)}
	case KindZulip:
		return Message{Title: zulipMentions.Replace(m.Title), Body: zulipMentions.Replace(m.Body)}
	}
	return m
}
