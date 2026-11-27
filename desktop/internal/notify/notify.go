package notify

import "strings"

func normalizeNotification(title, body string) (string, string) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" {
		title = "Upsolve Tracker"
	}
	return title, body
}

func Send(title, body string) {
	title, body = normalizeNotification(title, body)
	sendPlatform(title, body)
}

func PlayAlertSound() {
	playAlertSoundPlatform()
}
