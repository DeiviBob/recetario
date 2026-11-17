// Package postgres implementa recetas.Repositorio con las queries de sqlc.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db"
	"recetario/internal/recetas"
)

// Repositorio usa la transacción del contexto si hay una (plataforma/db).
type Repositorio struct {
	pool *pgxpool.Pool
}

var _ recetas.Repositorio = (*Repositorio)(nil)

// NuevoRepositorio crea el repositorio.
func NuevoRepositorio(pool *pgxpool.Pool) *Repositorio {
	return &Repositorio{pool: pool}
}

func (r *Repositorio) q(ctx context.Context) *Queries {
	return New(db.Ejecutor(ctx, r.pool))
}

func noEncontrada(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return recetas.ErrNoEncontrada
	}
	return err
}

// EnTx implementa recetas.Repositorio.
func (r *Repositorio) EnTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return db.EnTx(ctx, r.pool, fn)
}

type contenidoJSON struct {
	ingredientes, pasos, observaciones, fotos []byte
}

func codificar(c recetas.Contenido) (contenidoJSON, error) {
	var out contenidoJSON
	var err error
	if out.ingredientes, err = json.Marshal(c.Ingredientes); err != nil {
		return out, fmt.Errorf("codificar ingredientes: %w", err)
	}
	if out.pasos, err = json.Marshal(c.Pasos); err != nil {
		return out, fmt.Errorf("codificar pasos: %w", err)
	}
	if out.observaciones, err = json.Marshal(c.Observaciones); err != nil {
		return out, fmt.Errorf("codificar observaciones: %w", err)
	}
	if out.fotos, err = json.Marshal(c.Fotos); err != nil {
		return out, fmt.Errorf("codificar fotos: %w", err)
	}
	return out, nil
}

// Crear implementa recetas.Repositorio.
func (r *Repositorio) Crear(ctx context.Context, id, usuarioID uuid.UUID, c recetas.Contenido, basadaEn *recetas.BasadaEn, ahora time.Time) error {
	j, err := codificar(c)
	if err != nil {
		return err
	}
	var basadaReceta, basadaUsuario uuid.NullUUID
	if basadaEn != nil {
		basadaReceta = uuid.NullUUID{UUID: basadaEn.RecetaID, Valid: true}
		basadaUsuario = uuid.NullUUID{UUID: basadaEn.UsuarioID, Valid: true}
	}
	err = r.q(ctx).CrearReceta(ctx, CrearRecetaParams{
		BasadaEnRecetaID:     basadaReceta,
		BasadaEnUsuarioID:    basadaUsuario,
		ID:                   id,
		UsuarioID:            usuarioID,
		Nombre:               c.Nombre,
		PorcionesBase:        int32(c.PorcionesBase), //nolint:gosec // validado ≤ PorcionesMax
		Ingredientes:         j.ingredientes,
		Pasos:                j.pasos,
		Observaciones:        j.observaciones,
		Fotos:                j.fotos,
		Tags:                 c.Tags,
		IngredientesBusqueda: recetas.NombresIngredientes(c.Ingredientes),
		CreadaEn:             ahora,
	})
	if err != nil {
		return fmt.Errorf("crear receta: %w", err)
	}
	return nil
}

// PorID implementa recetas.Repositorio.
func (r *Repositorio) PorID(ctx context.Context, id uuid.UUID) (recetas.Receta, error) {
	f, err := r.q(ctx).RecetaPorID(ctx, id)
	if err != nil {
		return recetas.Receta{}, noEncontrada(err)
	}
	return recetaDeFila(f)
}

// PorIDParaCopiar implementa recetas.Repositorio.
func (r *Repositorio) PorIDParaCopiar(ctx context.Context, id uuid.UUID) (recetas.Receta, error) {
	f, err := r.q(ctx).RecetaPorIDParaCopiar(ctx, id)
	if err != nil {
		return recetas.Receta{}, noEncontrada(err)
	}
	return recetaDeFila(RecetaPorIDRow(f))
}

