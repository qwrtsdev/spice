package media

import "strings"

var explanations = []struct{ match, say string }{
	{"not a bot", "The site thinks you're a bot. Wait a while, or try again with: -- --cookies-from-browser firefox"},
	{"sign in to confirm", "The site wants a login. Try again with: -- --cookies-from-browser firefox"},
	{"login required", "The site wants a login. Try again with: -- --cookies-from-browser firefox"},
	{"cookies-from-browser", "The site wants a login. Try again with: -- --cookies-from-browser firefox"},
	{"private video", "That video is private."},
	{"video unavailable", "That video is not available."},
	{"has already been recorded in the archive", "Your yt-dlp settings skip this video because it is in the download archive."},
	{"requested format is not available", "Formats are missing. Update yt-dlp and install deno."},
	{"only images are available", "Formats are missing. Update yt-dlp and install deno."},
	{"unsupported url", "yt-dlp can't download from that page."},
	{"is not a valid url", "That doesn't look like a link."},
	{"http error 404", "Nothing was found at that link."},
	{"http error 403", "The site refused the download. Updating yt-dlp often helps."},
	{"name or service not known", "Can't reach that site. Check the link and your connection."},
	{"nodename nor servname", "Can't reach that site. Check the link and your connection."},
	{"getaddrinfo failed", "Can't reach that site. Check the link and your connection."},
	{"failed to resolve", "Can't reach that site. Check the link and your connection."},
	{"connection refused", "Can't reach that site. Check the link and your connection."},
	{"timed out", "Can't reach that site. Check the link and your connection."},
	{"no space left", "The disk is full."},
	{"permission denied", "No permission to write in that folder."},
}

// Explain turns yt-dlp or ffmpeg output into one plain sentence.
func Explain(output string) string {
	lower := strings.ToLower(output)
	for _, e := range explanations {
		if strings.Contains(lower, e.match) {
			return e.say
		}
	}
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if _, msg, ok := strings.Cut(lines[i], "ERROR: "); ok {
			return Clean(msg)
		}
	}
	return "The download stopped with an error."
}
