package cli

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formaterr"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/i18n"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/project"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ui"
)

// WarningFormatFamilyUnknown is the single warning per command and family for
// readable files of an unknown format family.
const WarningFormatFamilyUnknown = "W_FORMAT_FAMILY_UNKNOWN"

// noticeRoot returns the project root when the command runs inside one.
func noticeRoot() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	root, err := project.Locate(cwd)
	if err != nil {
		return ""
	}
	return root
}

// normalizeNoticeFiles displays paths relative to the project root when they
// are inside it, removes duplicates after normalization and sorts them.
func normalizeNoticeFiles(root string, files []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(files))
	for _, file := range files {
		display := file
		if root != "" && filepath.IsAbs(file) {
			if rel, err := filepath.Rel(root, file); err == nil && rel != "." &&
				rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
				display = rel
			}
		}
		display = path.Clean(filepath.ToSlash(display))
		if display == "." || display == "" || seen[display] {
			continue
		}
		seen[display] = true
		out = append(out, display)
	}
	sort.Strings(out)
	return out
}

// formatNoticeParams builds the warning parameters for one notice.
func formatNoticeParams(root string, notice formaterr.Notice) map[string]string {
	files := normalizeNoticeFiles(root, notice.Files)
	return map[string]string{
		"files":     strings.Join(files, ", "),
		"family":    notice.Family,
		"supported": notice.Supported,
	}
}

// writeFormatNotices prints drained notices to stderr in text mode.
func writeFormatNotices(p *ui.Printer, lang string) {
	notices := formaterr.Drain()
	if len(notices) == 0 {
		return
	}
	root := noticeRoot()
	for _, notice := range notices {
		params := formatNoticeParams(root, notice)
		p.Warn(i18n.T(lang, "warn.format.family_unknown", params))
	}
}

// formatNoticesJSON drains the notices and converts them to JSON warnings.
func formatNoticesJSON(lang string) []jsonWarning {
	notices := formaterr.Drain()
	if len(notices) == 0 {
		return nil
	}
	root := noticeRoot()
	out := make([]jsonWarning, 0, len(notices))
	for _, notice := range notices {
		params := formatNoticeParams(root, notice)
		out = append(out, jsonWarning{
			Code:    WarningFormatFamilyUnknown,
			Params:  params,
			Message: i18n.T(lang, "warn.format.family_unknown", params),
		})
	}
	return out
}
