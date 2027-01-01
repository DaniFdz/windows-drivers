package catalog

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DaniFdz/windows-drivers/internal/model"
)

// fakeRow describes one synthetic Microsoft Update Catalog search result.
type fakeRow struct {
	GUID      string
	Title     string
	Products  string
	Class     string
	Date      string
	Version   string
	SizeLabel string
	Size      int64
}

// searchPage renders the same markup shape as the real catalog search page
// (table rows keyed by update GUID, cells addressed by <guid>_C<n>_R<m>), so
// the parser is exercised without storing any captured catalog pages.
func searchPage(rows ...fakeRow) string {
	var b strings.Builder
	b.WriteString(`<html><body><form id="form1"><table id="updateMatches">`)
	for i, r := range rows {
		guid := r.GUID
		if guid == "" {
			guid = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		}
		class := r.Class
		if class == "" {
			class = "Drivers (Other Hardware)"
		}
		sizeLabel := r.SizeLabel
		if sizeLabel == "" {
			sizeLabel = "1.0 MB"
		}
		size := r.Size
		if size == 0 {
			size = 1048576
		}
		n := i + 1
		fmt.Fprintf(&b, `<tr id="%s_R%d" style="border-width:0px;">`, guid, n)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C1_R%d"><a id='%s_link' href= "javascript:void(0);" onclick='goToDetails("%s");' class="contentTextItemSpacerNoBreakLink"> %s </a></td>`, guid, n, guid, guid, r.Title)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C2_R%d">%s</td>`, guid, n, r.Products)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C3_R%d">%s</td>`, guid, n, class)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C4_R%d">%s</td>`, guid, n, r.Date)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C5_R%d">%s</td>`, guid, n, r.Version)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding resultsSizeWidth" id="%s_C6_R%d"><span id="%s_size">%s</span> <span class="noDisplay" id="%s_originalSize">%d</span></td>`, guid, n, guid, sizeLabel, guid, size)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding resultsButtonWidth" id="%s_C7_R%d"><input id="%s" class="flatBlueButtonDownload" type="button" value='Download' /></td></tr>`, guid, n, guid)
	}
	b.WriteString(`</table></form></body></html>`)
	return b.String()
}

var (
	win11_24H2 = model.OSInfo{Build: "26100", DisplayVersion: "24H2"}
	win11_25H2 = model.OSInfo{Build: "26200", DisplayVersion: "25H2"}
	win11_26H2 = model.OSInfo{Build: "26300", DisplayVersion: "26H2"}
)

func TestParseSearch(t *testing.T) {
	page := searchPage(
		fakeRow{GUID: "11111111-1111-4111-8111-111111111111", Title: "Fabrikam MEDIA Driver Update (6.0.9827.1)",
			Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers", Class: "Drivers (Sound)",
			Date: "8/21/2025", Version: "6.0.9827.1", SizeLabel: "12.8 MB", Size: 13421772},
		fakeRow{Title: "Contoso &amp; Co. Net Driver Update (2.0.0.1)",
			Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers",
			Date:     "2/11/2026", Version: "2.0.0.1"},
	)
	rows, err := ParseSearch(page)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rows))
	}
	r := rows[0]
	if r.GUID != "11111111-1111-4111-8111-111111111111" || r.Version != "6.0.9827.1" || r.Date != "2025-08-21" ||
		r.SizeBytes != 13421772 || r.Classification != "Drivers (Sound)" || !strings.Contains(r.Title, "Fabrikam") {
		t.Errorf("row 0 = %+v", r)
	}
	if rows[1].Title != "Contoso & Co. Net Driver Update (2.0.0.1)" {
		t.Errorf("html entities not decoded: %q", rows[1].Title)
	}
}

func TestParseSearchEmpty(t *testing.T) {
	rows, err := ParseSearch("<html><body>No results found</body></html>")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Errorf("want 0 rows, got %d", len(rows))
	}
	if _, err := ParseSearch("<html>not a catalog page</html>"); err == nil {
		t.Error("expected an error for a page that is not a catalog search result")
	}
}

