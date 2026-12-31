package trazer_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/autostart"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/chaves"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/trazer"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/trazer/semente"
)

const (
	tokenPortatil = "tok-portatil-AAAA1111"
	tokenAntigo   = "tok-instalado-BBBB2222"
	horaFixa      = "20261231-120000"
)

// registroFalso é o registro do Windows em memória.
type registroFalso struct {
	valor       string
	existe      bool
	gravados    []string
	falhaGravar bool
}

func (r *registroFalso) LerRun() (string, bool, error) { return r.valor, r.existe, nil }
func (r *registroFalso) GravarRun(v string) error {
	if r.falhaGravar {
		return errors.New("registro recusou")
	}
	r.gravados = append(r.gravados, v)
	r.valor, r.existe = v, true
	return nil
}

// cofreFalso é a Memoria com defeitos opcionais.
type cofreFalso struct {
	*chaves.Memoria
	corromperInstalado   bool // Gravar("nuvem") guarda outro valor
	falharInstalado      bool // Gravar("nuvem") dá erro
	falharApagarPortatil bool
	gravacoesDoInstalado int
}

func (c *cofreFalso) Gravar(p, v string) error {
	if p == "nuvem" {
		c.gravacoesDoInstalado++
	}
	if p == "nuvem" && c.falharInstalado {
		return errors.New("cofre recusou")
	}
	if p == "nuvem" && c.corromperInstalado {
		c.corromperInstalado = false // só a primeira gravação sai errada
		return c.Memoria.Gravar(p, v+"-corrompido")
	}
	return c.Memoria.Gravar(p, v)
}
func (c *cofreFalso) Apagar(p string) error {
	if p == "nuvem-portatil" && c.falharApagarPortatil {
		return errors.New("cofre não apagou")
	}
	return c.Memoria.Apagar(p)
}

type cenario struct {
	t        *testing.T
	raiz     string
	dados    string
	programa string
	exe      string
	bin      string
	registro *registroFalso
	cofre    *cofreFalso
	aberto   bool
	log      *bytes.Buffer
}

func escrever(t *testing.T, caminho, conteudo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(caminho), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caminho, []byte(conteudo), 0o600); err != nil {
		t.Fatal(err)
	}
}

// novo monta: um portátil completo em bin, e uma base instalada "vazia" (só
// o que desceu da nuvem), como a que a 0.1.4 cria.
func novo(t *testing.T) *cenario {
	t.Helper()
	raiz := t.TempDir()
	c := &cenario{t: t, raiz: raiz, dados: filepath.Join(raiz, "AuroraWhisper"), programa: filepath.Join(raiz, "Programs", "Aurora Whisper"),
		bin: filepath.Join(raiz, "dev", "bin"), registro: &registroFalso{}, log: &bytes.Buffer{}}
	c.cofre = &cofreFalso{Memoria: chaves.NovaMemoria()}
	c.exe = filepath.Join(c.programa, "aurora-whisper-agent.exe")
	escrever(t, c.exe, "instalado")
	for _, d := range []string{c.dados, c.bin} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	// O portátil: 2 ditados daqui (um na lixeira), 1 nota daqui, 1 imagem.
	if err := semente.Criar(ctx, semente.Caminho(c.bin), semente.Banco{
		Ditados: []semente.Ditado{{ID: "p1", Texto: "um"}, {ID: "p2", Texto: "dois"}, {ID: "p3", Texto: "tres", Lixeira: true}},
		Notas:   []semente.Nota{{ID: "pn1", Titulo: "nota do portatil"}},
		Imagem:  "img1", Marca: "portatil", Preferencia: "P-TECLA",
	}); err != nil {
		t.Fatal(err)
	}
	escrever(t, filepath.Join(c.bin, "portatil"), "")
	escrever(t, filepath.Join(c.bin, "dicionario.json"), `{"termos":["portatil"]}`)
	escrever(t, filepath.Join(c.bin, "notas-imagens", "img1.jpg"), "JPEGDOPORTATIL")
	escrever(t, filepath.Join(c.bin, "notas-imagens", ".gravando-x-1.tmp"), "meio")
	escrever(t, filepath.Join(c.bin, "agent.log"), "LOG DO PORTATIL")
	escrever(t, filepath.Join(c.bin, "whisper-server.log"), "LOG DO SERVIDOR")
	escrever(t, filepath.Join(c.bin, "historico.db.antes-do-dono-20260101-000000.db"), "COPIA ANTIGA")
	escrever(t, filepath.Join(c.bin, "aurora-whisper-agent.exe"), "portatil-exe")
	// A base instalada "vazia": só o que veio de outro aparelho pelo sync.
	if err := semente.Criar(ctx, semente.Caminho(c.dados), semente.Banco{
		Ditados: []semente.Ditado{{ID: "n1", Aparelho: "dev-outro", Texto: "da nuvem"}, {ID: "n2", Aparelho: "dev-outro"}, {ID: "n3", Plataforma: "web"}, {ID: "n4", Plataforma: "android"}},
		Notas:   []semente.Nota{{ID: "nn1", Titulo: "desceu", Nuvem: true}},
		Marca:   "instalada", Preferencia: "I-TECLA",
	}); err != nil {
		t.Fatal(err)
	}
	escrever(t, filepath.Join(c.dados, "dicionario.json"), `{"termos":[]}`)
	escrever(t, filepath.Join(c.dados, "notas-imagens", "nuvem1.jpg"), "JPEGDANUVEM")
	escrever(t, filepath.Join(c.dados, "agent.log"), "LOG DO INSTALADO")
	return c
}

func (c *cenario) apontarRun() {
	c.registro.valor, c.registro.existe = autostart.ComandoPara(filepath.Join(c.bin, "aurora-whisper-agent.exe")), true
}