func recetaDeFila(f RecetaPorIDRow) (recetas.Receta, error) {
	id := f.ID
	rec := recetas.Receta{
		ID:          f.ID,
		UsuarioID:   f.UsuarioID,
		Visibilidad: recetas.Visibilidad(f.Visibilidad),
		Contenido: recetas.Contenido{
			Nombre:        f.Nombre,
			PorcionesBase: int(f.PorcionesBase),
			Tags:          f.Tags,
		},
		CreadaEn:      f.CreadaEn,
		ActualizadaEn: f.ActualizadaEn,
		Version:       int(f.Version),
	}
	if f.BasadaEnRecetaID.Valid && f.BasadaEnUsuarioID.Valid {
		rec.BasadaEn = &recetas.BasadaEn{RecetaID: f.BasadaEnRecetaID.UUID, UsuarioID: f.BasadaEnUsuarioID.UUID}
	}
	for _, campo := range []struct {
		nombre string
		datos  []byte
		dest   any
	}{
		{"ingredientes", f.Ingredientes, &rec.Ingredientes},
		{"pasos", f.Pasos, &rec.Pasos},
		{"observaciones", f.Observaciones, &rec.Observaciones},
		{"fotos", f.Fotos, &rec.Fotos},
	} {
		if err := json.Unmarshal(campo.datos, campo.dest); err != nil {
			return recetas.Receta{}, fmt.Errorf("leer %s de la receta %s: %w", campo.nombre, id, err)
		}
	}
	return rec, nil
}

// Actualizar implementa recetas.Repositorio.
func (r *Repositorio) Actualizar(ctx context.Context, id, dueno uuid.UUID, version int, c recetas.Contenido, ahora time.Time) (int, error) {
	j, err := codificar(c)
	if err != nil {
		return 0, err
	}
	v, err := r.q(ctx).ActualizarReceta(ctx, ActualizarRecetaParams{
		ID:                   id,
		UsuarioID:            dueno,
		Version:              int32(version), //nolint:gosec // versión leída de la base
		Nombre:               c.Nombre,
		PorcionesBase:        int32(c.PorcionesBase), //nolint:gosec // validado ≤ PorcionesMax
		Ingredientes:         j.ingredientes,
		Pasos:                j.pasos,
		Observaciones:        j.observaciones,
		Fotos:                j.fotos,
		Tags:                 c.Tags,
		IngredientesBusqueda: recetas.NombresIngredientes(c.Ingredientes),
		ActualizadaEn:        ahora,
	})
	if err != nil {
		return 0, noEncontrada(err)
	}
	return int(v), nil
}

// CambiarVisibilidad implementa recetas.Repositorio.
func (r *Repositorio) CambiarVisibilidad(ctx context.Context, id, dueno uuid.UUID, version int, vis recetas.Visibilidad, ahora time.Time) (int, error) {
	v, err := r.q(ctx).CambiarVisibilidad(ctx, CambiarVisibilidadParams{
		ID:            id,
		UsuarioID:     dueno,
		Version:       int32(version), //nolint:gosec // versión leída de la base
		Visibilidad:   string(vis),
		ActualizadaEn: ahora,
	})
	if err != nil {
		return 0, noEncontrada(err)
	}
	return int(v), nil
}

// Eliminar implementa recetas.Repositorio.
func (r *Repositorio) Eliminar(ctx context.Context, id, dueno uuid.UUID, ahora time.Time) error {
	n, err := r.q(ctx).EliminarReceta(ctx, EliminarRecetaParams{ID: id, UsuarioID: dueno, EliminadoEn: ahora})
	if err != nil {
		return fmt.Errorf("eliminar receta: %w", err)
	}
	if n == 0 {
		return recetas.ErrNoEncontrada
	}
	return nil
}

// ListarDeUsuario implementa recetas.Repositorio.
func (r *Repositorio) ListarDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe recetas.Cursor, limite int) ([]recetas.Resumen, error) {
	filas, err := r.q(ctx).ListarRecetasDeUsuario(ctx, ListarRecetasDeUsuarioParams{
		UsuarioID:         usuarioID,
		CursorActualizada: antesDe.ActualizadaEn,
		CursorID:          antesDe.ID,
		Limite:            int32(limite), //nolint:gosec // acotado por el servicio
	})
	if err != nil {
		return nil, fmt.Errorf("listar recetas: %w", err)
	}
	out := make([]recetas.Resumen, len(filas))
	for i, f := range filas {
		out[i] = recetas.Resumen{
			ID:            f.ID,
			Nombre:        f.Nombre,
			Visibilidad:   recetas.Visibilidad(f.Visibilidad),
			PorcionesBase: int(f.PorcionesBase),
			Tags:          f.Tags,
			ActualizadaEn: f.ActualizadaEn,
		}
		if p, err := uuid.Parse(f.Portada); err == nil {
			out[i].Portada = &p
		}
	}
	return out, nil
}

