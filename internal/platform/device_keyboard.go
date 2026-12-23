package platform

import (
	"net/http"
	"strings"

	"hydrare/internal/device"
)

func (d *DeviceIntegration) activeStream(serial string) *device.ScreenStream {
	d.streamMu.Lock()
	defer d.streamMu.Unlock()
	return d.streams[serial]
}

// deviceText sends keyboard text through the live scrcpy control channel. This
// keeps Chinese/emoji paste working; ADB input text is only an ASCII fallback.
func (d *DeviceIntegration) deviceText(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text  string `json:"text"`
		Paste bool   `json:"paste"`
	}
	if !jsonBody(w, r, &body) {
		return
	}
	if len([]byte(body.Text)) > 65536 {
		respond(w, 400, nil, bad("文本最多 64 KiB"))
		return
	}
	serial := r.PathValue("serial")
	if stream := d.activeStream(serial); stream != nil && stream.Control != nil {
		var err error
		if body.Paste || !asciiText(body.Text) {
			err = stream.SetClipboard(body.Text, true)
		} else {
			err = stream.SendText(body.Text)
		}
		deviceRespond(w, 200, map[string]any{"ok": err == nil, "via": "scrcpy"}, err)
		return
	}
	if body.Paste || !asciiText(body.Text) {
		respond(w, 409, nil, bad("实时画面的键盘通道尚未连接，暂不能粘贴此文本"))
		return
	}
	if err := d.manager.Input(r.Context(), serial, "text", 0, 0, 0, 0, 0, body.Text); err != nil {
		deviceRespond(w, 200, nil, err)
		return
	}
	respond(w, 200, map[string]any{"ok": true, "via": "adb"}, nil)
}

func asciiText(value string) bool {
	for _, r := range value {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}
	return !strings.ContainsRune(value, '\n')
}