func (c *cenario) cfg() trazer.Config {
	return trazer.Config{
		Dados: c.dados, ExeInstalado: c.exe, CaminhoPadrao: c.bin,
		Registro: c.registro, Cofre: c.cofre,
		Instancia: func() (func(), error) {
			if c.aberto {
				return nil, trazer.ErrAgentAberto
			}
			return func() {}, nil
		},
		Agora: func() time.Time { return time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC) },
		Log:   slog.New(slog.NewTextHandler(c.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
}

func (c *cenario) executar() (trazer.Resultado, error) {
	return trazer.Executar(context.Background(), c.cfg())
}

// hashDaArvore: o conteúdo (e os nomes) de tudo em dir.
func hashDaArvore(t *testing.T, dir string) string {
	t.Helper()
	var linhas []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			linhas = append(linhas, "D "+rel)
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		linhas = append(linhas, "F "+rel+" "+hex.EncodeToString(h[:]))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(linhas)
	h := sha256.Sum256([]byte(strings.Join(linhas, "\n")))
	return hex.EncodeToString(h[:])
}

func (c *cenario) contagens(caminho string) semente.Contagens {
	c.t.Helper()
	got, err := semente.Ler(context.Background(), caminho)
	if err != nil {
		c.t.Fatal(err)
	}
	return got
}

func (c *cenario) lerArquivo(partes ...string) string {
	c.t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{c.dados}, partes...)...))
	if err != nil {
		c.t.Fatal(err)
	}
	return string(b)
}

func (c *cenario) copiasAntes() []string {
	c.t.Helper()
	ents, err := os.ReadDir(c.dados)
	if err != nil {
		c.t.Fatal(err)
	}
	var nomes []string
	for _, e := range ents {
		if strings.Contains(e.Name(), trazer.MarcaDaCopia) {
			nomes = append(nomes, e.Name())
		}
	}
	return nomes
}

func (c *cenario) semPreparoSobrando() {
	c.t.Helper()
	ents, _ := os.ReadDir(c.dados)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".trazer-") {
			c.t.Errorf("sobrou a pasta de preparo %s", e.Name())
		}
	}
}

// ---------------------------------------------------------------------------

func TestSinalRunTrazTudoEReaponta(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	if err := c.cofre.Gravar("nuvem-portatil", tokenPortatil); err != nil {
		t.Fatal(err)
	}
	if err := c.cofre.Gravar("openai", "sk-polish-1234"); err != nil {
		t.Fatal(err)
	}
	antes := hashDaArvore(t, c.bin)
	hashBancoAntigo, _ := os.ReadFile(semente.Caminho(c.dados))

	r, err := c.executar()
	if err != nil {
		t.Fatalf("Executar: %v", err)
	}
	if r.Situacao != trazer.Trouxe || r.Sinal != trazer.SinalRun {
		t.Fatalf("resultado = %+v", r)
	}
	if r.Ditados != 2 || r.Notas != 1 {
		t.Errorf("ditados/notas = %d/%d, quer 2/1 (os ativos)", r.Ditados, r.Notas)
	}
	// O banco trazido.
	got := c.contagens(semente.Caminho(c.dados))
	if got.Ditados != 3 || got.Notas != 1 || got.Imagens != 1 || got.Marca != "portatil" || got.Preferencia != "P-TECLA" || got.Integridade != "ok" {
		t.Errorf("banco instalado = %+v", got)
	}
	// Dicionário e imagens; sem o temporário e sem os logs.
	if c.lerArquivo("dicionario.json") != `{"termos":["portatil"]}` {
		t.Error("o dicionário não é o do portátil")
	}
	if c.lerArquivo("notas-imagens", "img1.jpg") != "JPEGDOPORTATIL" {
		t.Error("a imagem do portátil não veio")
	}
	if _, err := os.Stat(filepath.Join(c.dados, "notas-imagens", ".gravando-x-1.tmp")); err == nil {
		t.Error("o temporário de gravação veio junto")
	}
	if c.lerArquivo("agent.log") != "LOG DO INSTALADO" {
		t.Error("o log do instalado foi tocado")
	}
	if _, err := os.Stat(filepath.Join(c.dados, "whisper-server.log")); err == nil {
		t.Error("o log do servidor veio junto")
	}
	if _, err := os.Stat(filepath.Join(c.dados, "portatil")); err == nil {
		t.Error("o marcador do portátil veio junto")
	}
	if c.lerArquivo("historico.db.antes-do-dono-20260101-000000.db") != "COPIA ANTIGA" {
		t.Error("a cópia de segurança do portátil não veio")
	}
	// O que havia no destino está guardado, com data, ANTES da troca.
	reBanco := regexp.MustCompile(`^historico\.db\.antes-da-copia-` + horaFixa + `\.db$`)
	var achouBanco bool
	for _, n := range c.copiasAntes() {
		if reBanco.MatchString(n) {
			achouBanco = true
			if c.contagens(filepath.Join(c.dados, n)).Marca != "instalada" {
				t.Error("a cópia com data não é a base instalada antiga")
			}
			b, _ := os.ReadFile(filepath.Join(c.dados, n))
			if !bytes.Equal(b, hashBancoAntigo) {
				t.Error("a cópia da base antiga não é idêntica ao arquivo que havia")
			}
		}
	}
	if !achouBanco {
		t.Errorf("sem a cópia historico.db.antes-da-copia-%s.db; há %v", horaFixa, c.copiasAntes())
	}
	if c.lerArquivo("dicionario.json.antes-da-copia-"+horaFixa+".json") != `{"termos":[]}` {
		t.Error("o dicionário antigo não foi guardado")
	}
	if c.lerArquivo("notas-imagens.antes-da-copia-"+horaFixa, "nuvem1.jpg") != "JPEGDANUVEM" {
		t.Error("as imagens antigas não foram guardadas")
	}
	// O bin\ não mudou.
	if depois := hashDaArvore(t, c.bin); depois != antes {
		t.Error("o conteúdo do bin\\ mudou")
	}
	// Nuvem.
	if v, err := c.cofre.Ler("nuvem"); err != nil || v != tokenPortatil {
		t.Errorf("nuvem = %q, %v", v, err)
	}
	if _, err := c.cofre.Ler("nuvem-portatil"); !errors.Is(err, chaves.ErrAusente) {
		t.Errorf("nuvem-portatil devia ter sumido: %v", err)
	}
	if v, _ := c.cofre.Ler("openai"); v != "sk-polish-1234" {
		t.Error("a chave do Polish foi mexida")
	}
	if r.Nuvem != trazer.PassoFeito {
		t.Errorf("Nuvem = %q", r.Nuvem)
	}
	// Início com o Windows.
	if len(c.registro.gravados) != 1 || c.registro.gravados[0] != autostart.ComandoPara(c.exe) {
		t.Errorf("Run gravado = %v", c.registro.gravados)
	}
	// A marca: sem caminho, com o hash do banco copiado.
	var m trazer.Marca
	if err := json.Unmarshal([]byte(c.lerArquivo(trazer.NomeDaMarca)), &m); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(semente.Caminho(c.dados))
	h := sha256.Sum256(b)
	if m.Sha256 != hex.EncodeToString(h[:]) || m.Sinal != "run" || m.Pasta != "bin" || m.Ditados != 2 || m.Em == "" {
		t.Errorf("marca = %+v", m)
	}
	if strings.Contains(c.lerArquivo(trazer.NomeDaMarca), c.raiz) {
		t.Error("a marca leva caminho completo")
	}
	c.semPreparoSobrando()
	// O log não leva caminho nem token.
	for _, proibido := range []string{c.raiz, tokenPortatil, "sk-polish", "nota do portatil"} {
		if strings.Contains(c.log.String(), proibido) {
			t.Errorf("o log leva %q", proibido)
		}
	}
}

