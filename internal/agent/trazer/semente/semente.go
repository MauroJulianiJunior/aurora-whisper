// Package semente monta bancos de teste do historico.db para os testes do
// pacote trazer e para o helper do e2e do instalador (cmd/instaladore2e, build
// tag instaladore2e). Só quem importa este pacote o leva: o Agent não.
//
// Usa as migrations de verdade (storage.Migrator), então o banco semeado tem o
// schema real; as linhas entram por SQL direto, com o mínimo que o schema pede.
package semente

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/MauroJulianiJunior/aurora-whisper/internal/storage"
)

// Ditado é uma linha de local_transcriptions.
type Ditado struct {
	ID string
	// Aparelho: o device_id de origem; "" é nulo (nasceu neste PC).
	Aparelho string
	// Plataforma: source_platform; "" vira "windows".
	Plataforma string
	Texto      string
	Lixeira    bool
}

// Nota é uma linha de local_notes.
type Nota struct {
	ID     string
	Titulo string
	// Nuvem: tem server_version (a nuvem confirmou; a nota desceu ou já subiu).
	Nuvem bool
}

// Banco é o que Criar grava.
type Banco struct {
	Ditados []Ditado
	Notas   []Nota
	// Imagem: uma linha de local_note_images para a primeira nota.
	Imagem string
	// Marca vai em instalacao (nome "semente"), para o teste saber de qual banco veio.
	Marca string
	// Preferencia: a tecla gravada em local_settings.
	Preferencia string
}

// Criar cria (e migra) o banco em caminho e grava b. O banco fica fechado, no
// journal padrão.
func Criar(ctx context.Context, caminho string, b Banco) error {
	db, err := sql.Open("sqlite", caminho+"?_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := storage.NewMigrator().Migrate(ctx, db); err != nil {
		return fmt.Errorf("semente: migrando: %w", err)
	}
	return gravar(ctx, db, b)
}

// Acrescentar grava mais linhas num banco que já existe (o Agent instalado que
// ditou mais um depois da cópia).
func Acrescentar(ctx context.Context, caminho string, b Banco) error {
	db, err := sql.Open("sqlite", caminho+"?_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	return gravar(ctx, db, b)
}

const agora = "2026-12-30T10:00:00Z"

func gravar(ctx context.Context, db *sql.DB, b Banco) error {
	for _, d := range b.Ditados {
		plat := d.Plataforma
		if plat == "" {
			plat = "windows"
		}
		var dev, apagado any
		if d.Aparelho != "" {
			dev = d.Aparelho
		}
		if d.Lixeira {
			apagado = agora
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO local_transcriptions
			(id, user_id, device_id, source_platform, raw_text, final_text, mode, asr_provider, status, created_at, updated_at, deleted_at)
			VALUES (?, 'u1', ?, ?, ?, ?, 'normal', 'local', 'inserted', ?, ?, ?)`,
			d.ID, dev, plat, d.Texto, d.Texto, agora, agora, apagado); err != nil {
			return fmt.Errorf("semente: ditado: %w", err)
		}
	}
	for _, n := range b.Notas {
		var sv any
		if n.Nuvem {
			sv = 1
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO local_notes
			(id, user_id, titulo, corpo, created_at, updated_at, server_version)
			VALUES (?, 'u1', ?, 'corpo', ?, ?, ?)`, n.ID, n.Titulo, agora, agora, sv); err != nil {
			return fmt.Errorf("semente: nota: %w", err)
		}
	}
	if b.Imagem != "" && len(b.Notas) > 0 {
		if _, err := db.ExecContext(ctx, `INSERT INTO local_note_images
			(id, note_id, largura, altura, bytes, sha256, created_at) VALUES (?, ?, 10, 10, 4, 'x', ?)`,
			b.Imagem, b.Notas[0].ID, agora); err != nil {
			return fmt.Errorf("semente: imagem: %w", err)
		}
	}
	if b.Marca != "" {
		if _, err := db.ExecContext(ctx, `INSERT OR REPLACE INTO instalacao (nome, valor) VALUES ('semente', ?)`, b.Marca); err != nil {
			return fmt.Errorf("semente: marca: %w", err)
		}
	}
	if b.Preferencia != "" {
		if _, err := db.ExecContext(ctx, `INSERT OR REPLACE INTO local_settings
			(id, hotkey, hold_threshold_ms, overlay_position, asr_policy, protected_field_policy, local_port, updated_at)
			VALUES (1, ?, 700, 'bottom', 'local', 'block', 0, ?)`, b.Preferencia, agora); err != nil {
			return fmt.Errorf("semente: preferência: %w", err)
		}
	}
	return nil
}

// Contagens é o que Ler devolve, para os testes e o e2e conferirem.
type Contagens struct {
	Ditados, Notas, Imagens int
	Marca, Preferencia      string
	Integridade             string
}

// Ler abre o banco SÓ para leitura (query_only) e conta.
func Ler(ctx context.Context, caminho string) (Contagens, error) {
	var c Contagens
	db, err := sql.Open("sqlite", caminho+"?_pragma=query_only(1)")
	if err != nil {
		return c, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []struct {
		dest *int
		sql  string
	}{
		{&c.Ditados, `SELECT COUNT(*) FROM local_transcriptions`},
		{&c.Notas, `SELECT COUNT(*) FROM local_notes`},
		{&c.Imagens, `SELECT COUNT(*) FROM local_note_images`},
	} {
		if err := db.QueryRowContext(ctx, q.sql).Scan(q.dest); err != nil {
			return c, err
		}
	}
	_ = db.QueryRowContext(ctx, `SELECT valor FROM instalacao WHERE nome = 'semente'`).Scan(&c.Marca)
	_ = db.QueryRowContext(ctx, `SELECT hotkey FROM local_settings WHERE id = 1`).Scan(&c.Preferencia)
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&c.Integridade); err != nil {
		return c, err
	}
	return c, nil
}

// Caminho é filepath.Join, para o chamador não importar mais um pacote.
func Caminho(pasta string) string { return filepath.Join(pasta, "historico.db") }
