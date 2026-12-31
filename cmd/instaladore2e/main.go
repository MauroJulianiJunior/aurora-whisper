//go:build instaladore2e

// Command instaladore2e é o ajudante do teste de ponta a ponta do instalador
// (.github/workflows/instalador-e2e.yml), que roda num Windows do CI.
//
// Só existe com a build tag instaladore2e: não entra em "go build ./...", no
// "go test ./..." nem no binário do Agent. Semeia pastas falsas (um bin\ portátil
// e uma base instalada), lê o resultado e mexe no Gerenciador de Credenciais SÓ
// nos alvos de teste que o workflow passa. Ele chama sysinput.Enable() porque,
// fora do go test, o portão do cofre recusa por padrão; isso vale apenas para
// este binário de teste, que nunca roda na máquina de quem usa.
//
// Uso (cada subcomando escreve uma linha no stdout):
//
//	semear-portatil <pasta>              um bin\ falso: marcador, banco, dicionário, imagem, exe
//	semear-instalado <pasta>             a base "vazia" da 0.1.4, com ditados e uma nota que vieram de outro aparelho
//	acrescentar <pasta>                  um ditado novo, deste PC, no banco da pasta
//	proprios <pasta> <n>                 n ditados PRÓPRIOS (deste PC) no banco da pasta
//	contar <banco>                       as contagens, a marca, a preferência e a integridade
//	hash-arvore <pasta>                  o hash do conteúdo e dos nomes de tudo na pasta
//	cofre-gravar <alvo>                  grava o token de $E2E_TOKEN no alvo (ex.: nuvem-portatil)
//	cofre-conferir <alvo>                sai 0 se o alvo existe e vale $E2E_TOKEN
//	cofre-ausente <alvo>                 sai 0 se o alvo não existe
//	cofre-apagar <alvo>                  apaga o alvo (limpeza)
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/chaves"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/sysinput"
	"github.com/MauroJulianiJunior/aurora-whisper/internal/agent/trazer/semente"
)

func main() {
	sysinput.Enable()
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: instaladore2e <subcomando> <argumento>")
		os.Exit(2)
	}
	extra := ""
	if len(os.Args) > 3 {
		extra = os.Args[3]
	}
	if err := rodar(os.Args[1], os.Args[2], extra); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func rodar(cmd, arg, extra string) error {
	ctx := context.Background()
	switch cmd {
	case "semear-portatil":
		return semearPortatil(ctx, arg)
	case "semear-instalado":
		return semearInstalado(ctx, arg)
	case "acrescentar":
		return semente.Acrescentar(ctx, semente.Caminho(arg), semente.Banco{
			Ditados: []semente.Ditado{{ID: "ditado-novo-do-instalado", Texto: "ditado feito depois da copia"}},
		})
	case "proprios":
		n, err := strconv.Atoi(extra)
		if err != nil || n < 1 {
			return errors.New("proprios <pasta> <n>: n precisa ser um número maior que zero")
		}
		var b semente.Banco
		for i := 0; i < n; i++ {
			b.Ditados = append(b.Ditados, semente.Ditado{ID: fmt.Sprintf("proprio-%03d", i), Texto: "ditado proprio do instalado"})
		}
		return semente.Acrescentar(ctx, semente.Caminho(arg), b)
	case "contar":
		c, err := semente.Ler(ctx, arg)
		if err != nil {
			return err
		}
		fmt.Printf("ditados=%d notas=%d imagens=%d marca=%s preferencia=%s integridade=%s\n",
			c.Ditados, c.Notas, c.Imagens, c.Marca, c.Preferencia, c.Integridade)
		return nil
	case "hash-arvore":
		h, err := hashDaArvore(arg)
		if err != nil {
			return err
		}
		fmt.Println(h)
		return nil
	case "cofre-gravar":
		return chaves.NovoGerenciador().Gravar(arg, os.Getenv("E2E_TOKEN"))
	case "cofre-conferir":
		v, err := chaves.NovoGerenciador().Ler(arg)
		if err != nil {
			return err
		}
		if v != os.Getenv("E2E_TOKEN") {
			return errors.New("o alvo existe, mas não vale o token esperado")
		}
		fmt.Println("confere")
		return nil
	case "cofre-ausente":
		if _, err := chaves.NovoGerenciador().Ler(arg); !errors.Is(err, chaves.ErrAusente) {
			return fmt.Errorf("o alvo devia estar ausente: %v", err)
		}
		fmt.Println("ausente")
		return nil
	case "cofre-apagar":
		return chaves.NovoGerenciador().Apagar(arg)
	}
	return fmt.Errorf("subcomando desconhecido: %s", cmd)
}

