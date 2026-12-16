package main

import (
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

func normalizeTNCommand(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.NewReplacer(
		"à", "a", "á", "a", "ạ", "a", "ả", "a", "ã", "a", "â", "a", "ầ", "a", "ấ", "a", "ậ", "a", "ẩ", "a", "ẫ", "a", "ă", "a", "ằ", "a", "ắ", "a", "ặ", "a", "ẳ", "a", "ẵ", "a",
		"è", "e", "é", "e", "ẹ", "e", "ẻ", "e", "ẽ", "e", "ê", "e", "ề", "e", "ế", "e", "ệ", "e", "ể", "e", "ễ", "e",
		"ì", "i", "í", "i", "ị", "i", "ỉ", "i", "ĩ", "i",
		"ò", "o", "ó", "o", "ọ", "o", "ỏ", "o", "õ", "o", "ô", "o", "ồ", "o", "ố", "o", "ộ", "o", "ổ", "o", "ỗ", "o", "ơ", "o", "ờ", "o", "ớ", "o", "ợ", "o", "ở", "o", "ỡ", "o",
		"ù", "u", "ú", "u", "ụ", "u", "ủ", "u", "ũ", "u", "ư", "u", "ừ", "u", "ứ", "u", "ự", "u", "ử", "u", "ữ", "u",
		"ỳ", "y", "ý", "y", "ỵ", "y", "ỷ", "y", "ỹ", "y", "đ", "d",
	).Replace(value)
}

func firstTNCommandRemainder(text string, prefixes ...string) string {
	words := strings.Fields(text)
	for _, prefix := range prefixes {
		prefixWords := strings.Fields(prefix)
		if len(words) <= len(prefixWords) {
			continue
		}
		matches := true
		for index, word := range prefixWords {
			if normalizeTNCommand(words[index]) != normalizeTNCommand(word) {
				matches = false
				break
			}
		}
		if matches {
			// Match normalized words, then retain complete input words. Accents
			// change UTF-8 byte lengths; slicing by the template length corrupts
			// destinations and can panic on short unaccented commands.
			return strings.Join(words[len(prefixWords):], " ")
		}
	}
	return ""
}

func tnSpeechReply(text string, directive Object) Object {
	directives := []Object{}
	if directive != nil {
		directives = append(directives, directive)
	}
	if strings.TrimSpace(text) != "" {
		directives = append(directives, Object{"type": "SpeechSynthesizer", "payload": Object{"utter_text": text}})
	}
	return Object{"source": "tn_command_router", "utterance": text, "directives": directives, "provider_latency_ms": 0}
}

func isTNTimeQuery(text string) bool {
	trimmed := strings.TrimSpace(text)
	for len(trimmed) > 0 {
		last, size := utf8.DecodeLastRuneInString(trimmed)
		if !strings.ContainsRune("?!.,…", last) {
			break
		}
		trimmed = strings.TrimSpace(trimmed[:len(trimmed)-size])
	}
	collapsed := strings.Join(strings.Fields(trimmed), " ")
	if strings.Contains(collapsed, "bảy giờ") {
		return false
	}
	switch strings.Join(strings.Fields(normalizeTNCommand(collapsed)), " ") {
	case "may gio", "may gio roi", "bay gio may gio", "bay gio la may gio", "bay gio la may gio roi", "bay gio may gio roi", "bay gio may gio vay", "bay gio la may gio vay", "hien tai la may gio", "hien tai may gio", "cho toi biet bay gio la may gio", "cho toi biet bay gio may gio", "may gio vay", "cho toi biet may gio", "may gio hien tai":
		return true
	default:
		return false
	}
}

func spokenTNTime(clock time.Time) string {
	hour := clock.Hour()
	period := "đêm"
	switch {
	case hour >= 5 && hour < 11:
		period = "sáng"
	case hour >= 11 && hour < 13:
		period = "trưa"
	case hour >= 13 && hour < 18:
		period = "chiều"
	case hour >= 18 && hour < 22:
		period = "tối"
	}
	displayHour := (hour+11)%12 + 1
	answer := fmt.Sprintf("Bây giờ là %d giờ", displayHour)
	if clock.Minute() > 0 {
		answer += fmt.Sprintf(" %d phút", clock.Minute())
	}
	return answer + " " + period
}

func (s *Server) tnCommandAssistant(input Object) (Object, error) {
	text := str(input, "text")
	if len([]rune(strings.TrimSpace(text))) == 0 || len([]rune(text)) > 1000 {
		return nil, problem(400, "INVALID_COMMAND", "Command text must contain 1..1000 characters")
	}
	normalized := normalizeTNCommand(text)
	if answer, ok := tnCalculatorAnswer(text); ok {
		return tnSpeechReply(answer, nil), nil
	}
	if isTNTimeQuery(text) {
		clock, err := basicAlertClock(input, time.Now())
		if err != nil {
			return nil, err
		}
		return tnSpeechReply(spokenTNTime(clock), nil), nil
	}
	if strings.Contains(normalized, "hom nay ngay may") || strings.Contains(normalized, "hom nay la ngay may") {
		clock, err := basicAlertClock(input, time.Now())
		if err != nil {
			return nil, err
		}
		return tnSpeechReply("Hôm nay là ngày "+clock.Format("02 tháng 01 năm 2006"), nil), nil
	}
	if query := firstTNCommandRemainder(text, "chỉ đường đến", "chỉ đường tới", "dẫn đường đến", "dẫn đường tới", "tìm đường đến", "tìm đường tới", "đưa tôi đến", "đưa tôi tới", "đi đến"); query != "" {
		if len([]rune(query)) > 180 {
			return nil, problem(400, "INVALID_DESTINATION", "Destination name is too long")
		}
		mapsURL := "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(query)
		return tnSpeechReply("Đang mở bản đồ tới "+query, Object{"type": "MapDirection", "payload": Object{"url": mapsURL, "query": query}}), nil
	}
	if query := firstTNCommandRemainder(text, "mở"); query != "" {
		packages := map[string]string{
			"ban do": "com.google.android.apps.maps", "google maps": "com.google.android.apps.maps", "maps": "com.google.android.apps.maps",
			"youtube": "com.google.android.youtube", "spotify": "com.spotify.music", "chrome": "com.android.chrome", "trinh duyet chrome": "com.android.chrome",
			"vtv go": "vn.vtv.vtvgo", "ung dung vtv go": "vn.vtv.vtvgo", "mytv": "mytvnet.mobileb2c", "ung dung mytv": "mytvnet.mobileb2c",
		}
		if packageName := packages[normalizeTNCommand(query)]; packageName != "" {
			return tnSpeechReply("Đang mở "+query, Object{"type": "OpenApp", "payload": Object{"package_name": packageName}}), nil
		}
	}
	// Nearby POI searches open the map application with the search query,
	// mirroring the original navigation guidance chips.
	if strings.Contains(normalized, "tram xang") && strings.Contains(normalized, "gan") || strings.HasPrefix(normalized, "tim tram xang") {
		return tnSpeechReply("Đang tìm trạm xăng gần đây trên bản đồ.", Object{"type": "MapDirection", "payload": Object{"url": "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape("trạm xăng gần đây"), "query": "trạm xăng gần đây"}}), nil
	}
	// Radio/channel, video and TV requests hand playback to the app the account
	// selected in Settings, mirroring the PlayMusicApp contract. A bare radio
	// request opens the radio app without a station query.
	if query := firstTNCommandRemainder(text, "mở kênh", "phát kênh", "bật kênh", "phát radio", "mở radio", "bật radio"); (query != "" || strings.HasPrefix(normalized, "mo radio") || strings.HasPrefix(normalized, "phat radio") || strings.HasPrefix(normalized, "bat radio")) && (strings.HasPrefix(normalized, "mo kenh") || strings.HasPrefix(normalized, "phat kenh") || strings.HasPrefix(normalized, "bat kenh") || strings.HasPrefix(normalized, "phat radio") || strings.HasPrefix(normalized, "mo radio") || strings.HasPrefix(normalized, "bat radio")) {
		if len([]rune(query)) > 180 {
			return nil, problem(400, "INVALID_QUERY", "Radio request is too long")
		}
		if query == "" {
			return tnSpeechReply("Đang mở radio qua ứng dụng radio trên thiết bị.", Object{"type": "PlayRadioApp", "payload": Object{"query": ""}}), nil
		}
		return tnSpeechReply("Đang mở kênh "+query+" qua ứng dụng radio trên thiết bị.", Object{"type": "PlayRadioApp", "payload": Object{"query": query}}), nil
	}
	if strings.HasPrefix(normalized, "mo video") || strings.HasPrefix(normalized, "xem video") || strings.HasPrefix(normalized, "phat video") || strings.HasPrefix(normalized, "mo tv") || strings.HasPrefix(normalized, "xem tv") || strings.HasPrefix(normalized, "mo truyen hinh") || strings.HasPrefix(normalized, "xem truyen hinh") {
		query := firstTNCommandRemainder(text, "mở video", "xem video", "phát video", "mở tv", "xem tv", "mở truyền hình", "xem truyền hình")
		directiveType, speech := "PlayVideoApp", "Đang mở video qua ứng dụng video trên thiết bị."
		tvWord := false
		for _, word := range strings.Fields(normalized) {
			if word == "tv" || strings.Contains(word, "truyen hinh") {
				tvWord = true
				break
			}
		}
		if tvWord || strings.Contains(normalized, "truyen hinh") {
			directiveType = "PlayTVApp"
			speech = "Đang mở truyền hình qua ứng dụng TV trên thiết bị."
			if query != "" {
				speech = "Đang mở kênh " + query + " qua ứng dụng TV trên thiết bị."
			}
		} else if query != "" {
			speech = "Đang mở video " + query + " qua ứng dụng video trên thiết bị."
		}
		if len([]rune(query)) > 180 {
			return nil, problem(400, "INVALID_QUERY", "Video request is too long")
		}
		return tnSpeechReply(speech, Object{"type": directiveType, "payload": Object{"query": query}}), nil
	}
	if query := firstTNCommandRemainder(text, "phát nhạc", "mở nhạc", "phát bài", "mở bài", "bật nhạc", "phát", "mở"); query != "" && (strings.HasPrefix(normalized, "phat nhac") || strings.HasPrefix(normalized, "mo nhac") || strings.HasPrefix(normalized, "phat bai") || strings.HasPrefix(normalized, "mo bai") || strings.HasPrefix(normalized, "bat nhac")) {
		if len([]rune(query)) > 180 {
			return nil, problem(400, "INVALID_QUERY", "Music request is too long")
		}
		speech := "Đang chuyển lệnh phát nhạc tới ứng dụng media trên thiết bị."
		if strings.HasPrefix(normalized, "phat bai") || strings.HasPrefix(normalized, "phat nhac") {
			// Dispatch only: the media app owns playback, so TN asks it for the
			// song instead of claiming it is already playing.
			speech = "Đang gửi yêu cầu phát " + query + " tới ứng dụng nhạc trên thiết bị."
		}
		return tnSpeechReply(speech, Object{"type": "PlayMusicApp", "payload": Object{"query": query}}), nil
	}
	unknown := tnSpeechReply("Lệnh này chưa có trong TN Assistant.", nil)
	// Commands-only clients still receive the spoken fallback. QA/tools must
	// recognize it as unhandled rather than suppressing their configured AI.
	unknown["source"] = "tn_command_router_fallback"
	return unknown, nil
}

// Wake clients speak one acknowledgement before handing a single action to the device.
func addWakeActionSpeech(out Object) {
	if out["confirmation_required"] == true {
		return
	}
	var action Object
	for _, directive := range objectDirectives(out) {
		if str(directive, "type") == "SpeechSynthesizer" {
			continue
		}
		if action != nil {
			return
		}
		action = directive
	}
	if action == nil {
		return
	}
	phrase := wakeActionPhrase(action)
	if phrase == "" {
		return
	}
	speech := "Vâng, tôi sẽ " + phrase + " ngay."
	out["utterance"] = speech
	out["directives"] = []Object{{"type": "SpeechSynthesizer", "payload": Object{"utter_text": speech}}, action}
}

func wakeActionPhrase(action Object) string {
	payload, _ := action["payload"].(map[string]any)
	switch str(action, "type") {
	case "OpenApp":
		app := map[string]string{"com.google.android.apps.maps": "bản đồ", "com.google.android.youtube": "YouTube", "com.spotify.music": "Spotify", "com.android.chrome": "Chrome"}[str(payload, "package_name")]
		if app == "" {
			app = "ứng dụng"
		}
		return "mở " + app + " cho bạn"
	case "MapDirection":
		if target := str(payload, "query"); target != "" {
			return "mở bản đồ đến " + target
		}
		return "mở bản đồ cho bạn"
	case "PlayerVolume":
		switch str(payload, "command") {
		case "increase_volume":
			return "tăng âm lượng"
		case "decrease_volume":
			return "giảm âm lượng"
		case "adjust_volume":
			return fmt.Sprintf("đặt âm lượng ở mức %d phần trăm", integer(payload, "adjust_percentage", 0))
		}
	case "PlayerMP3":
		return map[string]string{"music_control_next": "chuyển sang bài tiếp theo", "music_control_prev": "quay lại bài trước", "music_control_resume": "phát tiếp nhạc", "music_control_replay": "phát lại bài này", "music_control_stop": "tạm dừng nhạc"}[str(payload, "command")]
	case "YouTube":
		if query := str(payload, "query"); query != "" {
			return "tìm " + query + " trên YouTube"
		}
		return "mở YouTube cho bạn"
	case "PlayMusicApp":
		return "mở nhạc cho bạn"
	case "PlayRadioApp":
		return "mở radio cho bạn"
	case "PlayTVApp":
		return "mở truyền hình cho bạn"
	case "PlayVideoApp":
		return "mở video cho bạn"
	case "PhoneCall":
		if contact := str(payload, "contact_name"); contact != "" {
			return "mở trình gọi cho " + contact
		}
		return "mở trình gọi số " + str(payload, "phone_number")
	case "Alerts":
		return map[string]string{"ShowAlarms": "mở danh sách báo thức", "DismissAlarm": "mở đồng hồ để bạn tắt báo thức", "Timer": "mở hẹn giờ", "Alarm": "mở báo thức", "Reminder": "mở nhắc việc"}[str(payload, "type")]
	}
	return ""
}
