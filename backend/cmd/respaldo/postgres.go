package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"recetario/internal/plataforma/db"
)

// destino es la base de DATABASE_URL: usuario y nombre para las herramientas de Postgres.
type destino struct {
	usuario string
	base    string
}

func destinoDe(url string) (destino, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return destino{}, fmt.Errorf("parsear DATABASE_URL: %w", err)
	}
	if cfg.Database == "" || cfg.User == "" {
		return destino{}, errors.New("DATABASE_URL tiene que indicar usuario y base")
	}
	return destino{usuario: cfg.User, base: cfg.Database}, nil
}

// conectar abre una conexión a la base de la URL, o a otra base del mismo servidor.
func conectar(ctx context.Context, url, otraBase string) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parsear DATABASE_URL: %w", err)
	}
	if otraBase != "" {
		cfg.Database = otraBase
	}
	cfg.RuntimeParams["application_name"] = "recetario-respaldo"
	c, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("conectar a %s: %w", cfg.Database, err)
	}
	return c, nil
}

// herramienta corre pg_dump, pg_restore, etc. dentro del contenedor de la base.
func (e entorno) herramienta(ctx context.Context, entrada io.Reader, salida io.Writer, nombre string, args ...string) error {
	completo := append(append(append([]string{}, e.exec[1:]...), nombre), args...)
	cmd := exec.CommandContext(ctx, e.exec[0], completo...) //nolint:gosec // prefijo de RESPALDO_EXEC y argumentos armados por el comando, sin shell
	cmd.Stdin = entrada
	cmd.Stdout = salida
	var errores bytes.Buffer
	cmd.Stderr = &errores
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w\n%s", nombre, err, strings.TrimSpace(errores.String()))
	}
	return nil
}

// ErrAPICorriendo: hay una API conectada a la base; respaldar o restaurar a la vez
// tomaría una foto a mitad de una escritura (o le borraría la base de abajo).
var ErrAPICorriendo = errors.New("la API está corriendo contra la base")

// controlarConexiones falla si la API (application_name db.NombreAPI) está conectada
// a la base y avisa de las otras conexiones abiertas.
func (e entorno) controlarConexiones(ctx context.Context, base string) error {
	c, err := conectar(ctx, e.url, "postgres")
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(context.WithoutCancel(ctx)) }()
	filas, err := c.Query(ctx, `SELECT coalesce(application_name, ''), count(*) FROM pg_stat_activity
		WHERE datname = $1 AND pid <> pg_backend_pid() GROUP BY 1`, base)
	if err != nil {
		return fmt.Errorf("leer pg_stat_activity: %w", err)
	}
	porNombre, err := pgx.CollectRows(filas, func(f pgx.CollectableRow) (struct {
		nombre string
		n      int64
	}, error) {
		var r struct {
			nombre string
			n      int64
		}
		return r, f.Scan(&r.nombre, &r.n)
	})
	if err != nil {
		return fmt.Errorf("leer pg_stat_activity: %w", err)
	}
	var otras []string
	for _, r := range porNombre {
		if r.nombre == db.NombreAPI {
			return fmt.Errorf("%w %s (%d conexiones): apagala antes de seguir", ErrAPICorriendo, base, r.n)
		}
		nombre := r.nombre
		if nombre == "" {
			nombre = "(sin nombre)"
		}
		otras = append(otras, fmt.Sprintf("%s: %d", nombre, r.n))
	}
	if len(otras) > 0 {
		sort.Strings(otras)
		fmt.Fprintf(e.stdout, "Aviso: hay otras conexiones abiertas a %s (%s).\n", base, strings.Join(otras, ", "))
	}
	return nil
}

// leerCantidades cuenta filas totales (con soft-deleted): es un control de fidelidad.
func leerCantidades(ctx context.Context, c *pgx.Conn) (Cantidades, error) {
	var q Cantidades
	err := c.QueryRow(ctx, `SELECT (SELECT count(*) FROM usuarios), (SELECT count(*) FROM recetas),
		(SELECT count(*) FROM media)`).Scan(&q.Usuarios, &q.Recetas, &q.Media)
	if err != nil {
		return Cantidades{}, fmt.Errorf("contar filas: %w", err)
	}
	return q, nil
}