func TestSelectBestFor24H2(t *testing.T) {
	rows := []Row{
		{GUID: "a", Title: "Fabrikam MEDIA Driver Update (6.0.9827.1)", Version: "6.0.9827.1", Date: "2025-08-21",
			Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers"},
		{GUID: "b", Title: "Fabrikam MEDIA Driver Update (6.0.9827.1)", Version: "6.0.9827.1", Date: "2025-08-21",
			Products: "Windows 11 Client, version 25H2 and later, Servicing Drivers"},
		{GUID: "c", Title: "Fabrikam MEDIA Driver Update (6.0.9827.1)", Version: "6.0.9827.1", Date: "2025-08-21",
			Products: "Windows 11 Client, version 26H1 and later, Servicing Drivers"},
		// Newer version exists, but only for a newer Windows than 24H2.
		{GUID: "d", Title: "Fabrikam MEDIA Driver Update (6.0.9900.0)", Version: "6.0.9900.0", Date: "2025-12-01",
			Products: "Windows 11 Client, version 26H1 and later, Servicing Drivers"},
		// Windows 10-only release must not be offered on Windows 11.
		{GUID: "e", Title: "Fabrikam MEDIA Driver Update (6.0.9999.0)", Version: "6.0.9999.0", Date: "2026-01-01",
			Products: "Windows 10 version 1803 and Later Servicing Drivers"},
	}
	best, newer, reason := SelectBest(rows, win11_24H2, "6.0.9600.1", "2024-03-12")
	if best == nil || !newer {
		t.Fatalf("expected an update, got best=%+v newer=%v reason=%q", best, newer, reason)
	}
	if best.Version != "6.0.9827.1" || best.GUID != "a" {
		t.Errorf("24H2 should get the 24H2 row of 6.0.9827.1, got guid=%s version=%s", best.GUID, best.Version)
	}
	if !strings.Contains(reason, "6.0.9827.1") || !strings.Contains(reason, "6.0.9600.1") {
		t.Errorf("reason = %q", reason)
	}
	// On a 25H2 machine the more specific 25H2 row is preferred.
	best, newer, _ = SelectBest(rows, win11_25H2, "6.0.9600.1", "2024-03-12")
	if best == nil || !newer || best.GUID != "b" {
		t.Errorf("25H2 should get guid b, got %+v", best)
	}
}

func TestSelectDateFallback(t *testing.T) {
	rows := []Row{{
		GUID: "f", Title: "Contoso Driver Update (10.79.50.1003)", Version: "10.79.50.1003", Date: "2025-10-02",
		Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers",
	}}
	// Installed package uses the OEM numbering scheme (1168.x); the catalog
	// package uses 10.x and is months newer: treated as an update, with the
	// reason saying why.
	best, newer, reason := SelectBest(rows, win11_24H2, "1168.20.50.2024", "2024-11-05")
	if best == nil || !newer {
		t.Fatalf("expected date-based update, got %+v newer=%v", best, newer)
	}
	if !strings.Contains(reason, "numbering scheme") {
		t.Errorf("reason should mention the numbering scheme: %q", reason)
	}
	// Same catalog release is not newer when the installed driver is only
	// days older in a different scheme.
	_, newer, _ = SelectBest(rows, win11_24H2, "1168.20.50.2024", "2025-09-25")
	if newer {
		t.Error("the date fallback must require at least 30 days")
	}
}

func TestSelectNotNewer(t *testing.T) {
	rows := []Row{{
		GUID: "g", Title: "Contoso Display Driver Update (32.0.15.4000)", Version: "32.0.15.4000", Date: "2025-06-01",
		Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers",
	}}
	best, newer, _ := SelectBest(rows, win11_24H2, "32.0.15.6094", "2025-01-20")
	if newer {
		t.Errorf("installed 32.0.15.6094 is newer than the catalog entry, got %+v", best)
	}
}

func TestApplicability(t *testing.T) {
	cases := []struct {
		products string
		os       model.OSInfo
		want     bool
	}{
		{"Windows 11 Client, version 24H2 and later, Servicing Drivers", win11_26H2, true},
		{"Windows 11 Client, version 26H1 and later, Servicing Drivers", win11_26H2, true},
		{"Windows 11 Client, version 26H1 and later, Servicing Drivers", win11_25H2, false},
		{"Windows 10, Vibranium and later, Servicing Drivers", win11_26H2, true},
		{"Windows 10, Vibranium and later, Servicing Drivers", model.OSInfo{Build: "19045", DisplayVersion: "22H2"}, true},
		{"Windows 10 version 1803 and Later Servicing Drivers", win11_26H2, false},
		{"Windows 11 Client, version 22H2 and later, Servicing Drivers", win11_26H2, true},
		{"Windows Server 2025", win11_26H2, false},
		{"Windows - Client, version 21H2 and later", win11_26H2, true},
	}
	for _, c := range cases {
		if got := Applicable(Row{Products: c.products}, c.os); got != c.want {
			t.Errorf("Applicable(%q, %s)=%v want %v", c.products, c.os.DisplayVersion, got, c.want)
		}
	}
}

func TestTitleVersionFallback(t *testing.T) {
	rows := []Row{
		{GUID: "g1", Title: "Contoso - System - 1.0.0.13", Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers", Date: "2024-07-31", Version: "n/a"},
		{GUID: "g2", Title: "Contoso - System - 1.0.0.16", Products: "Windows 11 Client, version 24H2 and later, Servicing Drivers", Date: "2026-07-07", Version: "n/a"},
	}
	if got := EffectiveVersion(rows[0]); got != "1.0.0.13" {
		t.Fatalf("EffectiveVersion = %q", got)
	}
	_, newer, _ := SelectBest(rows, win11_24H2, "1.0.0.16", "2026-07-07")
	if newer {
		t.Error("1.0.0.13 must not be reported as newer than installed 1.0.0.16")
	}
	best, newer, _ := SelectBest(rows, win11_24H2, "1.0.0.13", "2024-07-31")
	if !newer || best == nil || best.Version != "1.0.0.16" {
		t.Errorf("expected 1.0.0.16 update, got %+v newer=%v", best, newer)
	}
	// Rows without any usable version are ignored entirely.
	if b, n, _ := SelectBest([]Row{{GUID: "x", Title: "Vendor - Class - n/a", Products: "Windows 11", Version: "n/a"}}, win11_24H2, "", ""); b != nil || n {
		t.Errorf("row without a version must be ignored, got %+v %v", b, n)
	}
}

func TestParseDownloadDialog(t *testing.T) {
	page := `<script language="javascript" type="text/javascript">
var downloadInformation = new Array();
downloadInformation[0] = new Object();
downloadInformation[0].updateID ='11111111-1111-4111-8111-111111111111';
downloadInformation[0].enTitle ='Fabrikam MEDIA Driver Update (6.0.9827.1)';
downloadInformation[0].files = new Array();
downloadInformation[0].files[0] = new Object();
downloadInformation[0].files[0].url = 'https://catalog.s.download.windowsupdate.com/c/msdownload/update/driver/drvs/2025/08/example_payload.cab';
downloadInformation[0].files[0].digest = 'AAAAAAAAAAAAAAAAAAAAAAAAAAA=';
downloadInformation[0].files[1] = new Object();
downloadInformation[0].files[1].url = 'https://catalog.s.download.windowsupdate.com/c/msdownload/update/driver/drvs/2025/08/readme.exe';
downloadInformation[0].files[1].digest = 'BBBBBBBBBBBBBBBBBBBBBBBBBBB=';
</script>`
	files := ParseDownloadDialog(page)
	if len(files) != 2 {
		t.Fatalf("want 2 files, got %d: %+v", len(files), files)
	}
	// Files are sorted by name: example_payload.cab before readme.exe.
	cab, exe := files[0], files[1]
	if !cab.IsCab() || cab.Name != "example_payload.cab" || cab.Digest != "AAAAAAAAAAAAAAAAAAAAAAAAAAA=" {
		t.Errorf("cab = %+v", cab)
	}
	if exe.IsCab() || !strings.Contains(exe.URL, "readme.exe") || exe.Digest != "BBBBBBBBBBBBBBBBBBBBBBBBBBB=" {
		t.Errorf("exe = %+v", exe)
	}
	if !strings.HasPrefix(cab.URL, "https://catalog.s.download.windowsupdate.com/") {
		t.Errorf("unexpected url %q", cab.URL)
	}
}
