package templates

import (
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"git.cu3rd.ru/cu3rd/paste/modules/assets"
)

var msk = time.FixedZone("MSK", 3*60*60)

func readPublic(path string) string {
	content, err := fs.ReadFile(assets.Public(), path)
	if err != nil {
		slog.Error("read asset", "path", path, "err", err)
		return ""
	}
	return string(content)
}

// favicon draws the logo as a data: URL; on a light browser tab it is dark.
func favicon(logo string) template.HTML {
	svg := strings.NewReplacer(`"`, "'", ` fill='#ddd'`, "", "#", "%23").Replace(logo)
	svg = strings.Replace(svg, "<path", "<style>path{fill:%23ddd}@media(prefers-color-scheme:light){path{fill:%23050505}}</style><path", 1)
	return template.HTML(`<link rel="icon" href="data:image/svg+xml,` + svg + `">`) //nolint:gosec // our own file
}

// FileSize formats bytes as B, KiB, MiB or GiB.
func FileSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d Б", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f КБ", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f МБ", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%.1f ГБ", float64(n)/(1<<30))
	}
}

// AssetVersion busts browser caches of /assets between builds.
var AssetVersion = time.Now().Format("20060102150405")

// NewFuncMap returns the functions available in templates.
func NewFuncMap() template.FuncMap {
	return template.FuncMap{
		"AssetURL":    func(path string) string { return "/assets/" + path + "?v=" + AssetVersion },
		"InlineLogo":  func() template.HTML { return template.HTML(readPublic("img/logo.svg")) }, //nolint:gosec // our own file
		"FaviconLink": func() template.HTML { return favicon(readPublic("img/logo.svg")) },
		"FileSize":    FileSize,
		// dict builds a map for passing several values to a sub-template:
		// {{template "paste/item" dict "Paste" .}}
		"dict": func(kv ...any) (map[string]any, error) {
			if len(kv)%2 != 0 {
				return nil, errors.New("dict: odd number of arguments")
			}
			m := make(map[string]any, len(kv)/2)
			for i := 0; i < len(kv); i += 2 {
				k, ok := kv[i].(string)
				if !ok {
					return nil, errors.New("dict: keys must be strings")
				}
				m[k] = kv[i+1]
			}
			return m, nil
		},
		"list":    func(items ...string) []string { return items },
		"TimeMSK": func(unix int64) string { return time.Unix(unix, 0).In(msk).Format("02.01.2006 15:04") + " МСК" },
	}
}
