package idfm

import "strings"

const (
	stifLinePrefix = "STIF:Line::"
	stifSuffix     = ":"
)

func wrapStopArea(id string) string {
	return "STIF:StopArea:SP:" + id + ":"
}

func wrapLineRef(ref string) string {
	return stifLinePrefix + ref + stifSuffix
}

func unwrapLineRef(ref string) string {
	trimed := strings.TrimPrefix(ref, stifLinePrefix)
	trimed = strings.TrimSuffix(trimed, stifSuffix)
	return trimed
}

func unwrapStopPointRef(ref string) string {
	trimed := strings.TrimPrefix(ref, "STIF:StopPoint:Q:")
	trimed = strings.TrimSuffix(trimed, ":")
	return trimed
}
