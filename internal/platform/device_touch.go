package platform

import "net/http"

func (d *DeviceIntegration) deviceTouch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action     string `json:"action"`
		X          int    `json:"x"`
		Y          int    `json:"y"`
		X2         int    `json:"x2"`
		Y2         int    `json:"y2"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		DurationMS int    `json:"duration_ms"`
	}
	if !jsonBody(w, r, &body) {
		return
	}
	if body.Action != "tap" && body.Action != "swipe" && body.Action != "long_press" {
		respond(w, 400, nil, bad("不支持的触控操作"))
		return
	}
	serial := r.PathValue("serial")
	if stream := d.activeStream(serial); stream != nil && stream.Control != nil {
		err := stream.Touch(body.Action, body.X, body.Y, body.X2, body.Y2, body.Width, body.Height, body.DurationMS)
		deviceRespond(w, 200, map[string]any{"ok": err == nil, "via": "scrcpy"}, err)
		return
	}
	// Screenshot fallback or an older stream: keep gestures working through ADB.
	if err := d.manager.Input(r.Context(), serial, body.Action, body.X, body.Y, body.X2, body.Y2, body.DurationMS, ""); err != nil {
		deviceRespond(w, 200, nil, err)
		return
	}
	respond(w, 200, map[string]any{"ok": true, "via": "adb"}, nil)
}
