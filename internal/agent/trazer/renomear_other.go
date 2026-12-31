//go:build !windows

package trazer

func violacaoDeCompartilhamento(error) bool { return false }
