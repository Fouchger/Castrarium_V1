// What a release or file name says about a file, for any caller.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Parser/ReleaseGroupParser.cs, ParserCommon.cs,
// Parser.cs (ParseEdition), QualityParser.cs (revision) and
// Model/IndexerFlags.cs. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package models

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var fileExtensionPattern = regexp.MustCompile(`(?i)\.(?:mkv|mp4|avi|m4v|mov|ts|wmv|torrent|nzb)$`)

// ReleaseTags returns name without its extension and without title at its
// start, so that words of the title are not read as tags.
func ReleaseTags(name, title string) string {
	name = fileExtensionPattern.ReplaceAllString(name, "")
	words := strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return name
	}
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	prefix := regexp.MustCompile(`(?i)^` + strings.Join(words, `[^\pL\pN]*`))
	return prefix.ReplaceAllString(name, "")
}

var (
	websitePrefixPattern = regexp.MustCompile(`(?i)^(?:(?:\[|\()\s*)?(?:www\.)?[-a-z0-9-]{1,256}\.(?:[a-z]{2,6}\.[a-z]{2,6}|xn--[a-z0-9-]{4,}|[a-z]{2,})\b(?:\s*(?:\]|\))|[ -]{2,})[ -]*`)
	torrentSuffixPattern = regexp.MustCompile(`(?i)\[(?:ettv|rartv|rarbg|cttv|publichd)\]$`)
	animeGroupPattern    = regexp.MustCompile(`^\[([^\s\]](?:.*?[^\s\]])?)\](?:_|-|\s|\.)?`)
	groupJunkPattern     = regexp.MustCompile(`(?i)(?:-(?:RP|1|NZBGeek|Obfuscated|Obfuscation|Scrambled|sample|Pre|postbot|xpost|Rakuv[a-z0-9]*|WhiteRev|BUYMORE|AsRequested|AlternativeToRequested|GEROV|Z0iDS3N|Chamele0n|4P|4Planet|AlteZachen|RePACKPOST))+$`)
	exactGroupPattern    = regexp.MustCompile(`(?i)\b(KRaLiMaRKo|E\.N\.D|D\-Z0N3|Koten_Gars|BluDragon|ZØNEHD|HQMUX|VARYG|YIFY|YTS(?:.(?:MX|LT|AG))?|TMd|Eml HDTeam|LMain|DarQ|BEN THE MEN|TAoE|QxR|126811)\b`)
	bracketGroupPattern  = regexp.MustCompile(`(?i)[._ \[](Silence|afm72|Panda|Ghost|MONOLITH|Tigole|Joy|ImE|UTR|t3nzin|Anime Time|Project Angel|Hakata Ramen|HONE|GiLG|Vyndros|SEV|Garshasp|Kappa|Natty|RCVR|SAMPA|YOGI|r00t|EDGE2020|RZeroX|FreetheFish|Anna|Bandi|Qman|theincognito|HDO|DusIctv|DHD|CtrlHD|-ZR-|ADC|XZVN|RH|Kametsu|Celdra)[\])]`)

	groupStartPattern  = regexp.MustCompile(`(?i)^([a-z0-9]+)(-[a-z0-9]+)?`)
	resolutionAhead    = regexp.MustCompile(`(?i)(?:480p|576p|720p|1080p|2160p)`)
	notGroupSuffix     = regexp.MustCompile(`(?i)(?:WEB-(?:DL|Rip)|Blu-Ray|480p|576p|720p|1080p|2160p|DTS-HD|DTS-X|DTS-MA|DTS-ES|-ES|-EN|-CAT|-ENG|-JAP|-GER|-FRA|-FRE|-ITA|-HDRip|\d{1,2}-bit|[ ._]\d{4}-\d{2}|-\d{2}|tmdb(?:id)?-\d+|tt\d{7,8})$`)
	groupEndPattern    = regexp.MustCompile(`^(?:$|[-._ ]|[^\pL\pN_])`)
	trailingGroup      = regexp.MustCompile(`(?i)[-._ ]\[([a-z0-9]+)\]$`)
	invalidGroup       = regexp.MustCompile(`(?i)^(?:[se]\d+|[0-9a-f]{8})$`)
	numericGroup       = regexp.MustCompile(`^\d+$`)
)

