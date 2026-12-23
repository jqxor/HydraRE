package platform

import (
	"io"
	"net/http"

	"hydrare/internal/device"
)

// screenVideo exposes Android screenrecord's H.264 Annex-B stream. The browser
// decodes it with WebCodecs; this keeps the transport on the existing loopback
// API and its desktop token instead of opening a second unauthenticated port.
func (d *DeviceIntegration) screenVideo(w http.ResponseWriter, r *http.Request) {
	serial := r.PathValue("serial")
	stream, err := d.manager.StreamScreen(r.Context(), serial)
	if err != nil {
		deviceRespond(w, 502, nil, err)
		return
	}
	d.streamMu.Lock()
	if d.streams == nil {
		d.streams = map[string]*device.ScreenStream{}
	}
	previous := d.streams[serial]
	d.streams[serial] = stream
	d.streamMu.Unlock()
	if previous != nil {
		previous.Close()
	}
	defer func() {
		stream.Close()
		d.streamMu.Lock()
		if d.streams[serial] == stream {
			delete(d.streams, serial)
		}
		d.streamMu.Unlock()
	}()
	go func() {
		<-r.Context().Done()
		stream.Close()
	}()
	w.Header().Set("Content-Type", "video/h264")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	buffer := make([]byte, 64<<10)
	for {
		n, readErr := stream.Reader.Read(buffer)
		if n > 0 {
			if _, writeErr := w.Write(buffer[:n]); writeErr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				return
			}
			return
		}
	}
}
