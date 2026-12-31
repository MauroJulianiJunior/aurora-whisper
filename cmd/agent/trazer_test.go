package main

import (
	"context"
	"errors"
	"testing"

	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/autostart"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/pastas"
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
		{"achou e não copiou", trazer.Resultado{Situacao: trazer.NaoCopiou, Motivo: trazer.MotivoUsoProprio}, nil, saidaTrazerNaoCopiou},
		{"trouxe sem o registro", trazer.Resultado{Situacao: trazer.Trouxe, SemMarca: true}, nil, saidaTrazerPendencia},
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

// O mutex do Agent é tomado ANTES de resolver as pastas e de abrir (e talvez
// girar) o agent.log; com um Agent aberto, nada disso acontece.
func TestRodarTrazerTomaOMutexAntesDeTudo(t *testing.T) {
	var ordem []string
	d := func(instancia func() (func(), error)) dependenciasDoTrazer {
		return dependenciasDoTrazer{
			Instancia:  func() (func(), error) { ordem = append(ordem, "instancia"); return instancia() },
			Executavel: func() (string, error) { ordem = append(ordem, "exe"); return `C:\x\a.exe`, nil },
			Pastas:     func() (pastas.Pastas, error) { ordem = append(ordem, "pastas"); return pastas.Pastas{}, nil },
			AbrirLog:   func(pastas.Pastas) func() { ordem = append(ordem, "log"); return func() {} },
			Executar: func(context.Context, trazer.Config) (trazer.Resultado, error) {
				ordem = append(ordem, "executar")
				return trazer.Resultado{}, nil
			},
		}
	}
	t.Run("aberto: sai sem tocar em pasta nem em log", func(t *testing.T) {
		ordem = nil
		got := rodarTrazer(d(func() (func(), error) { return nil, trazer.ErrAgentAberto }), "")
		if got != saidaTrazerRecusou {
			t.Errorf("código %d", got)
		}
		if len(ordem) != 1 || ordem[0] != "instancia" {
			t.Errorf("ordem = %v, queria só a instância", ordem)
		}
	})
	t.Run("livre: instância, depois pastas e log", func(t *testing.T) {
		ordem = nil
		liberou := false
		rodarTrazer(d(func() (func(), error) { return func() { liberou = true }, nil }), "")
		if len(ordem) < 3 || ordem[0] != "instancia" {
			t.Errorf("ordem = %v", ordem)
		}
		for i, o := range ordem {
			if (o == "pastas" || o == "log") && i == 0 {
				t.Errorf("%s antes da instância", o)
			}
		}
		if !liberou {
			t.Error("o mutex não foi solto")
		}
	})
}
