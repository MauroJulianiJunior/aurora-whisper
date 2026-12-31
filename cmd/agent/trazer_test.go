package main

import (
	"errors"
	"testing"

	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/autostart"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/trazer"
)

func TestCodigoDeSaidaDoTrazer(t *testing.T) {
	casos := []struct {
		nome string
		r    trazer.Resultado
		err  error
		quer int
	}{
		{"nada", trazer.Resultado{Situacao: trazer.NadaAFazer}, nil, saidaTrazerNada},
		{"já feito", trazer.Resultado{Situacao: trazer.JaFeito}, nil, saidaTrazerNada},
		{"trouxe", trazer.Resultado{Situacao: trazer.Trouxe, Nuvem: trazer.PassoFeito, Inicio: trazer.PassoNaoHavia}, nil, saidaTrazerTrouxe},
		{"trouxe com a nuvem pendente", trazer.Resultado{Situacao: trazer.Trouxe, Nuvem: trazer.PassoPendente}, nil, saidaTrazerPendencia},
		{"trouxe com o início pendente", trazer.Resultado{Situacao: trazer.Trouxe, Inicio: trazer.PassoPendente}, nil, saidaTrazerPendencia},
		{"agent aberto", trazer.Resultado{}, trazer.ErrAgentAberto, saidaTrazerRecusou},
		{"banco inválido", trazer.Resultado{}, errors.New("x"), saidaTrazerRecusou},
	}
	for _, c := range casos {
		if got := codigoDeSaidaDoTrazer(c.r, c.err); got != c.quer {
			t.Errorf("%s: código %d, quer %d", c.nome, got, c.quer)
		}
	}
}

func TestSubcomandoSoReconheceAFlagDoTrazer(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"--outra"}, {"x", flagTrazerDados}} {
		if _, ok := subcomando(args); ok {
			t.Errorf("subcomando(%v) reconheceu o que não devia", args)
		}
	}
}

// Os nomes que o pacote trazer repete têm de ser os do Agent.
func TestNomesDoTrazerSaoOsDoAgent(t *testing.T) {
	if trazer.NomeDoDicionario != nomeDicionario {
		t.Errorf("dicionário: %q != %q", trazer.NomeDoDicionario, nomeDicionario)
	}
	if trazer.NomeDasImagens != nomeImagensDasNotas {
		t.Errorf("imagens: %q != %q", trazer.NomeDasImagens, nomeImagensDasNotas)
	}
	if nomeDoRunDoAgent != autostart.NomeDoValor {
		t.Errorf("valor Run: %q != %q", nomeDoRunDoAgent, autostart.NomeDoValor)
	}
}
