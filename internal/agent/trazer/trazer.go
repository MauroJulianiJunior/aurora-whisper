// Package trazer traz os dados do Agent PORTÁTIL (o bin\ de desenvolvimento,
// com tudo ao lado do .exe) para o Agent INSTALADO (%LOCALAPPDATA%\AuroraWhisper).
//
// # Por que existe
//
// Quem usava o bin\ e instalou o Setup por cima viu o Agent instalado abrir uma
// base nova e vazia, com outro dono fixo, e achou que tinha perdido tudo. Os
// dados continuavam intactos no bin\. A ADR-018 dizia "migrar é manual" (decisão
// 11); o Mauro mudou isso em 31-dez-2026: o próprio instalador traz os dados.
//
// # Quem chama
//
// O Setup roda, já instalado e antes do "Abrir agora", o executável do Agent com
// --trazer-dados-do-portatil (cmd/agent/trazer.go). Toda a lógica está aqui,
// testada no Linux com dublês do registro, do cofre e da instância única. O
// Inno só chama e lê o código de saída.
//
// # Como acha o portátil (só estes dois sinais valem)
//
//   - (a) o valor HKCU\...\Run\AuroraWhisper aponta para um executável FORA da
//     pasta instalada, e a pasta dele tem um historico.db;
//   - (b) não há (a), a base instalada não tem NENHUM ditado nem nota criado
//     NESTE aparelho, e existe <CaminhoPadrao>\historico.db com pelo menos um
//     ditado ou nota (CaminhoPadrao é o bin\ padrão do projeto).
//
// Não há outro. Sem sinal, não faz nada e sai com sucesso.
//
// "Criado neste aparelho": ditado com device_id nulo e origem que não nasceu na
// nuvem (web, android); nota sem server_version, isto é, que a nuvem nunca
// confirmou. Ditado e nota que desceram de outro aparelho pelo sync não contam.
// Limite conhecido: a nota não tem coluna de origem, e uma nota criada aqui que
// já subiu é indistinguível de uma que desceu; nesse caso a base é vista como
// "sem uso", e a troca continua protegida pela cópia com data.
//
// # O que garante
//
//   - Agent aberto: recusa sem mexer em nada (segura o mutex enquanto trabalha).
//   - O bin\ nunca é aberto pelo SQLite nem alterado: o banco é COPIADO como
//     arquivo para uma pasta de preparo e só a cópia é aberta.
//   - O banco novo é um VACUUM INTO da cópia (um arquivo completo, sem -wal),
//     conferido com PRAGMA integrity_check, e entra por rename.
//   - Nada é apagado: o que existe no destino e é substituído (banco e seus
//     arquivos laterais, dicionário, imagens) é renomeado para
//     <nome>.antes-da-copia-AAAAMMDD-HHMMSS... ANTES da troca. Falha no meio
//     desfaz os renames.
//   - Idempotente: grava portatil-trazido.json na pasta de dados; com ele, rodar
//     de novo não copia nada (só termina um passo que ficou pendente).
//   - Nuvem: AuroraWhisper/nuvem-portatil passa para AuroraWhisper/nuvem
//     (grava, confere lendo de volta, e só então apaga o portátil).
//   - Início com o Windows: se o Run apontava para o portátil, passa a apontar
//     para o instalado, sem tocar no StartupApproved.
//
// O log não leva caminho nem conteúdo.
package trazer

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/autostart"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/chaves"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/nuvem"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/pastas"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/storage"
)

// Nomes que o pacote usa. Os de arquivo do Agent são conferidos contra o
// cmd/agent por um teste de lá.
const (
	// NomeDaMarca é o registro de que a cópia foi feita, na pasta de dados.
	NomeDaMarca = "portatil-trazido.json"
	// MarcaDaCopia vai no nome do que foi substituído: <nome>.antes-da-copia-<hora>.
	MarcaDaCopia = ".antes-da-copia-"

	NomeDoDicionario = "dicionario.json"
	NomeDasImagens   = "notas-imagens"

	// SinalRun e SinalPadrao dizem como o portátil foi achado.
	SinalRun    = "run"
	SinalPadrao = "padrao"

	// Estados dos passos da nuvem e do início com o Windows.
	PassoFeito      = "feito"
	PassoNaoHavia   = "nao-havia"
	PassoPendente   = "pendente"
	PassoSubstituiu = "substituiu"

	formatoDaHora = "20060102-150405"
)

// Situacao é o que a rodada fez.
type Situacao string

