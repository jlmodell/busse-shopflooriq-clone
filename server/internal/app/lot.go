package app

import (
	"regexp"
	"strconv"
	"strings"
)

// lotRe mirrors importer.ParseLot (kept here so app doesn't import importer).
var lotRe = regexp.MustCompile(`^\s*(.+?)-([A-Za-z]?\d{5,})-(\d+)\s*([A-Za-z]*)\s*$`)

func parseLot(s string) (item, lot string, qty int, unit string) {
	m := lotRe.FindStringSubmatch(s)
	if m == nil {
		return "", "", 0, ""
	}
	q, _ := strconv.Atoi(m[3])
	return strings.ToUpper(m[1]), strings.ToUpper(m[2]), q, strings.ToUpper(m[4])
}
