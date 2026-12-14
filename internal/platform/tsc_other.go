//go:build !amd64

package platform

const haveTSC = false

func readTSC() uint64 { return 0 }