const (
	// NadaAFazer: nenhum sinal valeu (ou o portátil não tem o que trazer).
	NadaAFazer Situacao = "nada"
	// Trouxe: copiou nesta rodada.
	Trouxe Situacao = "trouxe"
	// JaFeito: a cópia já existia (marca gravada); nada foi copiado.
	JaFeito Situacao = "ja-feito"
	// NaoCopiou: achou o portátil, mas a regra mandou não copiar (Motivo diz
	// por quê). Nada foi tocado.
	NaoCopiou Situacao = "nao-copiou"

	// MotivoUsoProprio: a base instalada tem uso próprio demais para ser
	// trocada pela do bin\ padrão (sinal b).
	MotivoUsoProprio = "uso-proprio"
	// LimiteDeProprios é o máximo de itens próprios (ditados e notas criados
	// neste aparelho) que a base instalada pode ter para o sinal (b) ainda a
	// trocar, e mesmo assim só se o portátil tiver mais.
	LimiteDeProprios = 20
)

var (
	// ErrAgentAberto: há um Agent rodando; nada foi tocado.
	ErrAgentAberto = errors.New("trazer: o Aurora Whisper está aberto")
	// ErrBancoInvalido: o banco do portátil não passou na conferência.
	ErrBancoInvalido = errors.New("trazer: o banco do portátil não passou na conferência")
	// ErrConfig: faltou algo em Config.
	ErrConfig = errors.New("trazer: configuração incompleta")
)

// RegistroDoWindows é o que o pacote usa do registro: só o valor Run.
type RegistroDoWindows interface {
	// LerRun devolve o valor HKCU\...\Run\AuroraWhisper.
	LerRun() (valor string, existe bool, err error)
	// GravarRun troca SÓ esse valor (o StartupApproved não é tocado).
	GravarRun(valor string) error
}

// Config é tudo o que Executar pede de fora. Não há valor padrão: um teste que
// esquecesse uma função não pode tocar no sistema de verdade.
type Config struct {
	// Dados é %LOCALAPPDATA%\AuroraWhisper (já existe).
	Dados string
	// ExeInstalado é o executável do Agent instalado (o que está rodando isto).
	ExeInstalado string
	// CaminhoPadrao é a pasta bin\ padrão do projeto (sinal b).
	CaminhoPadrao string

	Registro RegistroDoWindows
	Cofre    chaves.Cofre
	// Instancia toma o mutex do Agent e devolve quem o solta; ErrAgentAberto se
	// houver outro Agent.
	Instancia func() (liberar func(), err error)
	Agora     func() time.Time
	Log       *slog.Logger
}

// Resultado é o que o Setup mostra. Só contagens e rótulos.
type Resultado struct {
	Situacao Situacao
	Sinal    string
	// Ditados e Notas: os ativos (fora da lixeira) do banco trazido.
	Ditados, Notas int
	// Nuvem e Inicio: o estado desses passos (Passo*).
	Nuvem, Inicio string
	// Motivo: por que NaoCopiou.
	Motivo string
	// SemMarca: a cópia foi feita, mas não consegui gravar o registro dela.
	SemMarca bool
}

// Pendente diz se algum passo ficou por fazer (a cópia foi feita).
func (r Resultado) Pendente() bool {
	return r.Nuvem == PassoPendente || r.Inicio == PassoPendente || r.SemMarca
}

// Marca é o conteúdo de portatil-trazido.json. Sem caminho: o nome da pasta
// leva o do usuário do Windows.
type Marca struct {
	Sinal   string `json:"sinal"`
	Pasta   string `json:"pasta"` // só o nome da última pasta (ex.: "bin")
	Em      string `json:"em"`
	Sha256  string `json:"sha256_do_banco"`
	Ditados int    `json:"ditados"`
	Notas   int    `json:"notas"`
	Nuvem   string `json:"nuvem"`
	Inicio  string `json:"inicio"`
}

// Ganchos dos testes (export_test.go): o rename do sistema e a espera por ele.
var (
	renomearArquivo  = os.Rename
	esperaDeRenomear = 5 * time.Second
	passoDeRenomear  = 250 * time.Millisecond
)

