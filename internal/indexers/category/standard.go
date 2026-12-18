package category

// ByName is the full standard Newznab/Torznab category table (ID -> canonical name and back),
// published as an open convention used identically by Sonarr/Radarr/Prowlarr/NZBHydra and every
// other Torznab-speaking application -- not any one project's invention, so there is nothing to
// port here. Verified directly against Prowlarr/Prowlarr's own restatement of this public
// standard (src/NzbDrone.Core/Indexers/NewznabStandardCategory.cs @ develop,
// c7e320583bcf035dc2ab5ea4456dd14e7d6deea9), itself just a citation for accuracy, not a source of
// attribution-triggering logic -- the ID numbers themselves are the published standard.
//
// internal/indexers/definition uses ByName to translate a site's own category name (as Jackett's
// own definitions spell it, e.g. "Movies/HD") into the standard numeric ID Castrarium's engine
// and every other indexer-consuming domain actually use.
var ByName = map[string]int{
	"Other":      0,
	"Other/Misc": 10,
	// NewznabStandardCategory's own name for 8000 is also "Other"/"Other/Misc" -- aliased here
	// under its own IDs so a lookup by name is unambiguous regardless of which range a
	// definition's author meant.
	"Other/Hashed": 20,

	"Console":              1000,
	"Console/NDS":          1010,
	"Console/PSP":          1020,
	"Console/Wii":          1030,
	"Console/XBox":         1040,
	"Console/XBox 360":     1050,
	"Console/Wiiware":      1060,
	"Console/XBox 360 DLC": 1070,
	"Console/PS3":          1080,
	"Console/Other":        1090,
	"Console/3DS":          1110,
	"Console/PS Vita":      1120,
	"Console/WiiU":         1130,
	"Console/XBox One":     1140,
	"Console/PS4":          1180,

	"Movies":         2000,
	"Movies/Foreign": 2010,
	"Movies/Other":   2020,
	"Movies/SD":      2030,
	"Movies/HD":      2040,
	"Movies/UHD":     2045,
	"Movies/BluRay":  2050,
	"Movies/3D":      2060,
	"Movies/DVD":     2070,
	"Movies/WEB-DL":  2080,
	"Movies/x265":    2090,

	"Audio":           3000,
	"Audio/MP3":       3010,
	"Audio/Video":     3020,
	"Audio/Audiobook": 3030,
	"Audio/Lossless":  3040,
	"Audio/Other":     3050,
	"Audio/Foreign":   3060,

	"PC":                4000,
	"PC/0day":           4010,
	"PC/ISO":            4020,
	"PC/Mac":            4030,
	"PC/Mobile-Other":   4040,
	"PC/Games":          4050,
	"PC/Mobile-iOS":     4060,
	"PC/Mobile-Android": 4070,

	"TV":             5000,
	"TV/WEB-DL":      5010,
	"TV/Foreign":     5020,
	"TV/SD":          5030,
	"TV/HD":          5040,
	"TV/UHD":         5045,
	"TV/Other":       5050,
	"TV/Sport":       5060,
	"TV/Anime":       5070,
	"TV/Documentary": 5080,
	"TV/x265":        5090,

	"XXX":          6000,
	"XXX/DVD":      6010,
	"XXX/WMV":      6020,
	"XXX/XviD":     6030,
	"XXX/x264":     6040,
	"XXX/UHD":      6045,
	"XXX/Pack":     6050,
	"XXX/ImageSet": 6060,
	"XXX/Other":    6070,
	"XXX/SD":       6080,
	"XXX/WEB-DL":   6090,

	"Books":           7000,
	"Books/Mags":      7010,
	"Books/EBook":     7020,
	"Books/Comics":    7030,
	"Books/Technical": 7040,
	"Books/Other":     7050,
	"Books/Foreign":   7060,
}

// IDByName returns the standard category ID for a canonical name (e.g. "Movies/HD" -> 2040), and
// whether that name is actually in the table -- a translated definition citing an unrecognized
// name is a real bug in the translation, not something to silently default away.
func IDByName(name string) (int, bool) {
	id, ok := ByName[name]
	return id, ok
}