func TestSinalPadraoSemRunTrazETemUmaBaseSemUso(t *testing.T) {
	c := novo(t) // sem Run; a base instalada só tem o que desceu da nuvem
	r, err := c.executar()
	if err != nil || r.Situacao != trazer.Trouxe || r.Sinal != trazer.SinalPadrao {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if got := c.contagens(semente.Caminho(c.dados)); got.Marca != "portatil" {
		t.Errorf("banco = %+v", got)
	}
	if len(c.registro.gravados) != 0 {
		t.Errorf("sem Run, o registro não pode ser tocado: %v", c.registro.gravados)
	}
	if r.Inicio != trazer.PassoNaoHavia || r.Nuvem != trazer.PassoNaoHavia {
		t.Errorf("passos = %q, %q", r.Nuvem, r.Inicio)
	}
}

func TestSinalPadraoSemBaseInstaladaTambemTraz(t *testing.T) {
	c := novo(t)
	os.Remove(semente.Caminho(c.dados))
	r, err := c.executar()
	if err != nil || r.Situacao != trazer.Trouxe {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if len(c.copiasAntes()) == 0 {
		// só o dicionário e as imagens havia para guardar; o banco não existia.
		t.Fatal("devia ter guardado o dicionário e as imagens")
	}
}

// nProprios são n ditados criados neste aparelho.
func nProprios(prefixo string, n int) semente.Banco {
	var b semente.Banco
	for i := 0; i < n; i++ {
		b.Ditados = append(b.Ditados, semente.Ditado{ID: fmt.Sprintf("%s-%03d", prefixo, i), Texto: "proprio"})
	}
	return b
}

// O sinal (b) copia quando o portátil tem MAIS itens próprios que a base
// instalada e a instalada tem no máximo 20; senão, não toca em nada. O portátil
// do cenário tem 4 itens próprios (3 ditados e 1 nota).
func TestSinalPadraoUsoProprioDaBaseInstalada(t *testing.T) {
	casos := []struct {
		nome         string
		instalado    int // itens próprios na base instalada (além dos que desceram)
		portatilMais int // ditados próprios a acrescentar ao portátil (4 + isto)
		copia        bool
	}{
		{"um ditado só: copia, o portátil tem mais", 1, 0, true},
		{"dois ditados e o portátil com 4: copia", 2, 0, true},
		{"empate (4 e 4): não copia", 4, 0, false},
		{"o instalado tem mais (5 contra 4): não copia", 5, 0, false},
		{"20 contra 25: copia (o limite é 20 inclusive)", 20, 21, true},
		{"21 contra 40: não copia (passou de 20)", 21, 36, false},
		{"muito uso real contra o bin de teste", 300, 0, false},
	}
	for _, k := range casos {
		t.Run(k.nome, func(t *testing.T) {
			c := novo(t)
			if k.instalado > 0 {
				if err := semente.Acrescentar(context.Background(), semente.Caminho(c.dados), nProprios("inst", k.instalado)); err != nil {
					t.Fatal(err)
				}
			}
			if k.portatilMais > 0 {
				if err := semente.Acrescentar(context.Background(), semente.Caminho(c.bin), nProprios("port", k.portatilMais)); err != nil {
					t.Fatal(err)
				}
			}
			binAntes, antes := hashDaArvore(t, c.bin), hashDaArvore(t, c.dados)
			r, err := c.executar()
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if k.copia {
				if r.Situacao != trazer.Trouxe || r.Sinal != trazer.SinalPadrao {
					t.Fatalf("r = %+v, queria copiar", r)
				}
				if len(c.copiasAntes()) == 0 {
					t.Error("copiou sem a cópia de segurança de sempre")
				}
			} else {
				if r.Situacao != trazer.NaoCopiou || r.Motivo != trazer.MotivoUsoProprio {
					t.Fatalf("r = %+v, queria NaoCopiou/uso-proprio", r)
				}
				if hashDaArvore(t, c.dados) != antes {
					t.Error("a pasta de dados mudou")
				}
			}
			if hashDaArvore(t, c.bin) != binAntes {
				t.Error("o bin mudou")
			}
			c.semPreparoSobrando()
		})
	}
}

func TestSoOQueDesceuDeOutroAparelhoNaoContaComoUso(t *testing.T) {
	c := novo(t)
	// Mais ditados e notas que vieram pelo sync, de aparelhos, do celular e do app.
	if err := semente.Acrescentar(context.Background(), semente.Caminho(c.dados), semente.Banco{
		Ditados: []semente.Ditado{{ID: "z1", Aparelho: "dev-3"}, {ID: "z2", Plataforma: "web"}, {ID: "z3", Plataforma: "android", Lixeira: true}},
		Notas:   []semente.Nota{{ID: "zn", Nuvem: true}},
	}); err != nil {
		t.Fatal(err)
	}
	r, err := c.executar()
	if err != nil || r.Situacao != trazer.Trouxe || r.Sinal != trazer.SinalPadrao {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
}

func TestSinalPadraoSemOuComPortatilVazioNaoFazNada(t *testing.T) {
	t.Run("sem banco no caminho padrão", func(t *testing.T) {
		c := novo(t)
		os.Remove(semente.Caminho(c.bin))
		antes := hashDaArvore(t, c.dados)
		r, err := c.executar()
		if err != nil || r.Situacao != trazer.NadaAFazer || hashDaArvore(t, c.dados) != antes {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
	})
	t.Run("portátil sem ditado nem nota", func(t *testing.T) {
		c := novo(t)
		os.Remove(semente.Caminho(c.bin))
		if err := semente.Criar(context.Background(), semente.Caminho(c.bin), semente.Banco{Marca: "vazio"}); err != nil {
			t.Fatal(err)
		}
		antes := hashDaArvore(t, c.dados)
		r, err := c.executar()
		if err != nil || r.Situacao != trazer.NadaAFazer || hashDaArvore(t, c.dados) != antes {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
		c.semPreparoSobrando()
	})
}

func TestRunQueNaoValeNaoDaSinal(t *testing.T) {
	t.Run("aponta para o próprio instalado", func(t *testing.T) {
		c := novo(t)
		os.Remove(semente.Caminho(c.bin)) // sem (b) também
		c.registro.valor, c.registro.existe = autostart.ComandoPara(c.exe), true
		r, err := c.executar()
		if err != nil || r.Situacao != trazer.NadaAFazer || len(c.registro.gravados) != 0 {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
	})
	t.Run("aponta para fora, mas a pasta não tem historico.db, e o padrão também não", func(t *testing.T) {
		c := novo(t)
		os.Remove(semente.Caminho(c.bin))
		fora := filepath.Join(c.raiz, "outra")
		escrever(t, filepath.Join(fora, "x.exe"), "x")
		c.registro.valor, c.registro.existe = autostart.ComandoPara(filepath.Join(fora, "x.exe")), true
		r, err := c.executar()
		if err != nil || r.Situacao != trazer.NadaAFazer || len(c.registro.gravados) != 0 {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
	})
	t.Run("sem o valor Run e sem padrão", func(t *testing.T) {
		c := novo(t)
		c.cfgSemPadrao()
		r, err := c.executar()
		if err != nil || r.Situacao != trazer.NadaAFazer {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
	})
}

// cfgSemPadrao esvazia o caminho padrão apagando o banco dele.
func (c *cenario) cfgSemPadrao() { os.Remove(semente.Caminho(c.bin)) }

func TestRunValeMesmoComABaseInstaladaEmUso(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	if err := semente.Acrescentar(context.Background(), semente.Caminho(c.dados), semente.Banco{Ditados: []semente.Ditado{{ID: "meu", Texto: "ditado do instalado"}}}); err != nil {
		t.Fatal(err)
	}
	r, err := c.executar()
	if err != nil || r.Situacao != trazer.Trouxe || r.Sinal != trazer.SinalRun {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	// O que o instalado tinha está guardado, inclusive o ditado dele.
	var achou bool
	for _, n := range c.copiasAntes() {
		if strings.HasSuffix(n, ".db") && strings.HasPrefix(n, "historico.db.") {
			if got := c.contagens(filepath.Join(c.dados, n)); got.Ditados == 5 {
				achou = true
			}
		}
	}
	if !achou {
		t.Error("a base instalada com o ditado dela não foi guardada")
	}
}

func TestIdempotente(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	if _, err := c.executar(); err != nil {
		t.Fatal(err)
	}
	// O Agent instalado grava mais um ditado depois da cópia.
	if err := semente.Acrescentar(context.Background(), semente.Caminho(c.dados), semente.Banco{Ditados: []semente.Ditado{{ID: "depois", Texto: "depois"}}}); err != nil {
		t.Fatal(err)
	}
	// E o Run volta a apontar para fora (alguém religou no bin\).
	c.apontarRun()
	antes := hashDaArvore(t, c.dados)
	gravadosAntes := len(c.registro.gravados)
	r, err := c.executar()
	if err != nil || r.Situacao != trazer.JaFeito {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if hashDaArvore(t, c.dados) != antes {
		t.Error("a segunda rodada mexeu na pasta de dados")
	}
	if got := c.contagens(semente.Caminho(c.dados)); got.Ditados != 4 {
		t.Errorf("ditados = %d, quer 4 (os 3 do portátil + o novo)", got.Ditados)
	}
	if len(c.registro.gravados) != gravadosAntes {
		t.Error("a segunda rodada reapontou o Run")
	}
}

func TestMarcaIlegivelContaComoJaFeito(t *testing.T) {
	c := novo(t)
	escrever(t, filepath.Join(c.dados, trazer.NomeDaMarca), "{lixo")
	antes := hashDaArvore(t, c.dados)
	r, err := c.executar()
	if err != nil || r.Situacao != trazer.JaFeito || hashDaArvore(t, c.dados) != antes {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
}

func TestBancoCorrompidoNaOrigemRecusaSemMexer(t *testing.T) {
	corromper := map[string]func(t *testing.T, caminho string){
		"não é um banco": func(t *testing.T, caminho string) {
			escrever(t, caminho, strings.Repeat("isto não é um banco sqlite. ", 400))
		},
		"páginas do meio destruídas": func(t *testing.T, caminho string) {
			b, err := os.ReadFile(caminho)
			if err != nil {
				t.Fatal(err)
			}
			for i := 4096 * 3; i < len(b) && i < 4096*30; i++ {
				b[i] = 0xAB
			}
			if err := os.WriteFile(caminho, b, 0o600); err != nil {
				t.Fatal(err)
			}
		},
	}
	for nome, f := range corromper {
		t.Run(nome, func(t *testing.T) {
			c := novo(t)
			c.apontarRun()
			if err := c.cofre.Gravar("nuvem-portatil", tokenPortatil); err != nil {
				t.Fatal(err)
			}
			f(t, semente.Caminho(c.bin))
			binAntes, dadosAntes := hashDaArvore(t, c.bin), hashDaArvore(t, c.dados)
			runAntes := c.registro.valor
			_, err := c.executar()
			if !errors.Is(err, trazer.ErrBancoInvalido) {
				t.Fatalf("err = %v, quer ErrBancoInvalido", err)
			}
			if hashDaArvore(t, c.bin) != binAntes || hashDaArvore(t, c.dados) != dadosAntes {
				t.Error("algo mudou apesar da recusa")
			}
			if c.registro.valor != runAntes || len(c.registro.gravados) != 0 {
				t.Error("o Run foi mexido")
			}
			if v, _ := c.cofre.Ler("nuvem-portatil"); v != tokenPortatil {
				t.Error("o token do portátil foi mexido")
			}
			c.semPreparoSobrando()
		})
	}
}

func TestAgentAbertoRecusaSemMexer(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	if err := c.cofre.Gravar("nuvem-portatil", tokenPortatil); err != nil {
		t.Fatal(err)
	}
	c.aberto = true
	binAntes, dadosAntes := hashDaArvore(t, c.bin), hashDaArvore(t, c.dados)
	_, err := c.executar()
	if !errors.Is(err, trazer.ErrAgentAberto) {
		t.Fatalf("err = %v", err)
	}
	if hashDaArvore(t, c.bin) != binAntes || hashDaArvore(t, c.dados) != dadosAntes || len(c.registro.gravados) != 0 {
		t.Error("algo mudou com o Agent aberto")
	}
	if v, _ := c.cofre.Ler("nuvem-portatil"); v != tokenPortatil {
		t.Error("o token foi mexido")
	}
}

func TestInstanciaSoltaNoFim(t *testing.T) {
	c := novo(t)
	cfg := c.cfg()
	soltou := false
	cfg.Instancia = func() (func(), error) { return func() { soltou = true }, nil }
	if _, err := trazer.Executar(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if !soltou {
		t.Error("a instância não foi solta")
	}
}

func TestConfigIncompletaRecusa(t *testing.T) {
	cfg := novo(t).cfg()
	cfg.Cofre = nil
	if _, err := trazer.Executar(context.Background(), cfg); !errors.Is(err, trazer.ErrConfig) {
		t.Fatalf("err = %v", err)
	}
}

// ---- A nuvem ---------------------------------------------------------------

func TestTokenSemPortatilNaoMexeNoInstalado(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	if err := c.cofre.Gravar("nuvem", tokenAntigo); err != nil {
		t.Fatal(err)
	}
	r, err := c.executar()
	if err != nil || r.Nuvem != trazer.PassoNaoHavia {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if v, _ := c.cofre.Ler("nuvem"); v != tokenAntigo {
		t.Error("o token instalado foi mexido sem haver o do portátil")
	}
}

func TestTokenDoPortatilSubstituiOInstaladoSemMostrarNoLog(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	_ = c.cofre.Gravar("nuvem", tokenAntigo)
	_ = c.cofre.Gravar("nuvem-portatil", tokenPortatil)
	r, err := c.executar()
	if err != nil || r.Nuvem != trazer.PassoSubstituiu {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if v, _ := c.cofre.Ler("nuvem"); v != tokenPortatil {
		t.Error("o token instalado não foi substituído")
	}
	if !strings.Contains(c.log.String(), "substitu") {
		t.Error("a substituição não ficou no log")
	}
	for _, s := range []string{tokenAntigo, tokenPortatil} {
		if strings.Contains(c.log.String(), s) {
			t.Errorf("o log mostra um token")
		}
	}
}

func TestTokenSoSaiDoPortatilDepoisDeConferido(t *testing.T) {
	t.Run("a gravação guarda outro valor", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		c.cofre.corromperInstalado = true
		_ = c.cofre.Memoria.Gravar("nuvem", tokenAntigo)
		_ = c.cofre.Memoria.Gravar("nuvem-portatil", tokenPortatil)
		r, err := c.executar()
		if err != nil || r.Nuvem != trazer.PassoPendente || !r.Pendente() {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
		if v, _ := c.cofre.Ler("nuvem-portatil"); v != tokenPortatil {
			t.Error("o token do portátil foi apagado sem conferência")
		}
		if v, _ := c.cofre.Ler("nuvem"); v != tokenAntigo {
			t.Errorf("o token instalado não voltou ao que era: %q", v)
		}
	})
	t.Run("a gravação falha, e não havia token instalado", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		c.cofre.falharInstalado = true
		_ = c.cofre.Memoria.Gravar("nuvem-portatil", tokenPortatil)
		r, _ := c.executar()
		if r.Nuvem != trazer.PassoPendente {
			t.Fatalf("r = %+v", r)
		}
		if v, _ := c.cofre.Ler("nuvem-portatil"); v != tokenPortatil {
			t.Error("o token do portátil foi apagado")
		}
		if _, err := c.cofre.Ler("nuvem"); !errors.Is(err, chaves.ErrAusente) {
			t.Error("sobrou um token instalado")
		}
		// Os dados vieram mesmo assim.
		if got := c.contagens(semente.Caminho(c.dados)); got.Marca != "portatil" {
			t.Error("os dados não vieram")
		}
	})
	t.Run("o pendente termina na rodada seguinte, sem copiar de novo", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		c.cofre.falharApagarPortatil = true
		_ = c.cofre.Memoria.Gravar("nuvem-portatil", tokenPortatil)
		r, _ := c.executar()
		if r.Nuvem != trazer.PassoPendente {
			t.Fatalf("r = %+v", r)
		}
		c.cofre.falharApagarPortatil = false
		if err := semente.Acrescentar(context.Background(), semente.Caminho(c.dados), semente.Banco{Ditados: []semente.Ditado{{ID: "depois"}}}); err != nil {
			t.Fatal(err)
		}
		r, err := c.executar()
		if err != nil || r.Situacao != trazer.JaFeito || r.Nuvem != trazer.PassoFeito {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
		if _, err := c.cofre.Ler("nuvem-portatil"); !errors.Is(err, chaves.ErrAusente) {
			t.Error("o token do portátil devia ter sido apagado")
		}
		if got := c.contagens(semente.Caminho(c.dados)); got.Ditados != 4 {
			t.Error("a segunda rodada copiou de novo")
		}
	})
}

// ---- O início com o Windows ------------------------------------------------

func TestRunReapontadoSoQuandoApontavaParaOPortatil(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	r, err := c.executar()
	if err != nil || r.Inicio != trazer.PassoFeito {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if got := c.registro.gravados; len(got) != 1 || got[0] != `"`+c.exe+`"` {
		t.Errorf("Run = %v", got)
	}
}

func TestRunQueNaoSeConseguiuGravarFicaPendente(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	c.registro.falhaGravar = true
	r, err := c.executar()
	if err != nil || r.Inicio != trazer.PassoPendente || r.Situacao != trazer.Trouxe {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	c.registro.falhaGravar = false
	r, err = c.executar()
	if err != nil || r.Situacao != trazer.JaFeito || r.Inicio != trazer.PassoFeito || len(c.registro.gravados) != 1 {
		t.Fatalf("r = %+v, err = %v, gravados = %v", r, err, c.registro.gravados)
	}
}

// ---- A troca é atômica e desfaz ----------------------------------------------

func TestFalhaNaTrocaDesfazOQueFoiMovido(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	// O destino do backup do dicionário é uma pasta cheia: o rename falha DEPOIS
	// de o banco antigo já ter sido guardado.
	escrever(t, filepath.Join(c.dados, "dicionario.json.antes-da-copia-"+horaFixa+".json", "ocupado"), "x")
	antes := hashDaArvore(t, c.dados)
	_, err := c.executar()
	if err == nil {
		t.Fatal("devia falhar")
	}
	if hashDaArvore(t, c.dados) != antes {
		t.Error("a falha deixou a pasta de dados diferente do que era")
	}
	if c.contagens(semente.Caminho(c.dados)).Marca != "instalada" {
		t.Error("a base instalada não voltou")
	}
	c.semPreparoSobrando()
}

func TestSemDicionarioNoPortatilOInstaladoFica(t *testing.T) {
	c := novo(t)
	os.Remove(filepath.Join(c.bin, "dicionario.json"))
	if _, err := c.executar(); err != nil {
		t.Fatal(err)
	}
	if c.lerArquivo("dicionario.json") != `{"termos":[]}` {
		t.Error("o dicionário instalado foi trocado sem haver outro")
	}
}

func TestCopiaDeSegurancaDoDestinoNuncaESobrescrita(t *testing.T) {
	c := novo(t)
	escrever(t, filepath.Join(c.dados, "historico.db.antes-do-dono-20260101-000000.db"), "DO DESTINO")
	if _, err := c.executar(); err != nil {
		t.Fatal(err)
	}
	if c.lerArquivo("historico.db.antes-do-dono-20260101-000000.db") != "DO DESTINO" {
		t.Error("a cópia do destino foi sobrescrita")
	}
}

func TestHistoricoLateralDoDestinoVaiJuntoComOBanco(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	escrever(t, filepath.Join(c.dados, "historico.db-journal"), "JOURNAL ESQUECIDO")
	if _, err := c.executar(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.dados, "historico.db-journal")); err == nil {
		t.Error("um -journal esquecido ficou ao lado do banco novo")
	}
	var achou bool
	for _, n := range c.copiasAntes() {
		if strings.HasSuffix(n, "-journal") {
			achou = true
		}
	}
	if !achou {
		t.Error("o -journal foi apagado em vez de guardado")
	}
}

// deixarJournalQuente deixa o banco como o Agent o deixaria se morresse no meio
// de uma gravação grande: o arquivo já com páginas da transação que não terminou
// e o -journal QUENTE ao lado, com o que desfaz essas páginas.
func deixarJournalQuente(t *testing.T, banco string) {
	t.Helper()
	ctx := context.Background()
	db, err := sql.Open("sqlite", banco)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Um cache mínimo força o SQLite a gravar no arquivo antes do commit.
	if _, err := conn.ExecContext(ctx, `PRAGMA cache_size = 1`); err != nil {
		t.Fatal(err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Primeiro muda páginas que JÁ existem (a marca e os ditados que havia);
	// depois grava o bastante para o cache mínimo as despejar no arquivo.
	if _, err := tx.ExecContext(ctx, `UPDATE instalacao SET valor = 'no-meio' WHERE nome = 'semente'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_transcriptions`); err != nil {
		t.Fatal(err)
	}
	grande := strings.Repeat("x", 3000)
	for i := 0; i < 200; i++ {
		if _, err := tx.ExecContext(ctx, `INSERT INTO local_transcriptions
			(id, user_id, source_platform, raw_text, final_text, mode, asr_provider, status, created_at, updated_at)
			VALUES (?, 'u1', 'windows', ?, ?, 'normal', 'local', 'inserted', '2026-12-30T10:00:00Z', '2026-12-30T10:00:00Z')`,
			fmt.Sprintf("meio-%d", i), grande, grande); err != nil {
			t.Fatal(err)
		}
	}
	// O retrato no meio da transação: é o que fica no disco quando o processo morre.
	arquivo, err := os.ReadFile(banco)
	if err != nil {
		t.Fatal(err)
	}
	journal, err := os.ReadFile(banco + "-journal")
	if err != nil {
		t.Fatalf("a transação não abriu o -journal: %v", err)
	}
	_ = tx.Rollback()
	_ = conn.Close()
	_ = db.Close()
	if err := os.WriteFile(banco, arquivo, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(banco+"-journal", journal, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Um -journal QUENTE da base instalada (o Agent morreu no meio de uma gravação)
// tem de ir para o nome que o SQLite procura ao lado da cópia com data
// (<cópia>-journal). Com outro nome, quem abrir a cópia vê a gravação pela
// metade, e não a base que havia: a cópia "guardada" estaria estragada.
func TestJournalQuenteDaBaseInstaladaFicaComACopia(t *testing.T) {
	c := novo(t)
	c.apontarRun() // o sinal (a): a base instalada não é aberta antes da troca
	banco := semente.Caminho(c.dados)
	limpo, err := os.ReadFile(banco)
	if err != nil {
		t.Fatal(err)
	}
	deixarJournalQuente(t, banco)
	meio, err := os.ReadFile(banco)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(meio, limpo) {
		t.Fatal("precondição: a transação não chegou ao arquivo do banco; o teste não provaria nada")
	}
	// Precondição: o arquivo do banco SEM o -journal não é a base que havia
	// (senão o par do -journal não faria diferença e o teste não provaria nada).
	sozinho := filepath.Join(t.TempDir(), "sozinho.db")
	if err := os.WriteFile(sozinho, meio, 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := semente.Ler(context.Background(), sozinho); err == nil && s.Integridade == "ok" && s.Ditados == 4 && s.Marca == "instalada" {
		t.Fatalf("precondição: sem o -journal o banco já parece íntegro (%+v); o teste não provaria nada", s)
	}

	if _, err := c.executar(); err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(c.dados, nomeDoBanco+trazer.MarcaDaCopia+horaFixa+".db")
	if _, err := os.Stat(copia + "-journal"); err != nil {
		t.Errorf("o -journal não ficou ao lado da cópia com o nome que o SQLite procura: %v", err)
	}
	// Abrir a cópia (como a pessoa faria para recuperá-la) desfaz a gravação
	// pela metade só se o -journal estiver no par certo.
	got := c.contagens(copia)
	if got.Integridade != "ok" || got.Ditados != 4 || got.Notas != 1 || got.Marca != "instalada" {
		t.Errorf("a cópia da base instalada não é a base que havia: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(c.dados, nomeDoBanco+"-journal")); err == nil {
		t.Error("um -journal ficou ao lado do banco novo")
	}
}

const nomeDoBanco = "historico.db"

// ---- Renames: tentar de novo com espera curta -------------------------------

func TestRenameTransitorioTentaDeNovo(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	falhas := 0
	restaura := trazer.FixarRenomear(func(de, para string) error {
		if falhas < 3 { // o antivírus segurando o arquivo
			falhas++
			return &os.LinkError{Op: "rename", Old: de, New: para, Err: fs.ErrPermission}
		}
		return os.Rename(de, para)
	}, 2*time.Second, time.Millisecond)
	defer restaura()
	r, err := c.executar()
	if err != nil || r.Situacao != trazer.Trouxe {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if falhas != 3 {
		t.Errorf("falhou %d vezes, esperava 3 tentativas perdidas", falhas)
	}
	if c.contagens(semente.Caminho(c.dados)).Marca != "portatil" {
		t.Error("a base do portátil não entrou")
	}
}

func TestRenameQueNuncaDeixaParaDesfazERegistraSeODesfazerFalha(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	antes := hashDaArvore(t, c.dados)
	chamadas := 0
	restaura := trazer.FixarRenomear(func(de, para string) error {
		chamadas++
		if chamadas <= 1 { // a primeira (guardar o banco) passa
			return os.Rename(de, para)
		}
		// a segunda falha para sempre, e o desfazer da primeira também
		return &os.LinkError{Op: "rename", Old: de, New: para, Err: errors.New("recusado")}
	}, 20*time.Millisecond, time.Millisecond)
	defer restaura()
	if _, err := c.executar(); err == nil {
		t.Fatal("devia falhar")
	}
	if !strings.Contains(c.log.String(), "desfazer") {
		t.Errorf("o log não diz que o desfazer falhou:\n%s", c.log.String())
	}
	if strings.Contains(c.log.String(), c.raiz) {
		t.Error("o log leva caminho")
	}
	_ = antes
}

func TestRenameDeAcessoNegadoSoEsperaOTempoCurto(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	antes := hashDaArvore(t, c.dados)
	restaura := trazer.FixarRenomear(func(de, para string) error {
		return &os.LinkError{Op: "rename", Old: de, New: para, Err: syscall.EACCES}
	}, 30*time.Millisecond, 5*time.Millisecond)
	defer restaura()
	ini := time.Now()
	_, err := c.executar()
	if err == nil {
		t.Fatal("devia falhar")
	}
	if time.Since(ini) > 3*time.Second {
		t.Error("esperou demais")
	}
	if hashDaArvore(t, c.dados) != antes {
		t.Error("a falha deixou a pasta de dados diferente")
	}
}

// ---- A marca que não grava depois da troca -------------------------------------

func TestMarcaQueFalhaDepoisDaTrocaSegueComTokenERunERetornaPendente(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	_ = c.cofre.Gravar("nuvem-portatil", tokenPortatil)
	// Uma pasta onde o arquivo temporário da marca iria: gravar falha.
	if err := os.MkdirAll(filepath.Join(c.dados, trazer.NomeDaMarca+".tmp", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	r, err := c.executar()
	if err != nil {
		t.Fatalf("err = %v (a troca foi feita: não pode sair como falha)", err)
	}
	if r.Situacao != trazer.Trouxe || !r.SemMarca || !r.Pendente() {
		t.Fatalf("r = %+v", r)
	}
	if c.contagens(semente.Caminho(c.dados)).Marca != "portatil" {
		t.Error("os dados não vieram")
	}
	if v, _ := c.cofre.Ler("nuvem"); v != tokenPortatil {
		t.Error("o token não passou")
	}
	if len(c.registro.gravados) != 1 {
		t.Errorf("o Run não foi reapontado: %v", c.registro.gravados)
	}
}

// ---- Privacidade: o erro não leva o caminho ------------------------------------

func TestErrosNaoLevamCaminho(t *testing.T) {
	t.Run("não consegue ler o banco do portátil", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		if err := os.Chmod(semente.Caminho(c.bin), 0); err != nil {
			t.Fatal(err)
		}
		_, err := c.executar()
		if err == nil {
			t.Skip("o sistema de arquivos deixou ler um arquivo sem permissão (root?)")
		}
		if strings.Contains(err.Error(), c.raiz) || strings.Contains(c.log.String(), c.raiz) {
			t.Errorf("o erro ou o log leva o caminho: %v", err)
		}
	})
	t.Run("rename recusado", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		restaura := trazer.FixarRenomear(func(de, para string) error {
			return &os.LinkError{Op: "rename", Old: de, New: para, Err: errors.New("recusado")}
		}, time.Millisecond, time.Millisecond)
		defer restaura()
		_, err := c.executar()
		if err == nil {
			t.Fatal("devia falhar")
		}
		if strings.Contains(err.Error(), c.raiz) || strings.Contains(c.log.String(), c.raiz) {
			t.Errorf("o erro ou o log leva o caminho: %v", err)
		}
	})
}

// ---- Sobras de preparo ------------------------------------------------------------

func TestSobraDePreparoDeUmaQuedaSaiNoComecoDaRodada(t *testing.T) {
	sobra := func(c *cenario) string {
		p := filepath.Join(c.dados, ".trazer-20200101-000000")
		escrever(c.t, filepath.Join(p, "origem.db"), "COPIA DO BANCO")
		return p
	}
	t.Run("rodada que copia", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		p := sobra(c)
		if _, err := c.executar(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); err == nil {
			t.Error("a sobra continua")
		}
	})
	t.Run("rodada em que não há nada a fazer", func(t *testing.T) {
		c := novo(t)
		os.Remove(semente.Caminho(c.bin))
		p := sobra(c)
		if _, err := c.executar(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); err == nil {
			t.Error("a sobra continua")
		}
	})
	t.Run("rodada em que já está feito", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		if _, err := c.executar(); err != nil {
			t.Fatal(err)
		}
		p := sobra(c)
		if r, err := c.executar(); err != nil || r.Situacao != trazer.JaFeito {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
		if _, err := os.Stat(p); err == nil {
			t.Error("a sobra continua")
		}
	})
	t.Run("só pasta .trazer-*: um arquivo com esse nome fica", func(t *testing.T) {
		c := novo(t)
		c.apontarRun()
		escrever(t, filepath.Join(c.dados, ".trazer-arquivo"), "meu")
		if _, err := c.executar(); err != nil {
			t.Fatal(err)
		}
		if c.lerArquivo(".trazer-arquivo") != "meu" {
			t.Error("um arquivo foi apagado")
		}
	})
}

// ---- O token que não grava --------------------------------------------------------

func TestTokenQueNaoGravaDeixaOPortatilENaoRegravaOAntigo(t *testing.T) {
	c := novo(t)
	c.apontarRun()
	_ = c.cofre.Memoria.Gravar("nuvem", tokenAntigo)
	_ = c.cofre.Memoria.Gravar("nuvem-portatil", tokenPortatil)
	c.cofre.falharInstalado = true
	r, _ := c.executar()
	if r.Nuvem != trazer.PassoPendente {
		t.Fatalf("r = %+v", r)
	}
	if v, _ := c.cofre.Ler("nuvem-portatil"); v != tokenPortatil {
		t.Error("o token do portátil não ficou onde estava")
	}
	if v, _ := c.cofre.Ler("nuvem"); v != tokenAntigo {
		t.Error("o token instalado mudou")
	}
	if c.cofre.gravacoesDoInstalado != 1 {
		t.Errorf("houve %d gravações em nuvem; a restauração não devia regravar o antigo", c.cofre.gravacoesDoInstalado)
	}
}
