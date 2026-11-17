// Comando seed: carga datos de prueba realistas (usuarios y recetas en español,
// sin fotos) y colecciones para desarrollo y para la prueba de carga de la búsqueda (Fase 5).
//
//	DATABASE_URL   base a llenar (obligatoria)
//	SEED_USUARIOS  cantidad de usuarios (por defecto 500; ~20 recetas por usuario)
//	SEED_SEMILLA   semilla del generador (por defecto 42: mismos datos en cada corrida)
//	SEED_FORZAR=1  correr aunque ya haya recetas
//	SEED_DATOS     archivo JSON con nicks y contraseña para k6 (opcional)
//
// Todos los usuarios tienen la contraseña ContrasenaSeed (un solo hash argon2).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db"
	"recetario/internal/usuarios"
)

// ContrasenaSeed es la contraseña de todos los usuarios del seed (solo datos de prueba).
const ContrasenaSeed = "receta-de-prueba-2026"

// tanda es cuántas recetas se generan y cargan por vez.
const tanda = 200_000

func main() {
	if err := correr(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

type config struct {
	url      string
	usuarios int
	semilla  uint64
	forzar   bool
	datos    string
}

func leerConfig() (config, error) {
	c := config{url: os.Getenv("DATABASE_URL"), usuarios: 500, semilla: 42, forzar: os.Getenv("SEED_FORZAR") == "1",
		datos: os.Getenv("SEED_DATOS")}
	if c.url == "" {
		return c, errors.New("falta DATABASE_URL")
	}
	if v := os.Getenv("SEED_USUARIOS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return c, fmt.Errorf("SEED_USUARIOS=%q: tiene que ser un entero mayor que 0", v)
		}
		c.usuarios = n
	}
	if v := os.Getenv("SEED_SEMILLA"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return c, fmt.Errorf("SEED_SEMILLA=%q: %w", v, err)
		}
		c.semilla = n
	}
	return c, nil
}

