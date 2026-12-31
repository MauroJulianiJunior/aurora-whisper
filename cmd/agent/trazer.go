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
	saidaTrazerNaoCopiou = 13 // achou o portátil, mas a regra mandou não copiar (nada foi tocado)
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

// dependenciasDoTrazer é o que o subcomando pede ao sistema; os testes trocam.
type dependenciasDoTrazer struct {
	Instancia  func() (func(), error)
	Executavel func() (string, error)
	Pastas     func() (pastas.Pastas, error)
	AbrirLog   func(pastas.Pastas) func()
	Executar   func(context.Context, trazer.Config) (trazer.Resultado, error)
}

func executarTrazer(arquivoDoResultado string) int {
	return rodarTrazer(dependenciasDoTrazer{
		Instancia:  tomarInstanciaParaTrazer,
		Executavel: os.Executable,
		Pastas:     func() (pastas.Pastas, error) { return resolverPastas(pastas.Sistema()) },
		AbrirLog:   func(pp pastas.Pastas) func() { return configurarLog(pp, perfilDoUsuario()) },
		Executar:   trazer.Executar,
	}, arquivoDoResultado)
}

// rodarTrazer toma o mutex do Agent ANTES de qualquer outra coisa (inclusive de
// resolver as pastas e de abrir, e possivelmente girar, o agent.log): com um
// Agent aberto, recusa sem ter tocado em nada, e nenhum Agent abre enquanto isto
// trabalha.
func rodarTrazer(d dependenciasDoTrazer, arquivoDoResultado string) int {
	liberar, err := d.Instancia()
	if err != nil {
		return saidaTrazerRecusou
	}
	defer liberar()
	exe, err := d.Executavel()
	if err != nil {
		return saidaTrazerRecusou
	}
	pp, err := d.Pastas()
	if err != nil {
		return saidaTrazerRecusou
	}
	fecharLog := d.AbrirLog(pp)
	defer fecharLog()
	log := slog.Default()
	if pp.Modo() != pastas.ModoLocalAppData {
		// Rodado de um bin\: os dados dele SÃO a pasta do executável, e não há
		// "instalado" para onde trazer.
		log.Warn("trazer: só roda no Agent instalado; nada foi feito", "dados", string(pp.Modo()))
		return saidaTrazerRecusou
	}
	r, err := d.Executar(context.Background(), trazer.Config{
		Dados:         pp.Dados(),
		ExeInstalado:  exe,
		CaminhoPadrao: caminhoPadraoDoPortatil,
		Registro:      registroDoAgent{},
		Cofre:         chaves.NovoGerenciador(),
		// O mutex já está nas nossas mãos (acima).
		Instancia: func() (func(), error) { return func() {}, nil },
		Agora:     time.Now,
		Log:       log,
	})
	codigo := codigoDeSaidaDoTrazer(r, err)
	if err != nil {
		// O erro já vem sem caminho (internal/agent/trazer).
		log.Warn("trazer: não foi possível trazer os dados do portátil; nada foi apagado", "err", err)
	}
	if codigo == saidaTrazerTrouxe || codigo == saidaTrazerPendencia {
		if arquivoDoResultado != "" {
			texto := fmt.Sprintf("trouxe\n%d\n%d\n", r.Ditados, r.Notas)
			if err := os.WriteFile(arquivoDoResultado, []byte(texto), 0o600); err != nil {
				log.Warn("trazer: não consegui gravar o arquivo do resultado")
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
	case r.Situacao == trazer.NaoCopiou:
		return saidaTrazerNaoCopiou
	case r.Situacao == trazer.Trouxe && r.Pendente():
		return saidaTrazerPendencia
	case r.Situacao == trazer.Trouxe:
		return saidaTrazerTrouxe
	default:
		return saidaTrazerNada
	}
}