// Executar faz a rodada inteira. Erro devolvido = nada foi trocado (ou foi
// desfeito); a exceção são os passos pendentes, que vão em Resultado.
func Executar(ctx context.Context, cfg Config) (Resultado, error) {
	if cfg.Dados == "" || cfg.ExeInstalado == "" || cfg.Registro == nil || cfg.Cofre == nil ||
		cfg.Instancia == nil || cfg.Agora == nil || cfg.Log == nil {
		return Resultado{}, ErrConfig
	}
	liberar, err := cfg.Instancia()
	if err != nil {
		return Resultado{}, err
	}
	if liberar != nil {
		defer liberar()
	}

	limparSobras(cfg)

	if marca, ok, err := lerMarca(cfg.Dados); err != nil {
		return Resultado{}, err
	} else if ok {
		return terminarPendencias(cfg, marca)
	}

	origem, sinal, propriosInstalados, err := acharPortatil(ctx, cfg)
	if err != nil {
		return Resultado{}, err
	}
	if origem == "" {
		cfg.Log.Info("trazer: nenhum Aurora Whisper portátil para trazer")
		return Resultado{Situacao: NadaAFazer}, nil
	}
	if mesmaPasta(origem, cfg.Dados) {
		return Resultado{Situacao: NadaAFazer}, nil
	}
	cfg.Log.Info("trazer: achei um portátil", "sinal", sinal)

	hora := cfg.Agora().Format(formatoDaHora)
	preparo := filepath.Join(cfg.Dados, ".trazer-"+hora)
	if err := os.RemoveAll(preparo); err != nil {
		return Resultado{}, fmt.Errorf("trazer: limpando a pasta de preparo: %w", semCaminho(err))
	}
	if err := os.Mkdir(preparo, 0o700); err != nil {
		return Resultado{}, fmt.Errorf("trazer: criando a pasta de preparo: %w", semCaminho(err))
	}
	// A pasta de preparo é nossa (acabou de ser criada aqui) e sai no fim,
	// com o que sobrar dela.
	defer os.RemoveAll(preparo)

	pronto, err := prepararBanco(ctx, filepath.Join(origem, pastas.BancoDoHistorico), preparo)
	if err != nil {
		cfg.Log.Warn("trazer: o banco do portátil não foi aceito; nada foi alterado", "err", err)
		return Resultado{}, err
	}
	if pronto.todosDitados+pronto.todasNotas == 0 {
		// (a) com um banco sem nada: não há o que trazer, e trocar a base
		// instalada por uma vazia só criaria confusão.
		cfg.Log.Info("trazer: o banco do portátil não tem ditado nem nota; nada a trazer")
		return Resultado{Situacao: NadaAFazer}, nil
	}
	// O sinal (b) só troca uma base com pouco uso próprio, e só se o portátil
	// tiver mais: o dev com o instalado de uso real e um bin\ de teste não é tocado.
	if sinal == SinalPadrao && propriosInstalados > 0 &&
		(propriosInstalados > LimiteDeProprios || pronto.proprios <= propriosInstalados) {
		cfg.Log.Info("trazer: achei o portátil padrão, mas a base instalada tem uso próprio; nada foi alterado",
			"itens_proprios_instalado", propriosInstalados, "itens_proprios_portatil", pronto.proprios)
		return Resultado{Situacao: NaoCopiou, Sinal: sinal, Motivo: MotivoUsoProprio}, nil
	}
	if err := prepararArquivos(origem, preparo, cfg.Dados); err != nil {
		return Resultado{}, err
	}
	if err := trocar(cfg.Dados, preparo, hora, cfg.Log); err != nil {
		cfg.Log.Warn("trazer: a troca falhou; o que foi movido voltou ao lugar", "err", err)
		return Resultado{}, err
	}

	marca := Marca{
		Sinal: sinal, Pasta: filepath.Base(origem), Em: cfg.Agora().UTC().Format(time.RFC3339),
		Sha256: pronto.sha256, Ditados: pronto.ditados, Notas: pronto.notas,
		Nuvem: PassoPendente, Inicio: PassoPendente,
	}
	// A troca já foi feita: um registro que não grava NÃO faz disso uma falha.
	// Segue com a nuvem e o início, e tenta o registro de novo no fim.
	semMarca := false
	if err := gravarMarca(cfg.Dados, marca); err != nil {
		cfg.Log.Warn("trazer: não consegui gravar o registro da cópia; sigo com a nuvem e o início", "err", err)
		semMarca = true
	}
	cfg.Log.Info("trazer: banco, dicionário e imagens trazidos", "ditados", pronto.ditados, "notas", pronto.notas)

	marca.Nuvem = passoDaNuvem(cfg)
	if sinal == SinalRun {
		marca.Inicio = passoDoInicio(cfg)
	} else {
		marca.Inicio = PassoNaoHavia
	}
	if err := gravarMarca(cfg.Dados, marca); err != nil {
		cfg.Log.Warn("trazer: não consegui atualizar o registro da cópia", "err", err)
	} else {
		semMarca = false
	}
	return Resultado{Situacao: Trouxe, Sinal: sinal, Ditados: pronto.ditados, Notas: pronto.notas,
		Nuvem: marca.Nuvem, Inicio: marca.Inicio, SemMarca: semMarca}, nil
}