func correr(ctx context.Context) error {
	cfg, err := leerConfig()
	if err != nil {
		return err
	}
	pool, err := db.Conectar(ctx, cfg.url)
	if err != nil {
		return err
	}
	defer pool.Close()

	var existentes int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM recetas").Scan(&existentes); err != nil {
		return fmt.Errorf("contar recetas (¿corriste las migraciones?): %w", err)
	}
	if existentes > 0 && !cfg.forzar {
		return fmt.Errorf("la base ya tiene %d recetas: usá SEED_FORZAR=1 para agregar más", existentes)
	}

	inicio := time.Now()
	rng := rand.New(rand.NewPCG(cfg.semilla, cfg.semilla^0x5eed)) //nolint:gosec // datos de prueba, no criptografía
	hash, err := usuarios.NuevoArgon2(usuarios.ParamsProduccion, 1).Hashear(ctx, ContrasenaSeed)
	if err != nil {
		return err
	}

	g := nuevoGenerador(rng, time.Now().UTC())
	gc := nuevoGeneradorColecciones(cfg.semilla, g.ahora)
	cuentas := g.usuarios(cfg.usuarios)
	if err := cargarUsuarios(ctx, pool, cuentas, hash); err != nil {
		return err
	}
	logf("usuarios: %d (%s)", len(cuentas), time.Since(inicio).Round(time.Second))

	indices, err := sacarIndices(ctx, pool)
	if err != nil {
		return err
	}
	// Los índices vuelven aunque algo falle a la mitad: una base sin ellos es peor que una a medio cargar.
	defer func() {
		if errR := ponerIndices(context.WithoutCancel(ctx), pool, indices); errR != nil {
			fmt.Fprintln(os.Stderr, "seed: ¡no se pudieron recrear los índices de recetas!", errR)
			for _, ix := range indices {
				fmt.Fprintln(os.Stderr, ix.def+";")
			}
		}
	}()

	if _, err := pool.Exec(ctx, `CREATE UNLOGGED TABLE IF NOT EXISTS seed_recetas (
		id uuid, usuario_id uuid, visibilidad text, nombre text, porciones_base int,
		ingredientes jsonb, pasos jsonb, observaciones jsonb, tags text[], ingredientes_texto text,
		creada_en timestamptz, actualizada_en timestamptz, eliminado_en timestamptz)`); err != nil {
		return fmt.Errorf("tabla de staging: %w", err)
	}
	defer func() { _, _ = pool.Exec(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS seed_recetas") }()

	// Las recetas base (las usan muchas otras con [[id|texto]]) van primero, públicas.
	g.prepararBases(cuentas[0].id)
	total := 0
	var lote []receta
	enviar := func() error {
		if err := cargarRecetas(ctx, pool, lote); err != nil {
			return err
		}
		total += len(lote)
		lote = lote[:0]
		logf("recetas: %d (%s)", total, time.Since(inicio).Round(time.Second))
		return nil
	}
	lote = append(lote, g.bases...)
	for _, b := range g.bases {
		gc.observar(b)
	}
	var cols []coleccionSeed
	totalCols, totalItems, pendientes := 0, 0, 0
	enviarColecciones := func() error {
		n, err := cargarColecciones(ctx, pool, cols)
		if err != nil {
			return err
		}
		totalCols += len(cols)
		totalItems += n
		cols, pendientes = cols[:0], 0
		return nil
	}
	var propias []uuid.UUID
	for _, c := range cuentas {
		propias = propias[:0]
		for range g.cantidadDeRecetas() {
			r := g.receta(c.id)
			gc.observar(r)
			propias = append(propias, r.id)
			lote = append(lote, r)
			if len(lote) >= tanda {
				if err := enviar(); err != nil {
					return err
				}
			}
		}
		for _, col := range gc.deUsuario(c.id, propias) {
			cols = append(cols, col)
			pendientes += len(col.recetas)
		}
		if pendientes >= tandaItems {
			if err := enviarColecciones(); err != nil {
				return err
			}
		}
	}
	if len(lote) > 0 {
		if err := enviar(); err != nil {
			return err
		}
	}
	if len(cols) > 0 {
		if err := enviarColecciones(); err != nil {
			return err
		}
	}
	logf("colecciones: %d con %d recetas (%s)", totalCols, totalItems, time.Since(inicio).Round(time.Second))
	if err := cargarReferencias(ctx, pool, g.referencias); err != nil {
		return err
	}
	logf("referencias: %d (%s)", len(g.referencias), time.Since(inicio).Round(time.Second))

	if err := ponerIndices(ctx, pool, indices); err != nil {
		return err
	}
	indices = nil // ya están: el defer no hace nada
	logf("índices recreados (%s)", time.Since(inicio).Round(time.Second))
	for _, t := range []string{"usuarios", "recetas", "receta_referencias", "colecciones", "coleccion_recetas"} {
		if _, err := pool.Exec(ctx, "VACUUM (ANALYZE) "+t); err != nil {
			return fmt.Errorf("vacuum %s: %w", t, err)
		}
	}
	// El vocabulario del corrector (00009) se arma con las recetas públicas.
	if _, err := pool.Exec(ctx, "REFRESH MATERIALIZED VIEW busqueda_vocabulario"); err != nil {
		return fmt.Errorf("vocabulario de búsqueda: %w", err)
	}
	if err := informe(ctx, pool, time.Since(inicio)); err != nil {
		return err
	}
	if cfg.datos != "" {
		return escribirDatos(cfg.datos, cuentas)
	}
	return nil
}

func logf(formato string, args ...any) {
	fmt.Fprintf(os.Stderr, "seed: "+formato+"\n", args...)
}

type cuenta struct {
	id   uuid.UUID
	nick string
}

func cargarUsuarios(ctx context.Context, pool *pgxpool.Pool, cuentas []cuenta, hash string) error {
	ahora := time.Now().UTC()
	filas := make([][]any, len(cuentas))
	for i, c := range cuentas {
		filas[i] = []any{c.id, c.nick, hash, ahora}
	}
	_, err := pool.CopyFrom(ctx, pgx.Identifier{"usuarios"}, []string{"id", "nick", "password_hash", "creado_en"},
		pgx.CopyFromRows(filas))
	if err != nil {
		return fmt.Errorf("cargar usuarios: %w", err)
	}
	return nil
}

type indice struct{ nombre, def string }

// sacarIndices guarda las definiciones de los índices de recetas (salvo la PK) y
// los borra: crear un índice sobre 2M filas es mucho más rápido que mantenerlo
// fila por fila. ponerIndices los recrea con esas mismas definiciones (no se
// copia el SQL de las migraciones).
func sacarIndices(ctx context.Context, pool *pgxpool.Pool) ([]indice, error) {
	filas, err := pool.Query(ctx, `SELECT indexname, indexdef FROM pg_indexes
		WHERE schemaname = 'public' AND tablename = 'recetas' AND indexname <> 'recetas_pkey' ORDER BY indexname`)
	if err != nil {
		return nil, fmt.Errorf("leer índices: %w", err)
	}
	ixs, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (indice, error) {
		var ix indice
		err := r.Scan(&ix.nombre, &ix.def)
		return ix, err
	})
	if err != nil {
		return nil, fmt.Errorf("leer índices: %w", err)
	}
	for _, ix := range ixs {
		if _, err := pool.Exec(ctx, "DROP INDEX "+pgx.Identifier{ix.nombre}.Sanitize()); err != nil {
			return ixs, fmt.Errorf("borrar %s: %w", ix.nombre, err)
		}
	}
	return ixs, nil
}

func ponerIndices(ctx context.Context, pool *pgxpool.Pool, ixs []indice) error {
	if len(ixs) == 0 {
		return nil
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	for _, s := range []string{"SET maintenance_work_mem = '512MB'", "SET max_parallel_maintenance_workers = 4"} {
		if _, err := conn.Exec(ctx, s); err != nil {
			return err
		}
	}
	for _, ix := range ixs {
		var existe bool
		if err := conn.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", ix.nombre).Scan(&existe); err != nil {
			return err
		}
		if existe {
			continue
		}
		t := time.Now()
		if _, err := conn.Exec(ctx, ix.def); err != nil {
			return fmt.Errorf("crear %s: %w", ix.nombre, err)
		}
		logf("  índice %s (%s)", ix.nombre, time.Since(t).Round(100*time.Millisecond))
	}
	return nil
}

