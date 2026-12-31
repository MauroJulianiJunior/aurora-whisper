package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/autostart"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/chaves"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/instancia"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/pastas"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/trazer"
)

// O subcomando que o Setup roda para trazer os dados do Agent portátil (o bin\
// de desenvolvimento) para o instalado (ADR-018, decisão 11, mudada pelo Mauro
// em 31-dez-2026):
//
//	aurora-whisper-agent.exe --trazer-dados-do-portatil [--resultado=<arquivo>]
//
// Não abre bandeja, hook, microfone nem servidor de voz: só resolve as pastas,
// toma o mutex do Agent, chama trazer.Executar e sai. Toda a lógica está em
// internal/agent/trazer. O Inno só lê o código de saída e, se pedido, o arquivo
// do resultado (três linhas: "trouxe", os ditados e as notas).
const (
	flagTrazerDados  = "--trazer-dados-do-portatil"
	prefixoResultado = "--resultado="
	nomeDoRunDoAgent = "AuroraWhisper" // o valor Run (autostart.NomeDoValor)

	// caminhoPadraoDoPortatil é o bin\ padrão do projeto, o sinal (b).
	caminhoPadraoDoPortatil = `C:\Desenvolvimento\aurora-whisper\bin`
)

// Os códigos de saída do subcomando (o .iss os repete, e um teste confere).
const (
	saidaTrazerNada      = 0  // nada a fazer, ou já feito
	saidaTrazerTrouxe    = 10 // trouxe os dados
	saidaTrazerRecusou   = 11 // recusou ou falhou; nada foi apagado
	saidaTrazerPendencia = 12 // trouxe os dados, mas a nuvem ou o início ficou por fazer
)

// registroDoAgent liga trazer.RegistroDoWindows ao pacote autostart.
type registroDoAgent struct{}

func (registroDoAgent) LerRun() (string, bool, error) { return autostart.ValorDoRun() }
func (registroDoAgent) GravarRun(valor string) error  { return autostart.TrocarValorDoRun(valor) }

// subcomando devolve o código de saída e true se args pede um subcomando.
func subcomando(args []string) (int, bool) {
	if len(args) == 0 || args[0] != flagTrazerDados {
		return 0, false
	}
	var resultado string
	for _, a := range args[1:] {
		if v, ok := strings.CutPrefix(a, prefixoResultado); ok {
			resultado = v
		}
	}
	return executarTrazer(resultado), true
}

func executarTrazer(arquivoDoResultado string) int {
	exe, err := os.Executable()
	if err != nil {
		return saidaTrazerRecusou
	}
	pp, err := resolverPastas(pastas.Sistema())
	if err != nil {
		return saidaTrazerRecusou
	}
	fecharLog := configurarLog(pp, perfilDoUsuario())
	defer fecharLog()
	log := slog.Default()
	if pp.Modo() != pastas.ModoLocalAppData {
		// Rodado de um bin\: os dados dele SÃO a pasta do executável, e não há
		// "instalado" para onde trazer.
		log.Warn("trazer: só roda no Agent instalado; nada foi feito", "dados", string(pp.Modo()))
		return saidaTrazerRecusou
	}
	r, err := trazer.Executar(context.Background(), trazer.Config{
		Dados:         pp.Dados(),
		ExeInstalado:  exe,
		CaminhoPadrao: caminhoPadraoDoPortatil,
		Registro:      registroDoAgent{},
		Cofre:         chaves.NovoGerenciador(),
		Instancia:     tomarInstanciaParaTrazer,
		Agora:         time.Now,
		Log:           log,
	})
	codigo := codigoDeSaidaDoTrazer(r, err)
	if err != nil {
		log.Warn("trazer: não foi possível trazer os dados do portátil; nada foi apagado", "err", err)
	}
	if codigo == saidaTrazerTrouxe || codigo == saidaTrazerPendencia {
		if arquivoDoResultado != "" {
			texto := fmt.Sprintf("trouxe\n%d\n%d\n", r.Ditados, r.Notas)
			if err := os.WriteFile(arquivoDoResultado, []byte(texto), 0o600); err != nil {
				log.Warn("trazer: não consegui gravar o arquivo do resultado", "err", err)
			}
		}
	}
	return codigo
}

// tomarInstanciaParaTrazer segura o mutex do Agent enquanto o subcomando
// trabalha: nenhum Agent abre no meio, e, se há um aberto, recusa.
func tomarInstanciaParaTrazer() (func(), error) {
	liberar, err := instancia.Garantir(instancia.NomeDoAgent)
	if errors.Is(err, instancia.ErrJaRodando) {
		return nil, trazer.ErrAgentAberto
	}
	if err != nil {
		return nil, fmt.Errorf("trazer: não consegui tomar a instância única: %w", err)
	}
	return liberar, nil
}

// codigoDeSaidaDoTrazer é o código que o Setup lê.
func codigoDeSaidaDoTrazer(r trazer.Resultado, err error) int {
	switch {
	case err != nil:
		return saidaTrazerRecusou
	case r.Situacao == trazer.Trouxe && r.Pendente():
		return saidaTrazerPendencia
	case r.Situacao == trazer.Trouxe:
		return saidaTrazerTrouxe
	default:
		return saidaTrazerNada
	}
}
