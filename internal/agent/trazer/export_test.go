package trazer

import "time"

// FixarRenomear troca o rename do sistema e a espera por ele, e devolve quem
// restaura. Só os testes usam.
func FixarRenomear(f func(de, para string) error, total, passo time.Duration) func() {
	a, b, c := renomearArquivo, esperaDeRenomear, passoDeRenomear
	renomearArquivo, esperaDeRenomear, passoDeRenomear = f, total, passo
	return func() { renomearArquivo, esperaDeRenomear, passoDeRenomear = a, b, c }
}
