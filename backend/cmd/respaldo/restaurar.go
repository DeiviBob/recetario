package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"recetario/migrations"
)

var (
	// ErrBaseProhibida: restaurar nunca corre contra la base de carga ni la de e2e.
	ErrBaseProhibida = errors.New("restaurar no corre contra esta base")
	// ErrCancelado: la confirmación no coincidió con el nombre de la base.
	ErrCancelado = errors.New("restauración cancelada: no se tocó nada")
	// ErrQuedoDeAntes: hay un .restaurando o .anterior de una restauración cortada.
	ErrQuedoDeAntes = errors.New("quedó una carpeta de una restauración anterior")
	// ErrDiferencias: se restauró, pero las cantidades no coinciden con el manifiesto.
	ErrDiferencias = errors.New("restaurado con diferencias")
)

// restaurar reemplaza la base de DATABASE_URL y MEDIA_DIR por el respaldo de desde.
// Hasta la confirmación no se escribe nada. Después, primero se extraen las fotos al
// lado de MEDIA_DIR (si falla, no se tocó nada) y recién entonces se recrea la base;
// MEDIA_DIR se reemplaza al final, con dos renombres.
func restaurar(ctx context.Context, e entorno, desde string) error {
	if desde == "" {
		return errors.New("falta --desde <carpeta del respaldo>")
	}
	dst, err := destinoDe(e.url)
	if err != nil {
		return err
	}
	if slices.Contains(e.basesProhibidas, dst.base) {
		return fmt.Errorf("%w: %s", ErrBaseProhibida, dst.base)
	}
	m, err := leerManifiesto(desde)
	if err != nil {
		return err
	}
	mediaDir := filepath.Clean(e.mediaDir)
	restaurando, anterior := mediaDir+".restaurando", mediaDir+".anterior"
	for _, d := range []string{restaurando, anterior} {
		if _, err := os.Lstat(d); err == nil {
			return fmt.Errorf("%w: %s (revisala y borrala antes de restaurar)", ErrQuedoDeAntes, d)
		}
	}

	tarInfo, err := os.Stat(filepath.Join(desde, archivoMedia))
	if err != nil {
		return err
	}
	padre := filepath.Dir(mediaDir)
	if err := os.MkdirAll(padre, 0o750); err != nil {
		return fmt.Errorf("crear %s: %w", padre, err)
	}
	if err := e.controlarEspacio(padre, uint64(tarInfo.Size())); err != nil { //nolint:gosec // tamaño de un archivo: no es negativo
		return err
	}
	fmt.Fprintln(e.stdout, "Verificando sha256 del respaldo…")
	if err := verificarArchivos(desde, m); err != nil {
		return err
	}
	if err := e.controlarConexiones(ctx, dst.base); err != nil {
		return err
	}
	if err := confirmar(e, m, dst.base, mediaDir); err != nil {
		return err
	}

	fmt.Fprintf(e.stdout, "Extrayendo media.tar en %s…\n", restaurando)
	if err := extraerDe(filepath.Join(desde, archivoMedia), restaurando); err != nil {
		_ = os.RemoveAll(restaurando)
		return fmt.Errorf("%w\nNo se tocó la base ni MEDIA_DIR", err)
	}
	if err := reponerBase(ctx, e, dst, filepath.Join(desde, archivoDump)); err != nil {
		return fmt.Errorf("%w\nLa base %s quedó a medio restaurar. MEDIA_DIR no se tocó; las fotos extraídas quedaron en %s",
			err, dst.base, restaurando)
	}
	if err := reemplazarDir(mediaDir, restaurando, anterior); err != nil {
		return err
	}
	fmt.Fprintf(e.stdout, "Base %s y %s restauradas.\n", dst.base, mediaDir)
	return compararConManifiesto(ctx, e, m)
}

func confirmar(e entorno, m Manifiesto, base, mediaDir string) error {
	fmt.Fprintf(e.stdout, "Respaldo %q del %s (base %s, migración %d): %d usuarios, %d recetas, %d fotos.\n",
		m.Etiqueta, m.CreadoEn.Format("2006-01-02 15:04 UTC"), m.Base, m.VersionGoose,
		m.Cantidades.Usuarios, m.Cantidades.Recetas, m.Cantidades.Media)
	fmt.Fprintf(e.stdout, "Esto BORRA la base %s y reemplaza %s.\nEscribí el nombre de la base para confirmar: ", base, mediaDir)
	linea, err := bufio.NewReader(e.stdin).ReadString('\n')
	if err != nil && linea == "" {
		return ErrCancelado
	}
	if strings.TrimSpace(linea) != base {
		return ErrCancelado
	}
	return nil
}