// limparSobras tira as pastas .trazer-* que uma queda deixou em Dados: cada
// uma tem uma cópia do banco do portátil. Só pasta de verdade (nem link, nem
// arquivo).
func limparSobras(cfg Config) {
	ents, err := os.ReadDir(cfg.Dados)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), ".trazer-") {
			continue
		}
		if err := os.RemoveAll(filepath.Join(cfg.Dados, e.Name())); err != nil {
			cfg.Log.Warn("trazer: não consegui limpar a sobra de uma rodada anterior", "err", semCaminho(err))
			continue
		}
		cfg.Log.Info("trazer: limpei a sobra de uma rodada anterior")
	}
}

// semCaminho tira o caminho de um erro do sistema de arquivos (ele leva o nome
// de usuário do Windows, que não vai para log nem para a tela) e deixa só o
// motivo. O erro do rename (os.LinkError) leva os dois caminhos.
func semCaminho(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err
	}
	return err
}

// renomear é o os.Rename que tenta de novo, por pouco tempo, quando o Windows
// devolve acesso negado ou violação de compartilhamento (um antivírus olhando
// o arquivo), como o robustio do Go.
func renomear(de, para string) error {
	limite := time.Now().Add(esperaDeRenomear)
	for {
		err := renomearArquivo(de, para)
		if err == nil || !renomearTransitorio(err) || !time.Now().Before(limite) {
			return err
		}
		time.Sleep(passoDeRenomear)
	}
}

func renomearTransitorio(err error) bool {
	return errors.Is(err, fs.ErrPermission) || violacaoDeCompartilhamento(err)
}

// terminarPendencias é a rodada com a cópia já feita: não copia nada; só
// refaz um passo (nuvem, início) que ficou pendente.
func terminarPendencias(cfg Config, m Marca) (Resultado, error) {
	r := Resultado{Situacao: JaFeito, Sinal: m.Sinal, Ditados: m.Ditados, Notas: m.Notas, Nuvem: m.Nuvem, Inicio: m.Inicio}
	if m.Nuvem != PassoPendente && m.Inicio != PassoPendente {
		cfg.Log.Info("trazer: a cópia do portátil já foi feita; nada a fazer")
		return r, nil
	}
	if m.Nuvem == PassoPendente {
		m.Nuvem = passoDaNuvem(cfg)
	}
	if m.Inicio == PassoPendente {
		m.Inicio = passoDoInicio(cfg)
	}
	r.Nuvem, r.Inicio = m.Nuvem, m.Inicio
	if err := gravarMarca(cfg.Dados, m); err != nil {
		cfg.Log.Warn("trazer: não consegui atualizar o registro da cópia", "err", err)
	}
	return r, nil
}

// ---------------------------------------------------------------------------
// Achar o portátil
// ---------------------------------------------------------------------------

// acharPortatil devolve a pasta do portátil, o sinal e, no sinal (b), quantos
// itens próprios a base instalada tem; ou "" se nenhum sinal vale.
func acharPortatil(ctx context.Context, cfg Config) (string, string, int, error) {
	valor, existe, err := cfg.Registro.LerRun()
	if err != nil {
		return "", "", 0, fmt.Errorf("trazer: lendo o início com o Windows: %w", semCaminho(err))
	}
	if existe {
		if exe := executavelDoRun(valor); exe != "" {
			pasta := filepath.Dir(exe)
			if !mesmaPasta(pasta, filepath.Dir(cfg.ExeInstalado)) && ehArquivo(filepath.Join(pasta, pastas.BancoDoHistorico)) {
				return pasta, SinalRun, 0, nil
			}
		}
	}

	// (b) só sem (a).
	if cfg.CaminhoPadrao == "" || !ehArquivo(filepath.Join(cfg.CaminhoPadrao, pastas.BancoDoHistorico)) {
		return "", "", 0, nil
	}
	proprios, err := propriosDaBaseInstalada(ctx, filepath.Join(cfg.Dados, pastas.BancoDoHistorico))
	if err != nil {
		return "", "", 0, fmt.Errorf("trazer: não consegui conferir a base instalada: %w", semCaminho(err))
	}
	return cfg.CaminhoPadrao, SinalPadrao, proprios, nil
}

