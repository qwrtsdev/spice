package media

import (
	"testing"
	"time"
)

const sample = `{"id":"abc","title":"Long\u001b[31m Stream","channel":"Someone","duration":100.2,"formats":[
 {"vcodec":"none","acodec":"none","height":27},
 {"vcodec":"none","acodec":"opus","filesize":1000},
 {"vcodec":"avc1","acodec":"none","width":640,"height":360,"filesize":5000},
 {"vcodec":"avc1","acodec":"none","width":1280,"height":720,"filesize":9000},
 {"vcodec":"av01","acodec":"none","width":1280,"height":720,"tbr":80}]}`

func TestParseVideo(t *testing.T) {
	v, err := ParseVideo([]byte(sample), "https://x.test/v")
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != "Long[31m Stream" || v.Duration != 100*time.Second || v.URL != "https://x.test/v" {
		t.Errorf("unexpected video: %+v", v)
	}
	want := []Quality{
		{Label: "720p", Bytes: 80*1000/8*100.2 + 1000},
		{Label: "360p", Height: 360, Bytes: 6000},
		{Label: "Audio only", Audio: true, Bytes: 1000},
	}
	if len(v.Qualities) != len(want) {
		t.Fatalf("got %+v", v.Qualities)
	}
	for i := range want {
		if v.Qualities[i] != want[i] {
			t.Errorf("quality %d = %+v; want %+v", i, v.Qualities[i], want[i])
		}
	}
	for text, i := range map[string]int{"best": 0, "": 0, "480": 1, "720p": 0, "4000": 0, "100": 1, "audio": 2} {
		if got := v.Pick(text); got != i {
			t.Errorf("Pick(%q) = %d; want %d", text, got, i)
		}
	}
}

func TestParsePlaylistAndUnknowns(t *testing.T) {
	v, err := ParseVideo([]byte(`{"entries":[null,{"id":"one","webpage_url":"https://x.test/one"}]}`), "https://x.test/list")
	if err != nil || v.ID != "one" || v.URL != "https://x.test/one" || v.Qualities[0].Label != "Best" {
		t.Errorf("got %+v, %v", v, err)
	}
	if _, err := ParseVideo([]byte(`{"entries":[]}`), ""); err == nil {
		t.Error("an empty playlist should fail")
	}
	up, _ := ParseVideo([]byte(`{"formats":[{"width":360,"height":640},{"width":1080,"height":1920}]}`), "")
	if up.Qualities[0].Label != "1080p" || up.Qualities[1].Height != 640 {
		t.Errorf("upright video: %+v", up.Qualities)
	}
}
