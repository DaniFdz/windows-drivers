// Package testutil provides shared helpers for tests: synthetic Microsoft
// Update Catalog pages and CSV builders so catalog- and scan-dependent code can
// be exercised without the network or real hardware.
package testutil

import (
	"fmt"
	"html"
	"strings"
)

// CatalogRow describes one synthetic Microsoft Update Catalog search result.
type CatalogRow struct {
	GUID      string
	Title     string
	Products  string
	Class     string
	Date      string
	Version   string
	SizeLabel string
	Size      int64
}

// CatalogSearchHTML renders the markup shape of a real catalog search result
// page (rows keyed by update GUID, cells addressed by <guid>_C<n>_R<m>).
func CatalogSearchHTML(rows []CatalogRow) string {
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
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C1_R%d"><a id='%s_link' href= "javascript:void(0);" onclick='goToDetails("%s");' class="contentTextItemSpacerNoBreakLink"> %s </a></td>`, guid, n, guid, guid, html.EscapeString(r.Title))
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C2_R%d">%s</td>`, guid, n, html.EscapeString(r.Products))
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C3_R%d">%s</td>`, guid, n, html.EscapeString(class))
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C4_R%d">%s</td>`, guid, n, html.EscapeString(r.Date))
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding" id="%s_C5_R%d">%s</td>`, guid, n, html.EscapeString(r.Version))
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding resultsSizeWidth" id="%s_C6_R%d"><span id="%s_size">%s</span> <span class="noDisplay" id="%s_originalSize">%d</span></td>`, guid, n, guid, html.EscapeString(sizeLabel), guid, size)
		fmt.Fprintf(&b, `<td class="resultsbottomBorder resultspadding resultsButtonWidth" id="%s_C7_R%d"><input id="%s" class="flatBlueButtonDownload" type="button" value='Download' /></td></tr>`, guid, n, guid)
	}
	b.WriteString(`</table></form></body></html>`)
	return b.String()
}

// DownloadFile describes one file entry of the catalog download dialog.
type DownloadFile struct {
	URL    string
	Digest string
}

// DownloadDialogHTML renders the JavaScript the catalog's DownloadDialog.aspx
// returns for a set of files.
func DownloadDialogHTML(files ...DownloadFile) string {
	var b strings.Builder
	b.WriteString(`<script language="javascript" type="text/javascript">var downloadInformation = new Array();`)
	b.WriteString(`downloadInformation[0] = new Object();downloadInformation[0].files = new Array();`)
	for i, f := range files {
		fmt.Fprintf(&b, `downloadInformation[0].files[%d] = new Object();`, i)
		fmt.Fprintf(&b, `downloadInformation[0].files[%d].url = '%s';`, i, f.URL)
		fmt.Fprintf(&b, `downloadInformation[0].files[%d].digest = '%s';`, i, f.Digest)
	}
	b.WriteString(`</script>`)
	return b.String()
}

// DevicesCSV renders a pnputil /enum-devices /format csv document from rows of
// the ten standard columns (InstanceId, DeviceDescription, ClassName, ClassGuid,
// ManufacturerName, Status, ProblemCode, ProblemStatus, DriverName,
// ExtensionDriverNames). Values are quoted the way pnputil quotes them.
func DevicesCSV(rows ...[]string) string {
	var b strings.Builder
	b.WriteString("InstanceId,DeviceDescription,ClassName,ClassGuid,ManufacturerName,Status,ProblemCode,ProblemStatus,DriverName,ExtensionDriverNames\r\n")
	for _, r := range rows {
		for i := 0; i < 10; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			v := ""
			if i < len(r) {
				v = r[i]
			}
			b.WriteString(`"` + strings.ReplaceAll(v, `"`, `""`) + `"`)
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

// PackagesCSV renders a pnputil /enum-drivers /format csv document. Each row is
// (DriverName, OriginalName, ProviderName, ClassName, "M/D/YYYY version",
// SignerName).
func PackagesCSV(rows ...[]string) string {
	var b strings.Builder
	b.WriteString("DriverName,OriginalName,ProviderName,ClassName,ClassGuid,ClassVersion,ExtensionId,DriverVersion,SignerName,CatalogAttributes,WhcpVersion\r\n")
	for _, r := range rows {
		get := func(i int) string {
			if i < len(r) {
				return r[i]
			}
			return ""
		}
		vals := []string{get(0), get(1), get(2), get(3), "{00000000-0000-0000-0000-000000000000}", "", "", get(4), get(5), "Universal", "Unknown"}
		for i, v := range vals {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "%q", v)
		}
		b.WriteString("\r\n")
	}
	return b.String()
}