// executavelDoRun tira as aspas do valor Run e devolve o caminho do executável.
func executavelDoRun(valor string) string {
	v := strings.TrimSpace(valor)
	if v == "" {
		return ""
	}
	if v[0] == '"' {
		if i := strings.IndexByte(v[1:], '"'); i >= 0 {
			return v[1 : 1+i]
		}
		return strings.Trim(v, `"`)
	}
	return v
}

func mesmaPasta(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func ehArquivo(caminho string) bool {
	info, err := os.Stat(caminho)
	return err == nil && info.Mode().IsRegular()
}

// ---------------------------------------------------------------------------
// Banco
// ---------------------------------------------------------------------------

const (
	sqlDitadosAtivos = `SELECT COUNT(*) FROM local_transcriptions WHERE deleted_at IS NULL`
	sqlDitadosTodos  = `SELECT COUNT(*) FROM local_transcriptions`
	sqlNotasAtivas   = `SELECT COUNT(*) FROM local_notes WHERE deleted_at IS NULL`
	sqlNotasTodas    = `SELECT COUNT(*) FROM local_notes`
	// "Criado neste aparelho": a regra de storage.nasceuAquiSQL, e nota que a
	// nuvem nunca confirmou.
	sqlDitadosDaqui = `SELECT COUNT(*) FROM local_transcriptions WHERE device_id IS NULL AND source_platform NOT IN ('` +
		storage.PlataformaWeb + `', '` + storage.PlataformaAndroid + `')`
	sqlNotasDaqui = `SELECT COUNT(*) FROM local_notes WHERE server_version IS NULL`
)

func abrirBanco(caminho string, somenteLeitura bool) (*sql.DB, error) {
	dsn := caminho
	if somenteLeitura {
		dsn += "?_pragma=query_only(1)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// contar roda um COUNT. Tabela que não existe (banco ainda sem a migration) é zero.
func contar(ctx context.Context, db *sql.DB, consulta string) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, consulta).Scan(&n)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

// propriosDaBaseInstalada conta os itens (ditados e notas) criados NESTE
// aparelho na base instalada. Sem arquivo, zero.
func propriosDaBaseInstalada(ctx context.Context, caminho string) (int, error) {
	if !ehArquivo(caminho) {
		return 0, nil
	}
	db, err := abrirBanco(caminho, true)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	if err := conferirIntegridade(ctx, db); err != nil {
		return 0, err
	}
	return contarProprios(ctx, db)
}

func contarProprios(ctx context.Context, db *sql.DB) (int, error) {
	d, err := contar(ctx, db, sqlDitadosDaqui)
	if err != nil {
		return 0, err
	}
	n, err := contar(ctx, db, sqlNotasDaqui)
	if err != nil {
		return 0, err
	}
	return d + n, nil
}

func conferirIntegridade(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBancoInvalido, err)
	}
	defer rows.Close()
	var linhas []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return fmt.Errorf("%w: %v", ErrBancoInvalido, err)
		}
		linhas = append(linhas, s)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrBancoInvalido, err)
	}
	if len(linhas) != 1 || linhas[0] != "ok" {
		return fmt.Errorf("%w: integrity_check não devolveu ok", ErrBancoInvalido)
	}
	return nil
}

type bancoPronto struct {
	sha256                   string
	ditados, notas           int // ativos
	todosDitados, todasNotas int
	proprios                 int // criados neste aparelho
}

