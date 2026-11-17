// Package postgres implementa busqueda.Repositorio: lee las tablas de recetas y
// usuarios (solo lectura, ARQUITECTURA §2) con las queries de sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/busqueda"
	"recetario/internal/plataforma/db"
)

// UmbralParecido es pg_trgm.word_similarity_threshold para la búsqueda de usuarios.
const UmbralParecido = 0.5

// VentanaMin es cuántas públicas recientes mira el camino de ventana como mínimo
// (con 670k públicas, ~6 ms aunque no encuentre nada). Ver queries.sql.
const VentanaMin = 3000

// codigoCancelada es el SQLSTATE de una consulta cortada por statement_timeout.
const codigoCancelada = "57014"

// Repositorio implementa busqueda.Repositorio.
type Repositorio struct {
	pool  *pgxpool.Pool
	plazo time.Duration
	// envolver permite a los tests capturar las consultas (EXPLAIN ANALYZE, conteos).
	envolver func(db.DBTX) db.DBTX
	// soloIndice saltea la ventana: el test de equivalencia compara los dos caminos.
	soloIndice bool
}

var _ busqueda.Repositorio = (*Repositorio)(nil)

// NuevoRepositorio crea el repositorio. plazo es el statement_timeout de cada
// consulta (2 s en producción).
func NuevoRepositorio(pool *pgxpool.Pool, plazo time.Duration) *Repositorio {
	return &Repositorio{pool: pool, plazo: plazo}
}

func (r *Repositorio) ejecutor(ctx context.Context) db.DBTX {
	ej := db.Ejecutor(ctx, r.pool)
	if r.envolver != nil {
		return r.envolver(ej)
	}
	return ej
}

func (r *Repositorio) q(ctx context.Context) *Queries {
	return New(r.ejecutor(ctx))
}

func (r *Repositorio) exec(ctx context.Context, sentencias ...string) error {
	ej := r.ejecutor(ctx)
	for _, s := range sentencias {
		if _, err := ej.Exec(ctx, s); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
	}
	return nil
}

