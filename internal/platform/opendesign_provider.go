package platform

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type openDesignProfile struct {
	RuntimeKey string `json:"runtimeKey"`
	APIURL     string `json:"apiUrl"`
	LinkURL    string `json:"linkUrl"`
}

// ImportOpenDesignProvider reads the local Vela/Open Design credential profile
// and stores its runtime key encrypted in HydraRe. The key never crosses the
// API boundary; only the normal provider metadata is returned.
func (s *Store) ImportOpenDesignProvider() (RuntimeItem, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return RuntimeItem{}, bad("无法定位用户目录")
	}
	raw, err := os.ReadFile(filepath.Join(home, ".amr", "config.json"))
	if err != nil {
		return RuntimeItem{}, bad("未找到 Open Design AMR 配置；请先在 Open Design 登录")
	}
	var config struct {
		Profiles map[string]openDesignProfile `json:"profiles"`
	}
	if err = json.Unmarshal(raw, &config); err != nil {
		return RuntimeItem{}, bad("Open Design AMR 配置无法解析")
	}
	profile, ok := config.Profiles["prod"]
	if !ok || strings.TrimSpace(profile.RuntimeKey) == "" {
		for _, candidate := range config.Profiles {
			if strings.TrimSpace(candidate.RuntimeKey) != "" {
				profile, ok = candidate, true
				break
			}
		}
	}
	if !ok || strings.TrimSpace(profile.RuntimeKey) == "" {
		return RuntimeItem{}, bad("Open Design AMR 配置里没有运行时凭证")
	}
	base, err := openDesignLinkBase(profile.LinkURL, profile.APIURL)
	if err != nil {
		return RuntimeItem{}, err
	}
	item, err := s.SaveRuntime("providers", RuntimeInput{
		RuntimeItem: RuntimeItem{
			ID:              "opendesign-amr",
			Name:            "OpenDesign AMR",
			Enabled:         true,
			BaseURL:         base,
			Model:           "deepseek-v4.1-flash",
			APIFormat:       "chat_completions",
			AuthMode:        "bearer",
			ContextWindow:   128000,
			MaxOutputTokens: 8192,
		},
		Token: strings.TrimSpace(profile.RuntimeKey),
	})
	if err != nil {
		return RuntimeItem{}, err
	}
	return item, nil
}

func openDesignLinkBase(link, api string) (string, error) {
	raw := strings.TrimSpace(link)
	if raw == "" {
		raw = strings.TrimSpace(api)
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" {
		return "", bad("Open Design AMR 接口地址无效")
	}
	parsed.RawQuery, parsed.Fragment = "", ""
	if !strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/v1") {
		parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1"
	}
	if parsed.Path == "/v1" && strings.Contains(parsed.Host, "amr-api.") {
		parsed.Host = strings.Replace(parsed.Host, "amr-api.", "amr-link.", 1)
	}
	return parsed.String(), nil
}