// prepararBanco copia o banco (e o -wal ou -journal, se houver) para preparo,
// confere a cópia, e faz dela um VACUUM INTO preparo\historico.db, conferido de
// novo. O original nunca é aberto pelo SQLite.
func prepararBanco(ctx context.Context, origem, preparo string) (bancoPronto, error) {
	var pronto bancoPronto
	copia := filepath.Join(preparo, "origem.db")
	if err := copiarArquivo(origem, copia); err != nil {
		return pronto, fmt.Errorf("trazer: copiando o banco: %w", semCaminho(err))
	}
	for _, lateral := range []string{"-wal", "-journal"} {
		if ehArquivo(origem + lateral) {
			if err := copiarArquivo(origem+lateral, copia+lateral); err != nil {
				return pronto, fmt.Errorf("trazer: copiando o banco: %w", semCaminho(err))
			}
		}
	}
	db, err := abrirBanco(copia, false)
	if err != nil {
		return pronto, fmt.Errorf("%w: %v", ErrBancoInvalido, err)
	}
	if err := conferirIntegridade(ctx, db); err != nil {
		db.Close()
		return pronto, err
	}
	final := filepath.Join(preparo, pastas.BancoDoHistorico)
	if _, err := db.ExecContext(ctx, `VACUUM INTO '`+strings.ReplaceAll(final, `'`, `''`)+`'`); err != nil {
		db.Close()
		return pronto, fmt.Errorf("%w: %v", ErrBancoInvalido, err)
	}
	db.Close()

	novo, err := abrirBanco(final, false)
	if err != nil {
		return pronto, fmt.Errorf("%w: %v", ErrBancoInvalido, err)
	}
	if err := conferirIntegridade(ctx, novo); err != nil {
		novo.Close()
		return pronto, err
	}
	for _, c := range []struct {
		dest *int
		sql  string
	}{
		{&pronto.ditados, sqlDitadosAtivos}, {&pronto.notas, sqlNotasAtivas},
		{&pronto.todosDitados, sqlDitadosTodos}, {&pronto.todasNotas, sqlNotasTodas},
	} {
		if *c.dest, err = contar(ctx, novo, c.sql); err != nil {
			novo.Close()
			return pronto, fmt.Errorf("%w: %v", ErrBancoInvalido, err)
		}
	}
	if pronto.proprios, err = contarProprios(ctx, novo); err != nil {
		novo.Close()
		return pronto, fmt.Errorf("%w: %v", ErrBancoInvalido, err)
	}
	if err := novo.Close(); err != nil {
		return pronto, fmt.Errorf("%w: %v", ErrBancoInvalido, err)
	}
	// Os arquivos de trabalho da cópia saem; só o banco novo segue.
	for _, f := range []string{"", "-wal", "-shm", "-journal"} {
		os.Remove(copia + f)
	}
	for _, f := range []string{"-wal", "-shm", "-journal"} {
		os.Remove(final + f)
	}
	if pronto.sha256, err = hashDoArquivo(final); err != nil {
		return pronto, err
	}
	return pronto, nil
}

// ---------------------------------------------------------------------------
// Arquivos
// ---------------------------------------------------------------------------

// ehCopiaAntes: historico.db.antes-<algo>.db, as cópias de segurança do Agent
// (do dono, da nuvem, dos 6 meses) que ficam ao lado do banco.
func ehCopiaAntes(nome string) bool {
	return strings.HasPrefix(nome, pastas.BancoDoHistorico+".antes-") && strings.HasSuffix(nome, ".db")
}

