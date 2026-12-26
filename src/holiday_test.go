package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackagedPlugin(t *testing.T) {
	source := os.Getenv("LAZYFM_TEST_DLL")
	if source == "" {
		t.Skip("requires a packaged DLL")
	}
	bytes, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	old := pluginSHA256
	defer func() { pluginSHA256 = old }()
	pluginSHA256 = fmt.Sprintf("%x", sha256.Sum256(bytes))
	_, target := pluginPaths(t.TempDir())
	if err := installPlugin(source, target, false); err != nil || !matchesFile(target, pluginSHA256) {
		t.Fatal("failed to install packaged DLL", err)
	}
	if installPlugin(source, target, false) == nil {
		t.Fatal("existing plugin overwritten")
	}
	if game := os.Getenv("LAZYFM_TEST_GAME"); game != "" {
		_, installed := pluginPaths(game)
		if version, hash := previousPlugin(installed); version != "" {
			previous, err := os.ReadFile(installed)
			if err != nil {
				t.Fatal(err)
			}
			_, fixture := pluginPaths(t.TempDir())
			if err := writeLocal(fixture, previous); err != nil {
				t.Fatal(err)
			}
			if err := installPlugin(source, fixture, false); err != nil || !matchesFile(fixture, pluginSHA256) || !matchesFile(fixture+"."+version+".bak", hash) {
				t.Fatal("upgrade or backup failed", err)
			}
		}
	}
	on := true
	config, _ := holidaySettings("", &on)
	if _, enabled := holidaySettings(config, nil); !enabled {
		t.Fatal("fresh configuration not enabled")
	}
}

func TestDevelopmentInstallReplacesUnverifiedPlugin(t *testing.T) {
	data := []byte("development plugin")
	old := pluginSHA256
	pluginSHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	defer func() { pluginSHA256 = old }()

	dir := t.TempDir()
	source := filepath.Join(dir, "source.dll")
	target := filepath.Join(dir, "plugins", "LazyFM27.dll")
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("previous development build"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := installPlugin(source, target, false); err == nil {
		t.Fatal("release install replaced an unverified plugin")
	}
	if err := installPlugin(source, target, true); err != nil || !matchesFile(target, pluginSHA256) {
		t.Fatal("development install did not replace the previous plugin", err)
	}
}

func TestGameSetupLocked(t *testing.T) {
	a := App{dataDir: filepath.Join(t.TempDir(), "scout")}
	state, err := a.Dashboard()
	if err != nil || state["ready"] == true || state["payloadAvailable"] == true {
		t.Fatal(state, err)
	}
	if _, err := a.SetCredit(true); err == nil {
		t.Fatal("credit unlocked without a DLL")
	}
	if _, err := a.Install(false); err == nil {
		t.Fatal("installation allowed without a game")
	}
	if path := os.Getenv("LAZYFM_TEST_GAME"); path != "" {
		a.pluginStatus(path, state)
		if state["dllStatus"] != "27.2.1 · DLL missing" && state["updateAvailable"] != true && state["ready"] != true {
			t.Fatal(state)
		}
	}
}

func TestHolidaySettings(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		input := strings.Join([]string{"[General]", "Enabled = true", "[Experimental]", "BlockHumanTeamControlChanged = true", "# keep", "[Other]", "Enabled = true"}, eol)
		for _, want := range []bool{true, false, true} {
			input, _ = holidaySettings(input, &want)
			_, got := holidaySettings(input, nil)
			if got != want || strings.Count(input, "[Experimental]") != 1 || !strings.HasSuffix(input, "# keep"+eol+"[Other]"+eol+"Enabled = true") {
				t.Fatal(input)
			}
		}
	}
}

func TestPressConferenceSettings(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		input := strings.Join([]string{"[General]", "Other = true", "[Experimental]", "TestHolidayCredit = true", "# keep", "[Other]", "Enabled = true"}, eol)
		for _, want := range []bool{true, false, true} {
			input, _ = pressConferenceSettings(input, &want)
			_, got := pressConferenceSettings(input, nil)
			_, holiday := holidaySettings(input, nil)
			if got != want || !holiday || strings.Count(input, "[Experimental]") != 1 || strings.Count(input, "CreditPressConference") != 1 || !strings.HasSuffix(input, "# keep"+eol+"[Other]"+eol+"Enabled = true") {
				t.Fatal(input)
			}
		}
	}
}