func extraerDe(tarRuta, dest string) error {
	f, err := os.Open(tarRuta)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return extraerTar(f, dest)
}

// reponerBase borra y crea la base, carga el dump y aplica las migraciones pendientes
// (lo mismo que make migrate), por si el respaldo es de una versión anterior.
func reponerBase(ctx context.Context, e entorno, dst destino, dump string) error {
	c, err := conectar(ctx, e.url, "postgres")
	if err != nil {
		return err
	}
	nombre := pgx.Identifier{dst.base}.Sanitize()
	_, errDrop := c.Exec(ctx, "DROP DATABASE IF EXISTS "+nombre+" WITH (FORCE)")
	var errCreate error
	if errDrop == nil {
		_, errCreate = c.Exec(ctx, "CREATE DATABASE "+nombre)
	}
	_ = c.Close(context.WithoutCancel(ctx))
	if err := errors.Join(errDrop, errCreate); err != nil {
		return fmt.Errorf("recrear la base: %w", err)
	}

	fmt.Fprintf(e.stdout, "Cargando %s…\n", archivoDump)
	f, err := os.Open(dump)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := e.herramienta(ctx, f, nil, "pg_restore", "--no-owner", "--exit-on-error", "--single-transaction",
		"-U", dst.usuario, "-d", dst.base); err != nil {
		return err
	}
	return migrar(ctx, e.url)
}

func migrar(ctx context.Context, url string) error {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return err
	}
	sqlDB := stdlib.OpenDB(*cfg)
	defer func() { _ = sqlDB.Close() }()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return fmt.Errorf("crear provider de goose: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("aplicar migraciones: %w", err)
	}
	return nil
}

// reemplazarDir pone nuevo en lugar de dir: dir → anterior, nuevo → dir, borra anterior.
func reemplazarDir(dir, nuevo, anterior string) error {
	_, err := os.Lstat(dir)
	existia := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if existia {
		if err := os.Rename(dir, anterior); err != nil {
			return fmt.Errorf("apartar %s: %w (la base ya está restaurada; las fotos nuevas están en %s)", dir, err, nuevo)
		}
	}
	if err := os.Rename(nuevo, dir); err != nil {
		if existia {
			_ = os.Rename(anterior, dir)
		}
		return fmt.Errorf("mover %s a %s: %w (la base ya está restaurada)", nuevo, dir, err)
	}
	if existia {
		if err := os.RemoveAll(anterior); err != nil {
			return fmt.Errorf("borrar %s: %w", anterior, err)
		}
	}
	return nil
}

// compararConManifiesto cuenta filas en la base restaurada y verifica las fotos en disco.
func compararConManifiesto(ctx context.Context, e entorno, m Manifiesto) error {
	c, err := conectar(ctx, e.url, "")
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(context.WithoutCancel(ctx)) }()
	q, err := leerCantidades(ctx, c)
	if err != nil {
		return err
	}
	var difs []string
	for _, d := range []struct {
		que               string
		esperado, hallado int64
	}{
		{"usuarios", m.Cantidades.Usuarios, q.Usuarios},
		{"recetas", m.Cantidades.Recetas, q.Recetas},
		{"fotos (filas de media)", m.Cantidades.Media, q.Media},
	} {
		if d.esperado != d.hallado {
			difs = append(difs, fmt.Sprintf("%s: el manifiesto dice %d, la base tiene %d", d.que, d.esperado, d.hallado))
		}
	}
	for _, d := range difs {
		fmt.Fprintln(e.stdout, "Aviso:", d)
	}
	if len(difs) == 0 {
		fmt.Fprintf(e.stdout, "Cantidades iguales al manifiesto: %d usuarios, %d recetas, %d fotos.\n", q.Usuarios, q.Recetas, q.Media)
	}
	inf, err := consistencia(ctx, c, e.mediaDir)
	if err != nil {
		return err
	}
	errInf := inf.imprimir(e.stdout, e.mediaDir)
	if len(difs) > 0 {
		return errors.Join(fmt.Errorf("%w: %s", ErrDiferencias, strings.Join(difs, "; ")), errInf)
	}
	return errInf
}