// prepararArquivos copia para preparo o dicionário, as imagens das notas e as
// cópias de segurança do banco. Os logs não entram.
func prepararArquivos(origem, preparo, dados string) error {
	if ehArquivo(filepath.Join(origem, NomeDoDicionario)) {
		if err := copiarArquivo(filepath.Join(origem, NomeDoDicionario), filepath.Join(preparo, NomeDoDicionario)); err != nil {
			return fmt.Errorf("trazer: copiando o dicionário: %w", semCaminho(err))
		}
	}
	imgs := filepath.Join(preparo, NomeDasImagens)
	if err := os.Mkdir(imgs, 0o700); err != nil {
		return fmt.Errorf("trazer: preparando as imagens: %w", semCaminho(err))
	}
	if entradas, err := os.ReadDir(filepath.Join(origem, NomeDasImagens)); err == nil {
		for _, e := range entradas {
			// Só arquivo comum, e não o temporário de uma gravação que não terminou.
			if !e.Type().IsRegular() || strings.HasSuffix(e.Name(), ".tmp") || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if err := copiarArquivo(filepath.Join(origem, NomeDasImagens, e.Name()), filepath.Join(imgs, e.Name())); err != nil {
				return fmt.Errorf("trazer: copiando as imagens: %w", semCaminho(err))
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("trazer: lendo as imagens: %w", semCaminho(err))
	}
	copias := filepath.Join(preparo, "copias")
	if err := os.Mkdir(copias, 0o700); err != nil {
		return fmt.Errorf("trazer: preparando as cópias do banco: %w", semCaminho(err))
	}
	entradas, err := os.ReadDir(origem)
	if err != nil {
		return fmt.Errorf("trazer: lendo a pasta do portátil: %w", semCaminho(err))
	}
	for _, e := range entradas {
		if !e.Type().IsRegular() || !ehCopiaAntes(e.Name()) {
			continue
		}
		// Nunca sobrescreve uma cópia que o destino já tenha com esse nome.
		if _, err := os.Lstat(filepath.Join(dados, e.Name())); err == nil {
			continue
		}
		if err := copiarArquivo(filepath.Join(origem, e.Name()), filepath.Join(copias, e.Name())); err != nil {
			return fmt.Errorf("trazer: copiando as cópias do banco: %w", semCaminho(err))
		}
	}
	return nil
}

func copiarArquivo(de, para string) (err error) {
	in, err := os.Open(de)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(para, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
	}()
	if _, err = io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func hashDoArquivo(caminho string) (string, error) {
	f, err := os.Open(caminho)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// trocar põe o que está em preparo na pasta de dados. O que o destino já tem e
// vai ser substituído é renomeado ANTES (<nome>.antes-da-copia-<hora>...). Se
// qualquer rename falhar, desfaz tudo na ordem inversa.
func trocar(dados, preparo, hora string, log *slog.Logger) (err error) {
	var desfazer []func()
	defer func() {
		if err != nil {
			for i := len(desfazer) - 1; i >= 0; i-- {
				desfazer[i]()
			}
		}
	}()
	mover := func(de, para string) error {
		if err := renomear(de, para); err != nil {
			return err
		}
		desfazer = append(desfazer, func() {
			if err := renomear(para, de); err != nil {
				log.Warn("trazer: não consegui desfazer um rename; o que foi guardado continua com o nome da cópia com data",
					"err", semCaminho(err))
			}
		})
		return nil
	}
	// guardarComo renomeia nome (se existe) para destino, os dois na pasta de dados.
	guardarComo := func(nome, destino string) error {
		atual := filepath.Join(dados, nome)
		if _, err := os.Lstat(atual); errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		return mover(atual, filepath.Join(dados, destino))
	}
	guardar := func(nome, sufixo string) error { return guardarComo(nome, nome+MarcaDaCopia+hora+sufixo) }
	banco := pastas.BancoDoHistorico
	// O banco e os arquivos laterais dele: um -journal esquecido ao lado do
	// banco NOVO seria desfeito sobre ele ao abrir. Cada lateral vai para o nome
	// que o SQLite procura ao lado da CÓPIA (<cópia>-journal, -wal, -shm): um
	// -journal quente fora desse par deixaria a cópia com a gravação pela metade,
	// e um -wal fora dele, sem o que ainda não passou para o banco.
	copiaDoBanco := banco + MarcaDaCopia + hora + ".db"
	if err = guardarComo(banco, copiaDoBanco); err != nil {
		return fmt.Errorf("trazer: guardando o banco da base instalada: %w", semCaminho(err))
	}
	for _, lateral := range []string{"-journal", "-wal", "-shm"} {
		if err = guardarComo(banco+lateral, copiaDoBanco+lateral); err != nil {
			return fmt.Errorf("trazer: guardando o banco da base instalada: %w", semCaminho(err))
		}
	}
	temDicionario := ehArquivo(filepath.Join(preparo, NomeDoDicionario))
	if temDicionario {
		if err = guardar(NomeDoDicionario, ".json"); err != nil {
			return fmt.Errorf("trazer: guardando o dicionário da base instalada: %w", semCaminho(err))
		}
	}
	if err = guardar(NomeDasImagens, ""); err != nil {
		return fmt.Errorf("trazer: guardando as imagens da base instalada: %w", semCaminho(err))
	}

	if err = mover(filepath.Join(preparo, banco), filepath.Join(dados, banco)); err != nil {
		return fmt.Errorf("trazer: pondo o banco no lugar: %w", semCaminho(err))
	}
	if temDicionario {
		if err = mover(filepath.Join(preparo, NomeDoDicionario), filepath.Join(dados, NomeDoDicionario)); err != nil {
			return fmt.Errorf("trazer: pondo o dicionário no lugar: %w", semCaminho(err))
		}
	}
	if err = mover(filepath.Join(preparo, NomeDasImagens), filepath.Join(dados, NomeDasImagens)); err != nil {
		return fmt.Errorf("trazer: pondo as imagens no lugar: %w", semCaminho(err))
	}
	copias, _ := os.ReadDir(filepath.Join(preparo, "copias"))
	for _, c := range copias {
		if err = mover(filepath.Join(preparo, "copias", c.Name()), filepath.Join(dados, c.Name())); err != nil {
			return fmt.Errorf("trazer: pondo as cópias do banco no lugar: %w", semCaminho(err))
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// A marca
// ---------------------------------------------------------------------------

func lerMarca(dados string) (Marca, bool, error) {
	b, err := os.ReadFile(filepath.Join(dados, NomeDaMarca))
	if errors.Is(err, fs.ErrNotExist) {
		return Marca{}, false, nil
	}
	if err != nil {
		return Marca{}, false, fmt.Errorf("trazer: lendo o registro da cópia: %w", semCaminho(err))
	}
	var m Marca
	if err := json.Unmarshal(b, &m); err != nil {
		// Um registro ilegível conta como "já feito": melhor não copiar de novo
		// por cima do que o Agent gravou depois.
		return Marca{Nuvem: PassoFeito, Inicio: PassoFeito}, true, nil
	}
	return m, true, nil
}

func gravarMarca(dados string, m Marca) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dados, NomeDaMarca+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return fmt.Errorf("trazer: gravando o registro da cópia: %w", semCaminho(err))
	}
	if err := renomear(tmp, filepath.Join(dados, NomeDaMarca)); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("trazer: gravando o registro da cópia: %w", semCaminho(err))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Nuvem e início com o Windows
// ---------------------------------------------------------------------------

// passoDaNuvem move o token de nuvem-portatil para nuvem: grava o novo, lê de
// volta, e só então apaga o portátil. O banco trazido é o dono daquele
// aparelho na nuvem; dois Agents com o mesmo token e filas diferentes são o
// caso que a ADR-019 proíbe. As chaves do Polish não são tocadas.
func passoDaNuvem(cfg Config) string {
	token, err := cfg.Cofre.Ler(nuvem.NomeNoCofrePortatil)
	if errors.Is(err, chaves.ErrAusente) {
		return PassoNaoHavia
	}
	if err != nil {
		cfg.Log.Warn("trazer: não consegui ler o token do portátil no Gerenciador de Credenciais", "err", err)
		return PassoPendente
	}
	anterior, errAnt := cfg.Cofre.Ler(nuvem.NomeNoCofreInstalado)
	havia := errAnt == nil
	if errAnt != nil && !errors.Is(errAnt, chaves.ErrAusente) {
		cfg.Log.Warn("trazer: não consegui ler o token instalado no Gerenciador de Credenciais", "err", errAnt)
		return PassoPendente
	}
	desfazer := func() {
		if havia {
			_ = cfg.Cofre.Gravar(nuvem.NomeNoCofreInstalado, anterior)
		} else {
			_ = cfg.Cofre.Apagar(nuvem.NomeNoCofreInstalado)
		}
	}
	if err := cfg.Cofre.Gravar(nuvem.NomeNoCofreInstalado, token); err != nil {
		// Nada de "restaurar" o antigo: ele não casa com o banco trazido. O
		// do portátil fica onde está, e o passo fica pendente.
		cfg.Log.Warn("trazer: não consegui gravar o token no alvo instalado; o do portátil ficou onde estava", "err", err)
		return PassoPendente
	}
	lido, err := cfg.Cofre.Ler(nuvem.NomeNoCofreInstalado)
	if err != nil || lido != token {
		cfg.Log.Warn("trazer: o token gravado não confere; o do portátil ficou onde estava")
		desfazer()
		return PassoPendente
	}
	if err := cfg.Cofre.Apagar(nuvem.NomeNoCofrePortatil); err != nil {
		cfg.Log.Warn("trazer: o token foi copiado, mas não consegui apagar o do portátil", "err", err)
		return PassoPendente
	}
	if havia && anterior != token {
		cfg.Log.Info("trazer: o token da nuvem do instalado foi substituído pelo do portátil")
		return PassoSubstituiu
	}
	cfg.Log.Info("trazer: o token da nuvem passou do portátil para o instalado")
	return PassoFeito
}

// passoDoInicio reaponta o Run para o executável instalado, se ele ainda
// aponta para fora da pasta instalada. O StartupApproved não é tocado.
func passoDoInicio(cfg Config) string {
	valor, existe, err := cfg.Registro.LerRun()
	if err != nil {
		cfg.Log.Warn("trazer: não consegui ler o início com o Windows", "err", err)
		return PassoPendente
	}
	if !existe {
		return PassoNaoHavia
	}
	if autostart.Aponta(valor, cfg.ExeInstalado) {
		return PassoFeito
	}
	if err := cfg.Registro.GravarRun(autostart.ComandoPara(cfg.ExeInstalado)); err != nil {
		cfg.Log.Warn("trazer: não consegui apontar o início com o Windows para o instalado", "err", err)
		return PassoPendente
	}
	cfg.Log.Info("trazer: o início com o Windows agora aponta para o instalado")
	return PassoFeito
}