// cargarRecetas copia el lote a la tabla de staging y lo pasa a recetas calculando
// las columnas de búsqueda con normalizar(), la misma función que usa la app.
func cargarRecetas(ctx context.Context, pool *pgxpool.Pool, lote []receta) error {
	filas := make([][]any, len(lote))
	for i, r := range lote {
		filas[i] = []any{r.id, r.usuario, r.visibilidad, r.nombre, r.porciones, r.ingredientes, r.pasos,
			r.observaciones, r.tags, r.ingredientesTexto, r.creada, r.actualizada, r.eliminada}
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"seed_recetas"}, []string{"id", "usuario_id", "visibilidad", "nombre",
			"porciones_base", "ingredientes", "pasos", "observaciones", "tags", "ingredientes_texto", "creada_en",
			"actualizada_en", "eliminado_en"}, pgx.CopyFromRows(filas)); err != nil {
			return fmt.Errorf("copiar recetas: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO recetas (id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones,
			                     fotos, tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda,
			                     creada_en, actualizada_en, version, eliminado_en)
			SELECT id, usuario_id, visibilidad, nombre, porciones_base, ingredientes, pasos, observaciones,
			       '[]', tags, ARRAY(SELECT normalizar(t) FROM unnest(tags) WITH ORDINALITY AS x (t, n) ORDER BY n),
			       normalizar(nombre), normalizar(ingredientes_texto), creada_en, actualizada_en, 1, eliminado_en
			FROM seed_recetas`); err != nil {
			return fmt.Errorf("pasar recetas: %w", err)
		}
		_, err := tx.Exec(ctx, "TRUNCATE seed_recetas")
		return err
	})
}

func cargarReferencias(ctx context.Context, pool *pgxpool.Pool, refs [][2]uuid.UUID) error {
	filas := make([][]any, len(refs))
	for i, r := range refs {
		filas[i] = []any{r[0], r[1]}
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"receta_referencias"}, []string{"receta_id", "referenciada_id"},
		pgx.CopyFromRows(filas)); err != nil {
		return fmt.Errorf("cargar referencias: %w", err)
	}
	return nil
}

// informe imprime lo que hace falta para la Fase 5: totales, las palabras del peor
// caso del nivel 3 (en nombres de recetas públicas), la receta base más usada,
// el tiempo y el tamaño.
func informe(ctx context.Context, pool *pgxpool.Pool, duracion time.Duration) error {
	var usuariosN, recetasN, publicas, refsN int
	var maxUsada int
	var tamDB, tamRecetas, tamIndices string
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM usuarios),
		(SELECT count(*) FROM recetas),
		(SELECT count(*) FROM recetas WHERE visibilidad = 'publica' AND eliminado_en IS NULL),
		(SELECT count(*) FROM receta_referencias),
		(SELECT coalesce(max(n), 0) FROM (SELECT count(*) AS n FROM receta_referencias GROUP BY referenciada_id) x),
		pg_size_pretty(pg_database_size(current_database())),
		pg_size_pretty(pg_table_size('recetas')),
		pg_size_pretty(pg_indexes_size('recetas'))`).Scan(
		&usuariosN, &recetasN, &publicas, &refsN, &maxUsada, &tamDB, &tamRecetas, &tamIndices); err != nil {
		return fmt.Errorf("informe: %w", err)
	}
	logf("listo en %s: %d usuarios, %d recetas (%d públicas vigentes), %d referencias",
		duracion.Round(time.Second), usuariosN, recetasN, publicas, refsN)
	logf("tamaño: base %s; recetas %s + índices %s", tamDB, tamRecetas, tamIndices)
	logf("la receta base más usada la usan %d recetas", maxUsada)
	for _, p := range []string{"salsa", "pollo", "torta"} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM recetas
			WHERE eliminado_en IS NULL AND visibilidad = 'publica' AND nombre_busqueda LIKE '%' || $1 || '%'`, p).Scan(&n); err != nil {
			return err
		}
		logf("recetas públicas con %q en el nombre: %d", p, n)
	}
	return nil
}

// escribirDatos deja nicks con recetas y la contraseña para k6 (/mis/recetas con sesión).
func escribirDatos(ruta string, cuentas []cuenta) error {
	nicks := make([]string, 0, 20)
	for i := 0; i < len(cuentas) && len(nicks) < 20; i += max(1, len(cuentas)/20) {
		nicks = append(nicks, cuentas[i].nick)
	}
	b, err := json.MarshalIndent(map[string]any{"contrasena": ContrasenaSeed, "nicks": nicks}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(ruta, b, 0o600); err != nil {
		return fmt.Errorf("escribir %s: %w", ruta, err)
	}
	logf("datos para k6 en %s", ruta)
	return nil
}