func escrever(caminho, conteudo string) error {
	if err := os.MkdirAll(filepath.Dir(caminho), 0o700); err != nil {
		return err
	}
	return os.WriteFile(caminho, []byte(conteudo), 0o600)
}

// semearPortatil: 4 ditados (um na lixeira), 2 notas, 1 imagem, a preferência.
func semearPortatil(ctx context.Context, pasta string) error {
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		return err
	}
	if err := semente.Criar(ctx, semente.Caminho(pasta), semente.Banco{
		Ditados: []semente.Ditado{
			{ID: "p1", Texto: "primeiro ditado do portatil"}, {ID: "p2", Texto: "segundo"},
			{ID: "p3", Texto: "terceiro"}, {ID: "p4", Texto: "na lixeira", Lixeira: true},
		},
		Notas:  []semente.Nota{{ID: "pn1", Titulo: "nota um"}, {ID: "pn2", Titulo: "nota dois"}},
		Imagem: "img-portatil-1", Marca: "portatil", Preferencia: "PREF-DO-PORTATIL",
	}); err != nil {
		return err
	}
	for nome, conteudo := range map[string]string{
		"portatil":                         "",
		"dicionario.json":                  `{"termos":["Aurora","Whisper","portatil"]}`,
		"notas-imagens/img-portatil-1.jpg": "BYTES-DE-UMA-IMAGEM-DO-PORTATIL",
		"agent.log":                        "log do portatil",
		"historico.db.antes-do-dono-20261001-000000.db": "copia de seguranca antiga",
		// O "executável" do portátil: nunca é executado, só o caminho do Run.
		"aurora-whisper-agent.exe": "nao-sou-um-executavel",
	} {
		if err := escrever(filepath.Join(pasta, filepath.FromSlash(nome)), conteudo); err != nil {
			return err
		}
	}
	return nil
}

// semearInstalado: a base que a 0.1.4 criou, só com o que desceu da nuvem.
func semearInstalado(ctx context.Context, pasta string) error {
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		return err
	}
	if err := semente.Criar(ctx, semente.Caminho(pasta), semente.Banco{
		Ditados: []semente.Ditado{
			{ID: "n1", Aparelho: "aparelho-de-outro-pc", Texto: "veio do outro PC"},
			{ID: "n2", Aparelho: "aparelho-de-outro-pc", Texto: "veio do outro PC 2"},
			{ID: "n3", Plataforma: "web", Texto: "veio do celular"},
		},
		Notas: []semente.Nota{{ID: "nn1", Titulo: "nota que desceu", Nuvem: true}},
		Marca: "instalada-vazia", Preferencia: "PREF-DO-INSTALADO",
	}); err != nil {
		return err
	}
	if err := escrever(filepath.Join(pasta, "dicionario.json"), `{"termos":[]}`); err != nil {
		return err
	}
	return escrever(filepath.Join(pasta, "notas-imagens", "imagem-da-nuvem.jpg"), "IMAGEM-QUE-DESCEU")
}

func hashDaArvore(dir string) (string, error) {
	var linhas []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			linhas = append(linhas, "D "+filepath.ToSlash(rel))
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		linhas = append(linhas, "F "+filepath.ToSlash(rel)+" "+hex.EncodeToString(h[:]))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(linhas)
	h := sha256.Sum256([]byte(strings.Join(linhas, "\n")))
	return hex.EncodeToString(h[:]), nil
}