// ListarPublicasDeUsuario implementa recetas.Repositorio.
func (r *Repositorio) ListarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID, antesDe recetas.Cursor, limite int) ([]recetas.Resumen, error) {
	filas, err := r.q(ctx).ListarPublicasDeUsuario(ctx, ListarPublicasDeUsuarioParams{
		UsuarioID:         usuarioID,
		CursorActualizada: antesDe.ActualizadaEn,
		CursorID:          antesDe.ID,
		Limite:            int32(limite), //nolint:gosec // acotado por el servicio
	})
	if err != nil {
		return nil, fmt.Errorf("listar recetas públicas: %w", err)
	}
	out := make([]recetas.Resumen, len(filas))
	for i, f := range filas {
		out[i] = recetas.Resumen{
			ID:            f.ID,
			Nombre:        f.Nombre,
			Visibilidad:   recetas.Visibilidad(f.Visibilidad),
			PorcionesBase: int(f.PorcionesBase),
			Tags:          f.Tags,
			ActualizadaEn: f.ActualizadaEn,
			Portada:       portada(f.Portada),
		}
	}
	return out, nil
}

// ContarPublicasDeUsuario implementa recetas.Repositorio.
func (r *Repositorio) ContarPublicasDeUsuario(ctx context.Context, usuarioID uuid.UUID) (int, error) {
	n, err := r.q(ctx).ContarPublicasDeUsuario(ctx, usuarioID)
	if err != nil {
		return 0, fmt.Errorf("contar recetas públicas: %w", err)
	}
	return int(n), nil
}

// ResumenesVisibles implementa recetas.Repositorio.
func (r *Repositorio) ResumenesVisibles(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) ([]recetas.ResumenDe, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	filas, err := r.q(ctx).ResumenesVisibles(ctx, ResumenesVisiblesParams{Ids: ids, Viewer: viewer})
	if err != nil {
		return nil, fmt.Errorf("resúmenes visibles: %w", err)
	}
	out := make([]recetas.ResumenDe, len(filas))
	for i, f := range filas {
		out[i] = recetas.ResumenDe{
			ID:            f.ID,
			UsuarioID:     f.UsuarioID,
			Nombre:        f.Nombre,
			PorcionesBase: int(f.PorcionesBase),
			Tags:          f.Tags,
			Portada:       portada(f.Portada),
		}
	}
	return out, nil
}

// portada convierte el mediaId de la primera foto (” si no tiene).
func portada(s string) *uuid.UUID {
	p, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &p
}

// TagsDeUsuario implementa recetas.Repositorio.
func (r *Repositorio) TagsDeUsuario(ctx context.Context, usuarioID uuid.UUID, prefijo string, limite int) ([]string, error) {
	tags, err := r.q(ctx).TagsDeUsuario(ctx, TagsDeUsuarioParams{
		UsuarioID: usuarioID,
		Prefijo:   prefijo,
		Limite:    int32(limite), //nolint:gosec // constante del servicio
	})
	if err != nil {
		return nil, fmt.Errorf("tags del usuario: %w", err)
	}
	if tags == nil {
		tags = []string{}
	}
	return tags, nil
}

