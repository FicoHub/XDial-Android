package libbox

import (
	"net/url"
	"os"
	"path"
	"path/filepath"

	"github.com/kafeifei/xdial/core/config"
)

// bundledRuleSetDir holds rule-set files shipped inside the Android APK, named after the last
// path segment of the URL they stand in for (e.g. geosite-cn.srs).
const bundledRuleSetDir = "bundled-rule-sets"

// seedBundledNERuleSets gives a cold rule-set cache a validated starting copy from the APK.
//
// On Android the app process sits outside its own VPN, so a cold cache would make the first
// connection download every remote rule set directly, before the tunnel exists. Where those
// hosts are unreachable without the VPN, the whole connection would fail. A bundled copy is used
// only when the cache has no valid file for that exact rule; it is validated the same way as a
// download, and an existing cache (downloaded or seeded earlier) is never replaced.
func seedBundledNERuleSets(profileJSON, basePath string) error {
	if basePath == "" || !filepath.IsAbs(basePath) {
		return nil
	}
	profile, err := config.ParseRuntimeProfile([]byte(profileJSON))
	if err != nil {
		return err
	}
	scenario := profile.ActiveScenario()
	if scenario == nil {
		return nil
	}
	ruleDir := filepath.Join(basePath, "xdial-rule-sets")
	seen := make(map[string]bool)
	for _, binding := range scenario.Bindings {
		rule := profile.FindRuleSet(binding.RuleSetID)
		if rule == nil || !rule.Enabled || rule.Type != config.RuleSetTypeURL || seen[rule.ID] {
			continue
		}
		seen[rule.ID] = true
		format := neRuleSetFormat(rule)
		if format == "text" {
			continue // text lists are converted on download; only ready-made files are bundled
		}
		localPath := neRuleSetCachePath(ruleDir, "profile", rule.ID, rule.URL, format, format)
		if _, _, _, err := readValidatedNERuleSet(localPath, format, maxNERuleSetBytes); err == nil {
			continue
		}
		parsed, err := url.Parse(rule.URL)
		if err != nil {
			continue
		}
		name := path.Base(parsed.Path)
		if name == "" || name == "." || name == "/" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(basePath, bundledRuleSetDir, name))
		if err != nil {
			continue
		}
		if _, err := validateNERuleSet(content, format, maxNERuleSetBytes); err != nil {
			continue
		}
		if err := writeNERuleSetCache(localPath, content); err != nil {
			return err
		}
	}
	return nil
}
