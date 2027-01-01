package apply

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

func TestJobNeedsRestorePoint(t *testing.T) {
	cases := []struct {
		name string
		job  Job
		want bool
	}{
		{"empty", Job{}, false},
		{"wu install", Job{Actions: []Action{{Kind: KindWUInstall}}}, true},
		{"catalog install", Job{Actions: []Action{{Kind: KindCatalogInstall}}}, true},
		{"device restart", Job{Actions: []Action{{Kind: "device-restart"}}}, false},
		{"device enable", Job{Actions: []Action{{Kind: "device-enable"}}}, false},
		{"device reinstall", Job{Actions: []Action{{Kind: "device-reinstall"}}}, false},
		{"restart windows", Job{Actions: []Action{{Kind: "restart-windows"}}}, false},
		{"repairs plus install", Job{Actions: []Action{{Kind: "device-enable"}, {Kind: KindCatalogInstall}, {Kind: "device-restart"}}}, true},
	}
	for _, c := range cases {
		if got := jobNeedsRestorePoint(c.job); got != c.want {
			t.Errorf("%s: jobNeedsRestorePoint = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestActionFromDevice(t *testing.T) {
	// No update at all.
	if _, err := ActionFromDevice(&model.Device{Name: "x"}); err == nil {
		t.Error("expected an error for a device without an update")
	}

	// Catalog update: all fields are carried over into the elevated job.
	dev := &model.Device{
		InstanceID:   `PCI\VEN_1234&DEV_5678&SUBSYS_00000000&REV_01\1`,
		CatalogQuery: `PCI\VEN_1234&DEV_5678`,
		Update: &model.AvailableUpdate{
			Source: model.SourceCatalog, UpdateID: "cat-1", Title: "Contoso Display Driver Update (2.0.0.0)",
			Version: "2.0.0.0", Date: "2024-01-02", URL: "https://example.invalid/driver.cab",
			Digest: "AAAA", FileName: "driver.cab", Installable: true,
		},
	}
	a, err := ActionFromDevice(dev)
	if err != nil {
		t.Fatalf("catalog action: %v", err)
	}
	if a.Kind != KindCatalogInstall || a.UpdateID != "cat-1" || a.Title != dev.Update.Title || a.Version != "2.0.0.0" ||
		a.Date != "2024-01-02" || a.InstanceID != dev.InstanceID || a.HwID != `PCI\VEN_1234&DEV_5678` ||
		a.URL != "https://example.invalid/driver.cab" || a.Digest != "AAAA" || a.FileName != "driver.cab" {
		t.Errorf("catalog action = %+v", a)
	}

	// A catalog update that cannot be installed automatically is refused.
	bad := *dev
	u := *dev.Update
	u.Installable = false
	bad.Update = &u
	if _, err := ActionFromDevice(&bad); err == nil || !strings.Contains(err.Error(), "cannot be installed") {
		t.Errorf("non-installable catalog update err = %v", err)
	}

	// Windows Update action for a real device keeps its instance ID.
	wuDev := &model.Device{
		InstanceID:   `USB\VID_0E8D&PID_0616&MI_00\7&1`,
		CatalogQuery: `USB\VID_0E8D&PID_0616`,
		Update: &model.AvailableUpdate{
			Source: model.SourceWindowsUpdate, UpdateID: "wu-1", Title: "MediaTek - Bluetooth - 1.0",
			Version: "1.0", Date: "2024-05-05", Installable: true,
		},
	}
	w, err := ActionFromDevice(wuDev)
	if err != nil {
		t.Fatalf("WU action: %v", err)
	}
	if w.Kind != KindWUInstall || w.UpdateID != "wu-1" || w.InstanceID != wuDev.InstanceID || w.Version != "1.0" {
		t.Errorf("WU action = %+v", w)
	}

	// A synthetic "Windows Update" row has no device to rebind afterwards.
	syn := *wuDev
	syn.Synthetic = true
	s, err := ActionFromDevice(&syn)
	if err != nil {
		t.Fatalf("synthetic WU action: %v", err)
	}
	if s.Kind != KindWUInstall || s.InstanceID != "" {
		t.Errorf("synthetic action should clear InstanceID: %+v", s)
	}

	// Unknown source is rejected.
	unknown := *wuDev
	u2 := *wuDev.Update
	u2.Source = "floppy-disk"
	unknown.Update = &u2
	if _, err := ActionFromDevice(&unknown); err == nil || !strings.Contains(err.Error(), "unknown update source") {
		t.Errorf("unknown source err = %v", err)
	}
}

func TestProblemShortAndCodeName(t *testing.T) {
	cases := []struct {
		code  int
		short string
	}{
		{14, "restart required"},
		{45, "restart required"},
		{31, "driver cannot load"},
		{28, "no driver"},
		{10, "device cannot start"},
		{43, "device stopped"},
		{22, "error"},
		{0, "error"},
		{999, "error"},
	}
	for _, c := range cases {
		if got, _ := problemShort(c.code); got != c.short {
			t.Errorf("problemShort(%d) = %q, want %q", c.code, got, c.short)
		}
		if got := codeName(c.code); got != c.short {
			t.Errorf("codeName(%d) = %q, want %q", c.code, got, c.short)
		}
	}
}

func TestDecodeText(t *testing.T) {
	// UTF-16 LE with BOM.
	utf16le := []byte{0xFF, 0xFE, 'H', 0, 'i', 0, '!', 0}
	if got := decodeText(utf16le); got != "Hi!" {
		t.Errorf("UTF-16 LE decode = %q", got)
	}
	// UTF-16 LE with an odd trailing byte does not panic or produce junk.
	odd := []byte{0xFF, 0xFE, 'O', 0, 'K', 0, 0x41}
	if got := decodeText(odd); got != "OK" {
		t.Errorf("odd-length UTF-16 LE decode = %q", got)
	}
	// UTF-8 BOM is stripped.
	if got := decodeText([]byte{0xEF, 0xBB, 0xBF, 'a', 'b', 'c'}); got != "abc" {
		t.Errorf("UTF-8 BOM decode = %q", got)
	}
	// Plain ANSI/UTF-8 passes through.
	if got := decodeText([]byte("plain inf text")); got != "plain inf text" {
		t.Errorf("plain decode = %q", got)
	}
	if got := decodeText(nil); got != "" {
		t.Errorf("empty decode = %q", got)
	}
}

func TestFindINFs(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "nested", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	// UTF-16 LE INF.
	inf1 := []byte{0xFF, 0xFE}
	for _, r := range `[Manufacturer]\r\n%Contoso%=Contoso, NTx64\r\n[Contoso.NTx64]\r\n%Dev%=dev_inst, PCI\VEN_1234&DEV_5678` {
		inf1 = append(inf1, byte(r), 0)
	}
	if err := os.WriteFile(filepath.Join(dir, "driver.inf"), inf1, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nested", "deep", "other.INF"), []byte("[Version]\nsignature=test"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("not an inf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nested", "driver.cab"), []byte("cab"), 0o644); err != nil {
		t.Fatal(err)
	}

	paths, contents, err := findINFs(dir)
	if err != nil {
		t.Fatalf("findINFs: %v", err)
	}
	if len(paths) != 2 || len(contents) != 2 {
		t.Fatalf("found %d infs / %d contents, want 2: %v", len(paths), len(contents), paths)
	}
	byBase := map[string]string{}
	for i, p := range paths {
		byBase[strings.ToLower(filepath.Base(p))] = contents[i]
	}
	if !strings.Contains(byBase["driver.inf"], `PCI\VEN_1234&DEV_5678`) {
		t.Errorf("UTF-16 inf content not decoded: %q", byBase["driver.inf"])
	}
	if !strings.Contains(byBase["other.inf"], "signature=test") {
		t.Errorf("uppercase .INF not read: %q", byBase["other.inf"])
	}
	// Missing directory must not error (WalkDir swallows the root error path).
	if p, c, err := findINFs(filepath.Join(dir, "does-not-exist")); err != nil || len(p) != 0 || len(c) != 0 {
		t.Errorf("missing dir: paths=%v contents=%v err=%v", p, c, err)
	}
}

func TestDecodeJSONOutput(t *testing.T) {
	type payload struct {
		OK   bool   `json:"ok"`
		Name string `json:"name"`
	}
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("WARNING: ignore me\r\n{\"ok\":true,\"name\":\"demo\"}\r\n")...)
	var p payload
	if err := decodeJSONOutput(raw, &p); err != nil {
		t.Fatalf("decodeJSONOutput: %v", err)
	}
	if !p.OK || p.Name != "demo" {
		t.Errorf("payload = %+v", p)
	}
	if err := decodeJSONOutput([]byte("not json"), &p); err == nil {
		t.Error("expected an error for invalid JSON")
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"  hello  ", 10, "hello"},
		{"a\r\nb", 10, "a\nb"},
		{"abcdef", 6, "abcdef"},
		{"abcdef", 3, "abc…"},
		{"abcdef", 5, "abcde…"},
		{"héllo wörld", 6, "héllo …"},
		{"", 5, ""},
		{"  spaced  ", 3, "spa…"},
	}
	for _, c := range cases {
		if got := truncate(c.in, c.n); got != c.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestWriteResultRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "result.json")
	res := &Result{
		OK:             true,
		Actions:        []ActionResult{{Kind: KindWUInstall, UpdateID: "u1", OK: true, Message: "ok"}},
		RebootRequired: true,
		LogPath:        "C:\\logs\\apply.log",
	}
	writeResult(path, res)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("result file not written: %v", err)
	}
	var back Result
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("result JSON invalid: %v", err)
	}
	if !back.OK || !back.RebootRequired || back.LogPath != res.LogPath || len(back.Actions) != 1 ||
		back.Actions[0].Kind != KindWUInstall || back.Actions[0].UpdateID != "u1" || !back.Actions[0].OK {
		t.Errorf("round trip lost data: %+v", back)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		errMsg := "should not exist"
		t.Errorf("temp file %s.tmp %s (stat err=%v)", path, errMsg, err)
	}
}