// ReemplazarReferencias implementa recetas.Repositorio.
func (r *Repositorio) ReemplazarReferencias(ctx context.Context, recetaID uuid.UUID, ids []uuid.UUID) error {
	q := r.q(ctx)
	if err := q.BorrarReferencias(ctx, recetaID); err != nil {
		return fmt.Errorf("borrar referencias: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	if err := q.InsertarReferencias(ctx, InsertarReferenciasParams{RecetaID: recetaID, Ids: ids}); err != nil {
		return fmt.Errorf("insertar referencias: %w", err)
	}
	return nil
}

// ReferenciasGuardadas implementa recetas.Repositorio.
func (r *Repositorio) ReferenciasGuardadas(ctx context.Context, recetaID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q(ctx).ReferenciasGuardadas(ctx, recetaID)
	if err != nil {
		return nil, fmt.Errorf("referencias guardadas: %w", err)
	}
	return ids, nil
}

// VisiblesPara implementa recetas.Repositorio.
func (r *Repositorio) VisiblesPara(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	filas, err := r.q(ctx).VisiblesPara(ctx, VisiblesParaParams{Ids: ids, Viewer: viewer})
	if err != nil {
		return nil, fmt.Errorf("recetas visibles: %w", err)
	}
	for _, f := range filas {
		out[f.ID] = f.Nombre
	}
	return out, nil
}

// CicloDesde implementa recetas.Repositorio.
func (r *Repositorio) CicloDesde(ctx context.Context, recetaID uuid.UUID) ([]uuid.UUID, error) {
	ruta, err := r.q(ctx).CicloDesde(ctx, recetaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("buscar ciclo: %w", err)
	}
	return ruta, nil
}

// UsadaEn implementa recetas.Repositorio.
func (r *Repositorio) UsadaEn(ctx context.Context, referenciada, viewer, antesDe uuid.UUID, limite int) ([]recetas.RecetaDe, error) {
	filas, err := r.q(ctx).UsadaEnPagina(ctx, UsadaEnPaginaParams{
		ReferenciadaID: referenciada, CursorID: antesDe, Viewer: viewer,
		Limite: int32(limite), //nolint:gosec // acotado por el servicio
	})
	if err != nil {
		return nil, fmt.Errorf("usada en: %w", err)
	}
	out := make([]recetas.RecetaDe, len(filas))
	for i, f := range filas {
		out[i] = recetas.RecetaDe{ID: f.ID, Nombre: f.Nombre, UsuarioID: f.UsuarioID}
	}
	return out, nil
}

// ContarUsadaEn implementa recetas.Repositorio.
func (r *Repositorio) ContarUsadaEn(ctx context.Context, referenciada, viewer, excluirUsuario uuid.UUID, tope int) (int, int, error) {
	f, err := r.q(ctx).ContarUsadaEn(ctx, ContarUsadaEnParams{
		ReferenciadaID: referenciada, Viewer: viewer, ExcluirUsuario: excluirUsuario,
		Tope: int32(tope), //nolint:gosec // constante del servicio
	})
	if err != nil {
		return 0, 0, fmt.Errorf("contar usada en: %w", err)
	}
	return int(f.Visibles), int(f.Ocultas), nil
}

// UsadaEnVisibles implementa recetas.Repositorio.
func (r *Repositorio) UsadaEnVisibles(ctx context.Context, referenciada, viewer, excluirUsuario uuid.UUID, limite int) ([]recetas.ResumenRef, error) {
	filas, err := r.q(ctx).UsadaEnVisibles(ctx, UsadaEnVisiblesParams{
		ReferenciadaID: referenciada, Viewer: viewer, ExcluirUsuario: excluirUsuario,
		Limite: int32(limite), //nolint:gosec // constante del servicio
	})
	if err != nil {
		return nil, fmt.Errorf("usada en (visibles): %w", err)
	}
	out := make([]recetas.ResumenRef, len(filas))
	for i, f := range filas {
		out[i] = recetas.ResumenRef{ID: f.ID, Nombre: f.Nombre}
	}
	return out, nil
}

// VentanaReferenciables es cuántas públicas recientes mira primero el autocompletado
// (como la búsqueda, Fase 5: con "sal" en 93k nombres, ordenar todas costaba 140 ms).
const VentanaReferenciables = 3000

// Referenciables implementa recetas.Repositorio: las propias primero (índice por
// usuario) y, con conPublicas, las públicas de otros entre las más nuevas; si ahí
// no alcanza, por el índice trigram con bitmap scan (sin depender de estimaciones).
func (r *Repositorio) Referenciables(ctx context.Context, usuario uuid.UUID, patron string, excluir uuid.UUID, conPublicas bool, limite int) ([]recetas.RecetaDe, error) {
	var out []recetas.RecetaDe
	agregar := func(id uuid.UUID, nombre string, dueno uuid.UUID) {
		out = append(out, recetas.RecetaDe{ID: id, Nombre: nombre, UsuarioID: dueno})
	}
	propias, err := r.q(ctx).ReferenciablesPropias(ctx, ReferenciablesPropiasParams{
		Patron: patron, UsuarioID: usuario, Excluir: excluir, Limite: int32(limite), //nolint:gosec // constante
	})
	if err != nil {
		return nil, fmt.Errorf("referenciables propias: %w", err)
	}
	for _, f := range propias {
		agregar(f.ID, f.Nombre, f.UsuarioID)
	}
	faltan := limite - len(out)
	if !conPublicas || faltan <= 0 {
		return out, nil
	}
	ventana, err := r.q(ctx).ReferenciablesPublicasVentana(ctx, ReferenciablesPublicasVentanaParams{
		Ventana: VentanaReferenciables, Patron: patron, UsuarioID: usuario, Excluir: excluir,
		Limite: int32(faltan),
	})
	if err != nil {
		return nil, fmt.Errorf("referenciables públicas: %w", err)
	}
	if len(ventana) == faltan {
		for _, f := range ventana {
			agregar(f.ID, f.Nombre, f.UsuarioID)
		}
		return out, nil
	}
	err = db.EnTx(ctx, r.pool, func(ctx context.Context) error {
		ej := db.Ejecutor(ctx, r.pool)
		for _, s := range []string{"SET LOCAL enable_indexscan = off", "SET LOCAL enable_seqscan = off", "SET TRANSACTION READ ONLY"} {
			if _, err := ej.Exec(ctx, s); err != nil {
				return err
			}
		}
		filas, err := New(ej).ReferenciablesPublicasIndice(ctx, ReferenciablesPublicasIndiceParams{
			Patron: patron, UsuarioID: usuario, Excluir: excluir, Limite: int32(faltan), //nolint:gosec // ≤ limite
		})
		for _, f := range filas {
			agregar(f.ID, f.Nombre, f.UsuarioID)
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("referenciables públicas (índice): %w", err)
	}
	return out, nil
}

// ContarVigentesDe implementa recetas.Repositorio.
func (r *Repositorio) ContarVigentesDe(ctx context.Context, usuarioID uuid.UUID, tope int) (int, error) {
	n, err := r.q(ctx).ContarVigentesDeUsuario(ctx, ContarVigentesDeUsuarioParams{
		UsuarioID: usuarioID, Tope: int32(tope), //nolint:gosec // constante del servicio
	})
	if err != nil {
		return 0, fmt.Errorf("contar recetas: %w", err)
	}
	return int(n), nil
}

// BloquearDeCuenta implementa recetas.Repositorio.
func (r *Repositorio) BloquearDeCuenta(ctx context.Context, usuarioID uuid.UUID) error {
	if err := r.q(ctx).BloquearRecetasDeCuenta(ctx, usuarioID); err != nil {
		return fmt.Errorf("bloquear recetas: %w", err)
	}
	return nil
}

// AnonimizarPublicas implementa recetas.Repositorio.
func (r *Repositorio) AnonimizarPublicas(ctx context.Context, usuarioID, anonimo uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q(ctx).AnonimizarPublicas(ctx, AnonimizarPublicasParams{Anonimo: anonimo, UsuarioID: usuarioID})
	if err != nil {
		return nil, fmt.Errorf("anonimizar públicas: %w", err)
	}
	return ids, nil
}

// ReasignarBasadaEn implementa recetas.Repositorio.
func (r *Repositorio) ReasignarBasadaEn(ctx context.Context, usuarioID, anonimo uuid.UUID) error {
	if err := r.q(ctx).ReasignarBasadaEn(ctx, ReasignarBasadaEnParams{
		Anonimo:   uuid.NullUUID{UUID: anonimo, Valid: true},
		UsuarioID: uuid.NullUUID{UUID: usuarioID, Valid: true},
	}); err != nil {
		return fmt.Errorf("reasignar basada en: %w", err)
	}
	return nil
}

// EliminarVigentesDe implementa recetas.Repositorio.
func (r *Repositorio) EliminarVigentesDe(ctx context.Context, usuarioID uuid.UUID, ahora time.Time) error {
	if err := r.q(ctx).EliminarVigentesDeUsuario(ctx, EliminarVigentesDeUsuarioParams{EliminadoEn: ahora, UsuarioID: usuarioID}); err != nil {
		return fmt.Errorf("eliminar recetas del usuario: %w", err)
	}
	return nil
}