// EnLectura implementa busqueda.Repositorio. SET LOCAL vale solo para esta
// transacción: no queda pegado en la conexión del pool.
func (r *Repositorio) EnLectura(ctx context.Context, fn func(ctx context.Context) error) error {
	err := db.EnTx(ctx, r.pool, func(ctx context.Context) error {
		if err := r.exec(ctx,
			"SET TRANSACTION READ ONLY",
			"SET LOCAL statement_timeout = "+strconv.FormatInt(max(r.plazo.Milliseconds(), 1), 10),
			// JIT no ayuda en consultas cortas: compilar costaba más que ejecutar (~175 ms).
			"SET LOCAL jit = off",
			"SET LOCAL pg_trgm.word_similarity_threshold = "+strconv.FormatFloat(UmbralParecido, 'f', -1, 64),
		); err != nil {
			return fmt.Errorf("preparar búsqueda: %w", err)
		}
		return fn(ctx)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == codigoCancelada {
		return fmt.Errorf("%w: %w", busqueda.ErrTiempoAgotado, err)
	}
	return err
}

func portada(s string) *uuid.UUID {
	if id, err := uuid.Parse(s); err == nil {
		return &id
	}
	return nil
}

// fila arma una busqueda.Fila con las columnas comunes de todas las queries.
func fila(id uuid.UUID, nombre string, usuario uuid.UUID, vis string, porciones int32, tags []string, act time.Time, port string) busqueda.Fila {
	return busqueda.Fila{
		ID: id, Nombre: nombre, UsuarioID: usuario, Visibilidad: vis, PorcionesBase: int(porciones),
		Tags: tags, ActualizadaEn: act, Portada: portada(port),
	}
}

// Nivel implementa busqueda.Repositorio. Para las públicas prueba primero la
// ventana de las más nuevas; si no junta limite, va por los índices de cada campo
// con bitmap scan (el planner, por estimaciones malas con prefijos, elegía
// recorrer el índice por fecha con palabras que no están: 1,5 s).
func (r *Repositorio) Nivel(ctx context.Context, a busqueda.Alcance, nivel int, c busqueda.Consulta, limite int) ([]busqueda.Fila, error) {
	if !a.Publicas {
		return r.nivelMias(ctx, a.Usuario, nivel, c, limite)
	}
	if !r.soloIndice {
		filas, err := r.nivelVentana(ctx, nivel, c, limite)
		if err != nil || len(filas) >= limite {
			return filas, err
		}
	}
	if err := r.exec(ctx, "SET LOCAL enable_indexscan = off", "SET LOCAL enable_seqscan = off"); err != nil {
		return nil, err
	}
	filas, err := r.nivelIndice(ctx, nivel, c, limite)
	if errR := r.exec(ctx, "SET LOCAL enable_indexscan = on", "SET LOCAL enable_seqscan = on"); err == nil {
		err = errR
	}
	return filas, err
}

func (r *Repositorio) nivelVentana(ctx context.Context, nivel int, c busqueda.Consulta, limite int) ([]busqueda.Fila, error) {
	q := r.q(ctx)
	lim := int32(limite)                         //nolint:gosec // acotado por el servicio (≤ 201)
	ventana := int32(max(VentanaMin, 20*limite)) //nolint:gosec // ídem
	var out []busqueda.Fila
	var err error
	switch nivel {
	case 3:
		var fs []Nivel3VentanaRow
		fs, err = q.Nivel3Ventana(ctx, Nivel3VentanaParams{Ventana: ventana, TsNombre: c.TSNombre(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	case 2:
		var fs []Nivel2VentanaRow
		fs, err = q.Nivel2Ventana(ctx, Nivel2VentanaParams{Ventana: ventana, TsTags: c.TSTags(), TsNombre: c.TSNombre(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	case 1:
		var fs []Nivel1VentanaRow
		fs, err = q.Nivel1Ventana(ctx, Nivel1VentanaParams{Ventana: ventana, Ts: c.TSQuery(), TsNombre: c.TSNombre(), Texto: c.Texto, TsTags: c.TSTags(), Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	default:
		return nil, fmt.Errorf("nivel de búsqueda %d", nivel)
	}
	if err != nil {
		return nil, fmt.Errorf("buscar nivel %d (ventana): %w", nivel, err)
	}
	return out, nil
}

func (r *Repositorio) nivelIndice(ctx context.Context, nivel int, c busqueda.Consulta, limite int) ([]busqueda.Fila, error) {
	q := r.q(ctx)
	lim := int32(limite) //nolint:gosec // acotado por el servicio
	var out []busqueda.Fila
	var err error
	switch nivel {
	case 3:
		var fs []Nivel3IndiceRow
		fs, err = q.Nivel3Indice(ctx, Nivel3IndiceParams{Ts: c.TSQuery(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	case 2:
		var fs []Nivel2IndiceRow
		fs, err = q.Nivel2Indice(ctx, Nivel2IndiceParams{Ts: c.TSQuery(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	case 1:
		var fs []Nivel1IndiceRow
		fs, err = q.Nivel1Indice(ctx, Nivel1IndiceParams{Ts: c.TSQuery(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	default:
		return nil, fmt.Errorf("nivel de búsqueda %d", nivel)
	}
	if err != nil {
		return nil, fmt.Errorf("buscar nivel %d (índice): %w", nivel, err)
	}
	return out, nil
}

func (r *Repositorio) nivelMias(ctx context.Context, usuario uuid.UUID, nivel int, c busqueda.Consulta, limite int) ([]busqueda.Fila, error) {
	q := r.q(ctx)
	lim := int32(limite) //nolint:gosec // acotado por el servicio
	var out []busqueda.Fila
	var err error
	switch nivel {
	case 3:
		var fs []Nivel3MiasRow
		fs, err = q.Nivel3Mias(ctx, Nivel3MiasParams{UsuarioID: usuario, Ts: c.TSQuery(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	case 2:
		var fs []Nivel2MiasRow
		fs, err = q.Nivel2Mias(ctx, Nivel2MiasParams{UsuarioID: usuario, Ts: c.TSQuery(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	case 1:
		var fs []Nivel1MiasRow
		fs, err = q.Nivel1Mias(ctx, Nivel1MiasParams{UsuarioID: usuario, Ts: c.TSQuery(), Texto: c.Texto, Limite: lim})
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
	default:
		return nil, fmt.Errorf("nivel de búsqueda %d", nivel)
	}
	if err != nil {
		return nil, fmt.Errorf("buscar nivel %d (propias): %w", nivel, err)
	}
	return out, nil
}

// Tag implementa busqueda.Repositorio.
func (r *Repositorio) Tag(ctx context.Context, a busqueda.Alcance, tag string, desde, limite int) ([]busqueda.Fila, error) {
	q := r.q(ctx)
	d, lim := int32(desde), int32(limite) //nolint:gosec // acotados por el servicio
	var out []busqueda.Fila
	if a.Publicas {
		return r.tagPublicas(ctx, tag, d, lim)
	}
	fs, err := q.TagMias(ctx, TagMiasParams{UsuarioID: a.Usuario, Tag: tag, Desde: d, Limite: lim})
	if err != nil {
		return nil, fmt.Errorf("buscar tag propio: %w", err)
	}
	for _, f := range fs {
		out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
	}
	return out, nil
}

// tagPublicas, como Nivel: primero la ventana de las más nuevas (tags comunes, < 1 ms) y,
// si no junta la página, recetas_tags_publica con bitmap scan (tags raros). Sin forzarlo,
// el planner recorría el índice por fecha esperando juntar la página: 1,5 s con un tag de 5.
func (r *Repositorio) tagPublicas(ctx context.Context, tag string, desde, limite int32) ([]busqueda.Fila, error) {
	q := r.q(ctx)
	var out []busqueda.Fila
	if !r.soloIndice {
		ventana := int32(max(VentanaMin, 20*int(desde+limite))) //nolint:gosec // acotado por el servicio
		fs, err := q.TagPublicasVentana(ctx, TagPublicasVentanaParams{Ventana: ventana, Tag: tag, Desde: desde, Limite: limite})
		if err != nil {
			return nil, fmt.Errorf("buscar tag (ventana): %w", err)
		}
		for _, f := range fs {
			out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
		}
		if len(out) >= int(limite) {
			return out, nil
		}
		out = out[:0]
	}
	if err := r.exec(ctx, "SET LOCAL enable_indexscan = off", "SET LOCAL enable_seqscan = off"); err != nil {
		return nil, err
	}
	fs, err := q.TagPublicas(ctx, TagPublicasParams{Tag: tag, Desde: desde, Limite: limite})
	if errR := r.exec(ctx, "SET LOCAL enable_indexscan = on", "SET LOCAL enable_seqscan = on"); err == nil {
		err = errR
	}
	if err != nil {
		return nil, fmt.Errorf("buscar tag: %w", err)
	}
	for _, f := range fs {
		out = append(out, fila(f.ID, f.Nombre, f.UsuarioID, f.Visibilidad, f.PorcionesBase, f.Tags, f.ActualizadaEn, f.Portada))
	}
	return out, nil
}

// Corregir implementa busqueda.Repositorio.
func (r *Repositorio) Corregir(ctx context.Context, palabras []string) ([]string, error) {
	filas, err := r.q(ctx).Corregir(ctx, palabras)
	if err != nil {
		return nil, fmt.Errorf("corregir: %w", err)
	}
	out := make([]string, len(filas))
	for i, f := range filas {
		out[i] = f.Corregida
	}
	return out, nil
}

// RefrescarVocabulario implementa busqueda.Repositorio (fuera de la transacción de
// lectura y sin su plazo: con 2M de recetas tarda unos segundos y no bloquea las búsquedas).
func (r *Repositorio) RefrescarVocabulario(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, "REFRESH MATERIALIZED VIEW CONCURRENTLY busqueda_vocabulario"); err != nil {
		return fmt.Errorf("refrescar vocabulario: %w", err)
	}
	return nil
}

// Usuarios implementa busqueda.Repositorio.
func (r *Repositorio) Usuarios(ctx context.Context, prefijo, q string, limite int) ([]string, error) {
	nicks, err := r.q(ctx).Usuarios(ctx, UsuariosParams{Prefijo: prefijo, Q: q, Limite: int32(limite)}) //nolint:gosec // constante
	if err != nil {
		return nil, fmt.Errorf("buscar usuarios: %w", err)
	}
	if nicks == nil {
		nicks = []string{}
	}
	return nicks, nil
}
