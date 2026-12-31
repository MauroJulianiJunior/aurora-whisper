//go:build windows

package trazer

import (
	"errors"
	"syscall"
)

// errorSharingViolation é o ERROR_SHARING_VIOLATION do Windows: outro processo
// (o antivírus, o indexador) está com o arquivo aberto.
const errorSharingViolation syscall.Errno = 32

func violacaoDeCompartilhamento(err error) bool {
	return errors.Is(err, errorSharingViolation)
}
