package libbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func seedTestProfile(t *testing.T) (*config.Profile, string) {
	t.Helper()
	profile := &config.Profile{
		Lines: []config.Line{{ID: "direct", Type: config.LineTypeDirect, Enabled: true}},
		RuleSets: []config.RuleSet{{
			ID: "cn", Type: config.RuleSetTypeURL, Enabled: true,
			URL: "https://rules.example.com/lists/cn.json", Format: "json",
		}},
		Scenarios: []config.Scenario{{
			ID: "scenario", Bindings: []config.RuleBinding{{RuleSetID: "cn", LineID: "direct"}},
			DefaultLineID: "direct",
		}},
		ActiveScenarioID: "scenario",
	}
	data, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	return profile, string(data)
}

func writeBundled(t *testing.T, base, name, content string) {
	t.Helper()
	dir := filepath.Join(base, bundledRuleSetDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func failFetch(t *testing.T) neRuleSetFetcher {
	return func(string, int64) ([]byte, error) {
		t.Fatal("cold start must not download a rule set that is bundled")
		return nil, errors.New("unreachable")
	}
}

func TestSeedBundledNERuleSetsLetsColdStartSkipDownload(t *testing.T) {
	base := t.TempDir()
	profile, data := seedTestProfile(t)
	writeBundled(t, base, "cn.json", `{"version":1,"rules":[{"domain_suffix":["example.cn"]}]}`)

	if err := seedBundledNERuleSets(data, base); err != nil {
		t.Fatal(err)
	}
	if err := materializeNERuleSets(profile, base, failFetch(t)); err != nil {
		t.Fatal(err)
	}
}

func TestSeedBundledNERuleSetsKeepsExistingCache(t *testing.T) {
	base := t.TempDir()
	profile, data := seedTestProfile(t)
	cached := []byte(`{"version":1,"rules":[{"domain_suffix":["downloaded.cn"]}]}`)
	rule := profile.RuleSets[0]
	localPath := neRuleSetCachePath(
		filepath.Join(base, "xdial-rule-sets"), "profile", rule.ID, rule.URL, "source", "source")
	if err := writeNERuleSetCache(localPath, cached); err != nil {
		t.Fatal(err)
	}
	writeBundled(t, base, "cn.json", `{"version":1,"rules":[{"domain_suffix":["bundled.cn"]}]}`)

	if err := seedBundledNERuleSets(data, base); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(cached) {
		t.Fatalf("bundled copy replaced a valid cache: %s", got)
	}
}

func TestSeedBundledNERuleSetsRejectsInvalidBundle(t *testing.T) {
	base := t.TempDir()
	profile, data := seedTestProfile(t)
	writeBundled(t, base, "cn.json", `not a rule set`)

	if err := seedBundledNERuleSets(data, base); err != nil {
		t.Fatal(err)
	}
	fetched := false
	err := materializeNERuleSets(profile, base, func(string, int64) ([]byte, error) {
		fetched = true
		return []byte(`{"version":1,"rules":[]}`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !fetched {
		t.Fatal("an invalid bundled copy must not be used; the rule set has to be downloaded")
	}
}
