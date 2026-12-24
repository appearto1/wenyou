//go:build windows

package launcher

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestWriteWindowsLaunchScriptHasUTF8BOMAndCorrectCodexFlags(t *testing.T) {
	tmp := t.TempDir()
	spec, ok := SpecByID("codex")
	if !ok {
		t.Fatal("codex spec missing")
	}
	req := LaunchRequest{
		AgentID:    "codex",
		GatewayURL: "http://127.0.0.1:3425",
		APIKey:     "mtsec-local-link",
		Model:      "gpt-5.4",
		WorkDir:    tmp,
		DataDir:    tmp,
	}
	scriptPath, cmd, err := WriteWindowsLaunchScript(req, spec, `C:\Tools\codex.exe`, tmp, false)
	if err != nil {
		t.Fatalf("WriteWindowsLaunchScript failed: %v", err)
	}
	if cmd != `C:\Tools\codex.exe` {
		t.Fatalf("unexpected cmd: %s", cmd)
	}
	raw, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("expected UTF-8 BOM prefix for Windows PowerShell 5.1 compatibility")
	}
	text := string(raw)
	if !strings.Contains(text, "$env:MTSEC_LINK_API_KEY = 'mtsec-local-link'") {
		t.Fatalf("missing MTSEC_LINK_API_KEY in script:\n%s", text)
	}
	if !strings.Contains(text, `-c 'model_provider="mtsec_link"' -m 'gpt-5.4'`) {
		t.Fatalf("missing codex -c model_provider override in script:\n%s", text)
	}
}

func TestDetectAllFindsInstalledToolsOnHost(t *testing.T) {
	detected := DetectAll()
	for id, d := range detected {
		t.Logf("agent=%s cliFound=%v cli=%s desktopFound=%v desktopKind=%s desktop=%s",
			id, d.CLIFound, d.CLIPath, d.DesktopFound, d.DesktopKind, d.DesktopTarget)
	}
	if _, ok := detected["grok"]; !ok {
		t.Fatal("expected grok spec in DetectAll()")
	}
}
