package notify

import "strings"

func normalizeNotification(title, body string) (string, string) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" {
		title = "Copperlit"
	}
	return title, body
}

func Send(title, body string) {
	title, body = normalizeNotification(title, body)
	sendPlatform(title, body)
}

func PlaySound(kind SoundKind) bool {
	return playSoundPlatform(kind)
}

func PlayAlertSound() {
	_ = PlaySound(SoundOvertime)
}