// dashGroup finds the last "-Group" of title.
func dashGroup(title string) string {
	found := ""
	for i := 0; i < len(title); i++ {
		if title[i] != '-' {
			continue
		}
		m := groupStartPattern.FindStringSubmatch(title[i+1:])
		if m == nil {
			continue
		}
		// With the second part first, then without it.
		for _, group := range []string{m[0], m[1]} {
			end := i + 1 + len(group)
			rest := title[end:]
			part2 := strings.TrimPrefix(group, m[1])
			if len(rest) > 0 && resolutionAhead.MatchString(rest[1:]) || !groupEndPattern.MatchString(rest) {
				continue
			}
			before := title[:end]
			if notGroupSuffix.MatchString(before) || part2 != "" && notGroupSuffix.MatchString(strings.TrimSuffix(before, part2)) {
				continue
			}
			found = group
			i = end - 1
			break
		}
	}
	return found
}

func lastGroup(p *regexp.Regexp, s string) string {
	m := p.FindAllStringSubmatch(s, -1)
	if m == nil {
		return ""
	}
	return m[len(m)-1][1]
}

// ParseReleaseGroup is Radarr's release group of a release or file name, or
// "".
func ParseReleaseGroup(name string) string {
	title := fileExtensionPattern.ReplaceAllString(strings.TrimSpace(filepath.Base(name)), "")
	title = websitePrefixPattern.ReplaceAllString(title, "")
	title = torrentSuffixPattern.ReplaceAllString(title, "")
	if m := animeGroupPattern.FindStringSubmatch(title); m != nil {
		return m[1]
	}
	title = groupJunkPattern.ReplaceAllString(title, "")
	if g := lastGroup(exactGroupPattern, title); g != "" {
		return g
	}
	if g := lastGroup(bracketGroupPattern, title); g != "" {
		return g
	}
	group := dashGroup(title)
	if m := trailingGroup.FindStringSubmatch(title); m != nil {
		group = m[1]
	}
	if numericGroup.MatchString(group) || invalidGroup.MatchString(group) {
		return ""
	}
	return group
}

var editionPattern = regexp.MustCompile(`(?i)^.+?\(?\b((?:(?:Recut.|Extended.|Ultimate.)?(?:(?:Director.?s|Collector.?s|Theatrical|Ultimate|Extended|Despecialized|\d{2,3}(?:th)?.Anniversary)(?:.(?:Cut|Edition|Version))?|(?:Special|Rouge|Final|Assembly|Imperial|Diamond|Signature|Hunter|Rekall).(?:Cut|Edition|Version))(?:.(?:Extended|Uncensored|Remastered|Unrated|Uncut|Open.?Matte|IMAX|Fan.?Edit))?|(?:Uncensored|Remastered|Unrated|Uncut|Open?.Matte|IMAX|Fan.?Edit|Restored|Encore|Redux|(?:2|3|4)in1)))\b\)?`)

// ParseEdition is Radarr's edition ("Directors Cut", "IMAX") of a name, or
// "". Pass the name without the movie's title, keeping what follows it.
func ParseEdition(name string) string {
	// The edition may not be the very start of what Radarr matches.
	m := editionPattern.FindStringSubmatch(" " + name)
	if m == nil {
		return ""
	}
	return strings.ReplaceAll(m[1], ".", " ")
}

var (
	properPattern = tagPattern(`proper|repack\d?|rerip\d?`)
	realPattern   = regexp.MustCompile(`\bREAL\b`)
)

// ParseRevision reports whether a name is a PROPER or repack, and whether it
// is a REAL.
func ParseRevision(name string) (proper, real bool) {
	return properPattern.MatchString(name), realPattern.MatchString(name)
}

// IndexerFlag is one bit of a file's indexer flags, as Radarr names it.
type IndexerFlag struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// IndexerFlags lists the flags that may be set on a file.
var IndexerFlags = []IndexerFlag{
	{1, "G_Freeleech"}, {2, "G_Halfleech"}, {4, "G_DoubleUpload"}, {8, "PTP_Golden"},
	{16, "PTP_Approved"}, {32, "G_Internal"}, {128, "G_Scene"}, {256, "G_Freeleech75"},
	{512, "G_Freeleech25"}, {2048, "Nuked"},
}

// ValidIndexerFlags reports whether v only has known bits.
func ValidIndexerFlags(v int) bool {
	all := 0
	for _, f := range IndexerFlags {
		all |= f.ID
	}
	return v >= 0 && v&^all == 0
}
