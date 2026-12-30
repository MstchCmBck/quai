package idfm

import "strings"

const (
	stifLinePrefix = "STIF:Line::"
	stifSuffix     = ":"
)

func wrapStopArea(id string) string {
	return "STIF:StopArea:SP:" + id + ":"
}

func unwrapLineRef(ref string) string {
	trimed := strings.TrimPrefix(ref, stifLinePrefix)
	trimed = strings.TrimSuffix(trimed, stifSuffix)
	return trimed
}
