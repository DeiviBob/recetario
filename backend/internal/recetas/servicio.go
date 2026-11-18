package recetas

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"recetario/internal/plataforma/ids"
)

// Paginación de "mis recetas" y sugerencias de tags.
const (
	LimitePorDefecto = 20
	LimiteMax        = 50
	TagsSugeridosMax = 10
	// ReferenciablesMax es cuántas recetas sugiere el autocompletado de [[.
	ReferenciablesMax = 10
	// ReferenciablesConPublicas es el largo de q desde el que se buscan también las
	// públicas (el índice trigram necesita al menos 3 caracteres).
	ReferenciablesConPublicas = 3
)

// ErrLimiteInvalido indica que el tamaño de página pedido está fuera de 1..LimiteMax.
var ErrLimiteInvalido = nuevoError("limite_invalido")

// IngredienteEscalado es un ingrediente con su cantidad para las porciones pedidas.
type IngredienteEscalado struct {
	Ingrediente
	CantidadEscalada    *float64
	CantidadMaxEscalada *float64
	CantidadMostrada    *string
}

// Detalle es lo que se devuelve al leer una receta: el agregado más datos
// calculados que no se guardan (ARQUITECTURA §13.6 y §13.11).
type Detalle struct {
	Receta
	AutorNick         string
	PorcionesElegidas int
	Escalados         []IngredienteEscalado
	// Referencias son los ids que usa, en orden de aparición (spec §1, derivado).
	Referencias []uuid.UUID
	// ReferenciasResueltas según quien mira (R8).
	ReferenciasResueltas map[uuid.UUID]ReferenciaResuelta
	// BasadaEnResuelta es la original de una copia según quien mira (nil si no es copia).
	BasadaEnResuelta *BasadaEnResuelta
	// Avisos solo al guardar (R6).
	Avisos []Aviso
}

// BasadaEnResuelta es cómo ve quien mira la receta de la que es copia ("Basada en …
// de @nick"). Si no la puede ver, solo Disponible = false, sin nombre ni autor (R8).
type BasadaEnResuelta struct {
	Disponible bool
	Nombre     string
	AutorNick  string
}

// RecetaQueUsa es una receta de "Usada en" con el nick de su autor.
type RecetaQueUsa struct {
	ID        uuid.UUID
	Nombre    string
	AutorNick string
}

// PaginaUsadaEn es una página de "Usada en". SiguienteCursor vacío = no hay más.
type PaginaUsadaEn struct {
	Recetas         []RecetaQueUsa
	SiguienteCursor string
}

// Referenciable es una sugerencia del autocompletado de [[.
type Referenciable struct {
	ID        uuid.UUID
	Nombre    string
	AutorNick string
	EsMia     bool
}

// Pagina de "mis recetas". SiguienteCursor vacío = no hay más.
type Pagina struct {
	Recetas         []Resumen
	SiguienteCursor string
}

// Servicio son los casos de uso de recetas. La autorización vive acá (CLAUDE.md regla 5):
// el usuario siempre sale de la sesión (R14).
type Servicio struct {
	repo     Repositorio
	autores  Autores
	fotos    Fotos
	buscador Buscador
	reloj    func() time.Time
}

// NuevoServicio crea el servicio. reloj es time.Now en main.
func NuevoServicio(repo Repositorio, autores Autores, fotos Fotos, buscador Buscador, reloj func() time.Time) *Servicio {
	return &Servicio{repo: repo, autores: autores, fotos: fotos, buscador: buscador, reloj: reloj}
}

// PuedeVerReceta dice si viewer puede ver la receta (propia o pública, no borrada).
// Lo usa media para servir las fotos con la misma visibilidad (R9).
func (s *Servicio) PuedeVerReceta(ctx context.Context, viewer uuid.UUID, conSesion bool, id uuid.UUID) (bool, error) {
	r, err := s.repo.PorID(ctx, id)
	if errors.Is(err, ErrNoEncontrada) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return r.PuedeVer(viewer, conSesion), nil
}

// asociarFotos deja en la receta las fotos del contenido (ARQUITECTURA §5 paso 8),
// en la transacción del guardado. Si alguna no se puede usar → 422 foto_invalida
// en su campo y la transacción se deshace.
func (s *Servicio) asociarFotos(ctx context.Context, usuario, id uuid.UUID, fotos []Foto) error {
	invalidos, err := s.fotos.Asociar(ctx, usuario, id, MediaIDs(fotos))
	if err != nil {
		return fmt.Errorf("asociar fotos: %w", err)
	}
	if len(invalidos) == 0 {
		return nil
	}
	var v ErrorValidacion
	for i, f := range fotos {
		if contiene(invalidos, f.MediaID) {
			v.agregar(fmt.Sprintf("fotos[%d].mediaId", i), ErrFotoInvalida)
		}
	}
	return &v
}

func (s *Servicio) ahora() time.Time {
	return s.reloj().UTC().Truncate(time.Microsecond)
}

// RecetasPorUsuarioMax es el tope por defecto de recetas vigentes (privadas y públicas)
// por usuario (ARQUITECTURA §5 y §13.30): acota lo que bloquea y escribe el borrado de
// cuenta. El que vale es usuarios.tope_recetas (DEFAULT 5000 en la migración 00015, que
// un test compara con esta constante); la cuenta de sistema no tiene (§13.38).
const RecetasPorUsuarioMax = 5000

// AnonimizarOEliminarDe es la parte de recetas del borrado de cuenta (ARQUITECTURA §9),
// en la transacción de usuarios. Bloquea primero (en orden de id) y después escribe:
// con conservarPublicas, las públicas vigentes y su media pasan a anonimo (R15, sin
// tocar actualizada_en ni version); basadaEn deja de apuntar al usuario (siempre); el
// resto se borra y su media queda libre para la limpieza. receta_referencias no se toca:
// las borradas se filtran por eliminado_en y se muestran como "no disponible" (R8).
func (s *Servicio) AnonimizarOEliminarDe(ctx context.Context, usuario uuid.UUID, conservarPublicas bool, anonimo uuid.UUID) error {
	return s.repo.EnTx(ctx, func(ctx context.Context) error {
		if err := s.repo.BloquearDeCuenta(ctx, usuario); err != nil {
			return err
		}
		var conservadas []uuid.UUID
		if conservarPublicas {
			var err error
			if conservadas, err = s.repo.AnonimizarPublicas(ctx, usuario, anonimo); err != nil {
				return err
			}
		}
		if err := s.repo.ReasignarBasadaEn(ctx, usuario, anonimo); err != nil {
			return err
		}
		if err := s.repo.EliminarVigentesDe(ctx, usuario, s.ahora()); err != nil {
			return err
		}
		if err := s.fotos.TransferirA(ctx, conservadas, anonimo); err != nil {
			return fmt.Errorf("transferir fotos: %w", err)
		}
		if err := s.fotos.LiberarDe(ctx, usuario); err != nil {
			return fmt.Errorf("liberar fotos: %w", err)
		}
		return nil
	})
}

// Crear guarda una receta nueva del usuario de la sesión. Siempre privada (R12).
func (s *Servicio) Crear(ctx context.Context, usuario uuid.UUID, autenticado bool, c Contenido) (Detalle, error) {
	if !autenticado {
		return Detalle{}, ErrNoAutenticado
	}
	listo, err := PrepararContenido(c, ids.Nuevo)
	if err != nil {
		return Detalle{}, err
	}
	var d Detalle
	err = s.repo.EnTx(ctx, func(ctx context.Context) error {
		if err := s.bloquearAlta(ctx, usuario); err != nil {
			return err
		}
		d, err = s.insertar(ctx, usuario, listo, nil)
		return err
	})
	return d, err
}

// bloquearAlta bloquea la cuenta y verifica el tope (ARQUITECTURA §5 paso 1). La cuenta
// bloqueada serializa las altas del usuario (tope) y espera a un borrado de cuenta en
// curso: después de esperarlo, la cuenta ya no está vigente. Es lo primero que bloquea
// un alta, como el borrado (usuario → recetas → media, §9).
func (s *Servicio) bloquearAlta(ctx context.Context, usuario uuid.UUID) error {
	vigente, tope, err := s.autores.BloquearVigente(ctx, usuario)
	if err != nil {
		return err
	}
	if !vigente {
		return ErrNoAutenticado
	}
	if tope == nil {
		return nil // cuenta de sistema: sin tope, no se cuenta
	}
	n, err := s.repo.ContarVigentesDe(ctx, usuario, *tope)
	if err != nil {
		return err
	}
	if n >= *tope {
		return &ErrorValidacion{Campos: []CampoInvalido{{Campo: "recetas", Err: ErrDemasiadasRecetas}}}
	}
	return nil
}

// insertar guarda el contenido ya preparado como receta nueva del usuario (con la
// cuenta ya bloqueada): referencias, fila, fotos y derivados, en la transacción del contexto.
func (s *Servicio) insertar(ctx context.Context, usuario uuid.UUID, listo Contenido, basadaEn *BasadaEn) (Detalle, error) {
	// Al crear no hay id propio todavía (R5 no puede pasar) ni referencias previas.
	refs, err := s.validarReferencias(ctx, usuario, uuid.Nil, listo, nil)
	if err != nil {
		return Detalle{}, err
	}
	id, err := ids.Nuevo()
	if err != nil {
		return Detalle{}, err
	}
	if err := s.repo.Crear(ctx, id, usuario, listo, basadaEn, s.ahora()); err != nil {
		return Detalle{}, err
	}
	if err := s.asociarFotos(ctx, usuario, id, listo.Fotos); err != nil {
		return Detalle{}, err
	}
	return s.guardarDerivados(ctx, usuario, id, refs)
}

// Copiar guarda una copia privada de una receta que el usuario puede ver (propia o
// pública; si no → ErrNoEncontrada, como la lectura), con basadaEn = la receta copiada
// (la inmediata) y su autor (Fase 8, ARQUITECTURA §5 "Copia").
//
// Orden de bloqueos: la cuenta de quien copia (tope) y después la original (FOR SHARE,
// para que sus fotos no cambien mientras se duplican), como el borrado de cuenta
// (usuario → recetas → media). Al revés, copiar una propia mientras se borra la cuenta
// sería un deadlock. Las referencias que quien copia no puede ver pasan a texto
// (§13.33); las fotos son filas nuevas de media con los mismos archivos.
func (s *Servicio) Copiar(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID) (Detalle, error) {
	if !autenticado {
		return Detalle{}, ErrNoAutenticado
	}
	var d Detalle
	err := s.repo.EnTx(ctx, func(ctx context.Context) error {
		if err := s.bloquearAlta(ctx, usuario); err != nil {
			return err
		}
		original, err := s.repo.PorIDParaCopiar(ctx, id)
		if err != nil {
			return err
		}
		if !original.PuedeVer(usuario, true) {
			return ErrNoEncontrada
		}
		c, err := s.contenidoParaCopia(ctx, usuario, original)
		if err != nil {
			return err
		}
		listo, err := PrepararContenido(c, ids.Nuevo)
		if err != nil {
			return err
		}
		d, err = s.insertar(ctx, usuario, listo, &BasadaEn{RecetaID: original.ID, UsuarioID: original.UsuarioID})
		return err
	})
	return d, err
}

// contenidoParaCopia es el contenido de original como lo puede guardar usuario: sin las
// referencias que no ve (quedan como texto) y con sus propias copias de las fotos.
func (s *Servicio) contenidoParaCopia(ctx context.Context, usuario uuid.UUID, original Receta) (Contenido, error) {
	refs := IDsDe(ReferenciasDe(original.Contenido))
	visibles, err := s.repo.VisiblesPara(ctx, usuario, refs)
	if err != nil {
		return Contenido{}, err
	}
	quitar := map[uuid.UUID]bool{}
	for _, r := range refs {
		if _, ok := visibles[r]; !ok {
			quitar[r] = true
		}
	}
	c := QuitarReferencias(original.Contenido, quitar)

	nuevas, err := s.fotos.Duplicar(ctx, usuario, original.ID, MediaIDs(original.Fotos))
	if err != nil {
		return Contenido{}, fmt.Errorf("duplicar fotos: %w", err)
	}
	c.Fotos = make([]Foto, 0, len(original.Fotos))
	for _, f := range original.Fotos {
		// Con la original bloqueada todas siguen en ella; si alguna faltara, no se copia.
		if nueva, ok := nuevas[f.MediaID]; ok {
			f.MediaID = nueva
			c.Fotos = append(c.Fotos, f)
		}
	}
	return c, nil
}

// validarReferencias aplica R4 y R5 al contenido ya preparado: no se referencia a sí
// misma, no pasa el tope y cada id **nuevo** (que no estaba en previas) es una receta
// que el autor puede ver. Las que ya estaban y dejaron de ser visibles se aceptan:
// se muestran como "no disponible" (ARQUITECTURA §13.14). Devuelve los ids a guardar.
func (s *Servicio) validarReferencias(ctx context.Context, autor, propia uuid.UUID, c Contenido, previas []uuid.UUID) ([]uuid.UUID, error) {
	refs := ReferenciasDe(c)
	if err := ValidarReferencias(refs, propia); err != nil {
		return nil, err
	}
	var nuevas []uuid.UUID
	for _, r := range refs {
		if !contiene(previas, r.ID) {
			nuevas = append(nuevas, r.ID)
		}
	}
	visibles, err := s.repo.VisiblesPara(ctx, autor, nuevas)
	if err != nil {
		return nil, err
	}
	var v ErrorValidacion
	for _, r := range refs {
		if _, ok := visibles[r.ID]; !ok && !contiene(previas, r.ID) {
			v.agregarRef(r.Campo, ErrReferenciaInvalida, r.ID)
		}
	}
	if len(v.Campos) > 0 {
		return nil, &v
	}
	return IDsDe(refs), nil
}

// guardarDerivados reescribe receta_referencias, busca ciclos (R6) y devuelve la
// receta guardada con sus avisos. Corre en la transacción del guardado.
func (s *Servicio) guardarDerivados(ctx context.Context, autor, id uuid.UUID, refs []uuid.UUID) (Detalle, error) {
	if err := s.repo.ReemplazarReferencias(ctx, id, refs); err != nil {
		return Detalle{}, err
	}
	avisos := []Aviso{}
	if len(refs) > 0 {
		ruta, err := s.repo.CicloDesde(ctx, id)
		if err != nil {
			return Detalle{}, err
		}
		if len(ruta) > 0 {
			visibles, err := s.repo.VisiblesPara(ctx, autor, ruta)
			if err != nil {
				return Detalle{}, err
			}
			avisos = append(avisos, AvisoDeCiclo(ruta, visibles))
		}
	}
	d, err := s.Obtener(ctx, autor, true, id, nil)
	if err != nil {
		return Detalle{}, err
	}
	d.Avisos = avisos
	return d, nil
}

// Obtener lee una receta. Si quien mira no puede verla → ErrNoEncontrada (404, no 403:
// no se filtra que existe). porciones nil = las de la receta.
func (s *Servicio) Obtener(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, porciones *int) (Detalle, error) {
	r, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Detalle{}, err
	}
	if !r.PuedeVer(usuario, autenticado) {
		return Detalle{}, ErrNoEncontrada
	}
	elegidas := r.PorcionesBase
	if porciones != nil {
		elegidas = *porciones
	}
	return s.detalle(ctx, r, elegidas, viewerDe(usuario, autenticado))
}

// viewerDe es el usuario para los filtros de visibilidad: sin sesión, uuid.Nil
// (no hay recetas de ese usuario, así que solo ve las públicas).
func viewerDe(usuario uuid.UUID, autenticado bool) uuid.UUID {
	if !autenticado {
		return uuid.Nil
	}
	return usuario
}

func (s *Servicio) detalle(ctx context.Context, r Receta, elegidas int, viewer uuid.UUID) (Detalle, error) {
	escalados := make([]IngredienteEscalado, len(r.Ingredientes))
	for i, ing := range r.Ingredientes {
		texto, err := CantidadMostrada(ing.Cantidad, ing.CantidadMax, ing.Unidad, r.PorcionesBase, elegidas)
		if err != nil {
			return Detalle{}, &ErrorValidacion{Campos: []CampoInvalido{{Campo: "porciones", Err: err}}}
		}
		e := IngredienteEscalado{Ingrediente: ing, CantidadMostrada: texto}
		if ing.Cantidad != nil {
			v, _ := Escalar(*ing.Cantidad, r.PorcionesBase, elegidas)
			e.CantidadEscalada = &v
		}
		if ing.CantidadMax != nil {
			v, _ := Escalar(*ing.CantidadMax, r.PorcionesBase, elegidas)
			e.CantidadMaxEscalada = &v
		}
		escalados[i] = e
	}
	if len(r.Ingredientes) == 0 {
		// Sin ingredientes igual se validan las porciones pedidas.
		if _, err := Escalar(1, r.PorcionesBase, elegidas); err != nil {
			return Detalle{}, &ErrorValidacion{Campos: []CampoInvalido{{Campo: "porciones", Err: err}}}
		}
	}
	nick, err := s.autores.NickDe(ctx, r.UsuarioID)
	if err != nil {
		return Detalle{}, fmt.Errorf("autor de la receta: %w", err)
	}
	refs := IDsDe(ReferenciasDe(r.Contenido))
	// La original de una copia se resuelve en la misma consulta que las referencias.
	consultar := refs
	if r.BasadaEn != nil {
		consultar = append(slices.Clone(refs), r.BasadaEn.RecetaID)
	}
	visibles, err := s.repo.VisiblesPara(ctx, viewer, consultar)
	if err != nil {
		return Detalle{}, err
	}
	resueltas := make(map[uuid.UUID]ReferenciaResuelta, len(refs))
	ocultas := map[uuid.UUID]bool{}
	for _, id := range refs {
		nombre, ok := visibles[id]
		resueltas[id] = ReferenciaResuelta{Disponible: ok, Nombre: nombre}
		if !ok {
			ocultas[id] = true
		}
	}
	// Quien no es el autor no recibe el id de las que no ve (R8, §13.37). El autor sí:
	// las necesita para editar (§13.14).
	if viewer != r.UsuarioID && len(ocultas) > 0 {
		var mapa map[uuid.UUID]uuid.UUID
		r.Contenido, refs, mapa = OcultarReferencias(r.Contenido, refs, ocultas)
		for real, oculta := range mapa {
			delete(resueltas, real)
			resueltas[oculta] = ReferenciaResuelta{}
		}
	}
	basada, err := s.resolverBasadaEn(ctx, &r, visibles)
	if err != nil {
		return Detalle{}, err
	}
	return Detalle{
		Receta: r, AutorNick: nick, PorcionesElegidas: elegidas, Escalados: escalados,
		Referencias: refs, ReferenciasResueltas: resueltas, BasadaEnResuelta: basada, Avisos: []Aviso{},
	}, nil
}

// resolverBasadaEn arma "Basada en … de @nick" para quien mira (visibles = lo que ve).
// Si no ve la original (privada ajena o borrada), la respuesta no lleva ni su id ni el
// de su autor: r.BasadaEn queda nil y solo Disponible = false (R8, §13.4). En la base
// no cambia nada. nil si no es una copia.
func (s *Servicio) resolverBasadaEn(ctx context.Context, r *Receta, visibles map[uuid.UUID]string) (*BasadaEnResuelta, error) {
	if r.BasadaEn == nil {
		return nil, nil
	}
	nombre, ok := visibles[r.BasadaEn.RecetaID]
	if !ok {
		r.BasadaEn = nil
		return &BasadaEnResuelta{}, nil
	}
	nick, err := s.autores.NickDe(ctx, r.BasadaEn.UsuarioID)
	if err != nil {
		return nil, fmt.Errorf("autor de la original: %w", err)
	}
	return &BasadaEnResuelta{Disponible: true, Nombre: nombre, AutorNick: nick}, nil
}

// propia lee la receta y verifica que el usuario sea el dueño (R12): si no la
// puede ver → ErrNoEncontrada; si la ve pero no es suya → ErrSinPermiso.
func (s *Servicio) propia(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID) (Receta, error) {
	if !autenticado {
		return Receta{}, ErrNoAutenticado
	}
	r, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Receta{}, err
	}
	if !r.PuedeVer(usuario, true) {
		return Receta{}, ErrNoEncontrada
	}
	if r.UsuarioID != usuario {
		return Receta{}, ErrSinPermiso
	}
	return r, nil
}

// conflicto explica por qué una escritura no tocó ninguna fila: 404 si la borraron
// mientras tanto, 403 si ya no es de usuario (el borrado de cuenta la pasó a anonimo,
// ARQUITECTURA §9) o 409 con la versión vigente.
func (s *Servicio) conflicto(ctx context.Context, usuario, id uuid.UUID) error {
	r, err := s.repo.PorID(ctx, id)
	if err != nil {
		return err
	}
	if r.UsuarioID != usuario {
		if !r.PuedeVer(usuario, true) {
			return ErrNoEncontrada
		}
		return ErrSinPermiso
	}
	return &ConflictoVersion{VersionActual: r.Version}
}

// conflictoBorrado es conflicto para Eliminar, que no lleva version: 404 si ya no está,
// 403 si ya no es de usuario.
func (s *Servicio) conflictoBorrado(ctx context.Context, usuario, id uuid.UUID) error {
	if err := s.conflicto(ctx, usuario, id); !errors.Is(err, ErrConflictoVersion) {
		return err
	}
	return ErrNoEncontrada
}

// Actualizar reemplaza el contenido de una receta propia si version coincide (R13).
func (s *Servicio) Actualizar(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, version int, c Contenido) (Detalle, error) {
	var d Detalle
	err := s.repo.EnTx(ctx, func(ctx context.Context) error {
		r, err := s.propia(ctx, usuario, autenticado, id)
		if err != nil {
			return err
		}
		listo, err := PrepararContenido(c, ids.Nuevo)
		if err != nil {
			return err
		}
		previas, err := s.repo.ReferenciasGuardadas(ctx, id)
		if err != nil {
			return err
		}
		refs, err := s.validarReferencias(ctx, usuario, id, listo, previas)
		if err != nil {
			return err
		}
		if r.Version != version {
			return &ConflictoVersion{VersionActual: r.Version}
		}
		if _, err := s.repo.Actualizar(ctx, id, usuario, version, listo, s.ahora()); errors.Is(err, ErrNoEncontrada) {
			return s.conflicto(ctx, usuario, id)
		} else if err != nil {
			return err
		}
		if err := s.asociarFotos(ctx, usuario, id, listo.Fotos); err != nil {
			return err
		}
		d, err = s.guardarDerivados(ctx, usuario, id, refs)
		return err
	})
	return d, err
}

// enUso devuelve *RecetaEnUso si recetas no borradas usan id (sin contar las de
// excluirUsuario; uuid.Nil = todas), o nil. dueño es quien ve la lista.
func (s *Servicio) enUso(ctx context.Context, id, dueno, excluirUsuario uuid.UUID) error {
	visibles, ocultas, err := s.repo.ContarUsadaEn(ctx, id, dueno, excluirUsuario, UsadaEnTope+1)
	if err != nil {
		return err
	}
	if visibles+ocultas == 0 {
		return nil
	}
	masDe := visibles > UsadaEnTope || ocultas > UsadaEnTope
	visibles, ocultas = min(visibles, UsadaEnTope), min(ocultas, UsadaEnTope)
	lista, err := s.repo.UsadaEnVisibles(ctx, id, dueno, excluirUsuario, UsadaEnMax)
	if err != nil {
		return err
	}
	return &RecetaEnUso{UsadaEn: lista, Visibles: visibles, Ocultas: ocultas, MasDe: masDe}
}

// CambiarVisibilidad pasa una receta propia a privada o pública. También usa version (R13).
//
// Al pasar de pública a privada, si la usan recetas de otras personas (que dejarían
// de verla) y no viene confirmar → *RecetaEnUso (ARQUITECTURA §13.16). Las propias no
// cuentan: el dueño la sigue viendo.
func (s *Servicio) CambiarVisibilidad(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, version int, v Visibilidad, confirmar bool) (Detalle, error) {
	var d Detalle
	err := s.repo.EnTx(ctx, func(ctx context.Context) error {
		r, err := s.propia(ctx, usuario, autenticado, id)
		if err != nil {
			return err
		}
		if !v.Valida() {
			return &ErrorValidacion{Campos: []CampoInvalido{{Campo: "visibilidad", Err: ErrVisibilidadInvalida}}}
		}
		if r.Version != version {
			return &ConflictoVersion{VersionActual: r.Version}
		}
		if r.Visibilidad == Publica && v == Privada && !confirmar {
			if err := s.enUso(ctx, id, usuario, usuario); err != nil {
				return err
			}
		}
		if _, err := s.repo.CambiarVisibilidad(ctx, id, usuario, version, v, s.ahora()); errors.Is(err, ErrNoEncontrada) {
			return s.conflicto(ctx, usuario, id)
		} else if err != nil {
			return err
		}
		d, err = s.Obtener(ctx, usuario, true, id, nil)
		return err
	})
	return d, err
}

// Eliminar borra (soft delete) una receta propia. Si otras recetas la usan y no
// viene confirmar → *RecetaEnUso (R7). Las referencias a ella quedan "no disponible".
func (s *Servicio) Eliminar(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, confirmar bool) error {
	return s.repo.EnTx(ctx, func(ctx context.Context) error {
		if _, err := s.propia(ctx, usuario, autenticado, id); err != nil {
			return err
		}
		if !confirmar {
			if err := s.enUso(ctx, id, usuario, uuid.Nil); err != nil {
				return err
			}
		}
		if err := s.repo.Eliminar(ctx, id, usuario, s.ahora()); errors.Is(err, ErrNoEncontrada) {
			return s.conflictoBorrado(ctx, usuario, id)
		} else if err != nil {
			return err
		}
		return nil
	})
}

// UsadaEn lista las recetas que quien mira puede ver que usan id ("Usada en"), de la
// más nueva a la más vieja. Si no puede ver la receta → ErrNoEncontrada.
func (s *Servicio) UsadaEn(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, cursor string, limite int) (PaginaUsadaEn, error) {
	limite, err := validarLimite(limite)
	if err != nil {
		return PaginaUsadaEn{}, err
	}
	antesDe := uuid.Max
	if cursor != "" {
		if antesDe, err = decodificarCursorID(cursor); err != nil {
			return PaginaUsadaEn{}, err
		}
	}
	r, err := s.repo.PorID(ctx, id)
	if err != nil {
		return PaginaUsadaEn{}, err
	}
	if !r.PuedeVer(usuario, autenticado) {
		return PaginaUsadaEn{}, ErrNoEncontrada
	}
	filas, err := s.repo.UsadaEn(ctx, id, viewerDe(usuario, autenticado), antesDe, limite+1)
	if err != nil {
		return PaginaUsadaEn{}, err
	}
	var p PaginaUsadaEn
	if len(filas) > limite {
		filas = filas[:limite]
		p.SiguienteCursor = codificarCursorID(filas[limite-1].ID)
	}
	nicks, err := s.nicksDe(ctx, filas)
	if err != nil {
		return PaginaUsadaEn{}, err
	}
	p.Recetas = make([]RecetaQueUsa, len(filas))
	for i, f := range filas {
		p.Recetas[i] = RecetaQueUsa{ID: f.ID, Nombre: f.Nombre, AutorNick: nicks[f.UsuarioID]}
	}
	return p, nil
}

// Referenciables sugiere recetas para el autocompletado de [[ (provisorio hasta la
// búsqueda de la Fase 5): por nombre, sin tildes ni mayúsculas. Con q de menos de
// ReferenciablesConPublicas caracteres, solo las propias.
func (s *Servicio) Referenciables(ctx context.Context, usuario uuid.UUID, autenticado bool, q string, excluir uuid.UUID) ([]Referenciable, error) {
	if !autenticado {
		return nil, ErrNoAutenticado
	}
	q = limpiar(q)
	conPublicas := utf8.RuneCountInString(q) >= ReferenciablesConPublicas
	filas, err := s.repo.Referenciables(ctx, usuario, EscaparLike(q), excluir, conPublicas, ReferenciablesMax)
	if err != nil {
		return nil, err
	}
	nicks, err := s.nicksDe(ctx, filas)
	if err != nil {
		return nil, err
	}
	out := make([]Referenciable, len(filas))
	for i, f := range filas {
		out[i] = Referenciable{ID: f.ID, Nombre: f.Nombre, AutorNick: nicks[f.UsuarioID], EsMia: f.UsuarioID == usuario}
	}
	return out, nil
}

// nicksDe trae los nicks de los dueños de filas en una sola consulta.
func (s *Servicio) nicksDe(ctx context.Context, filas []RecetaDe) (map[uuid.UUID]string, error) {
	var duenos []uuid.UUID
	for _, f := range filas {
		if !contiene(duenos, f.UsuarioID) {
			duenos = append(duenos, f.UsuarioID)
		}
	}
	nicks, err := s.autores.NicksDe(ctx, duenos)
	if err != nil {
		return nil, fmt.Errorf("autores: %w", err)
	}
	return nicks, nil
}

// EscaparLike escapa los comodines de LIKE (% _ y la barra) para buscar el texto tal cual.
func EscaparLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func validarLimite(limite int) (int, error) {
	if limite == 0 {
		return LimitePorDefecto, nil
	}
	if limite < 1 || limite > LimiteMax {
		return 0, &ErrorValidacion{Campos: []CampoInvalido{{Campo: "limite", Err: ErrLimiteInvalido}}}
	}
	return limite, nil
}

func codificarCursorID(id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id.String()))
}

func decodificarCursorID(s string) (uuid.UUID, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return uuid.Nil, ErrCursorInvalido
	}
	id, err := uuid.Parse(string(b))
	if err != nil {
		return uuid.Nil, ErrCursorInvalido
	}
	return id, nil
}

// ListarMias devuelve una página de las recetas del usuario, de la más
// recientemente actualizada a la más vieja. cursor "" = primera página.
func (s *Servicio) ListarMias(ctx context.Context, usuario uuid.UUID, autenticado bool, cursor string, limite int) (Pagina, error) {
	if !autenticado {
		return Pagina{}, ErrNoAutenticado
	}
	limite, err := validarLimite(limite)
	if err != nil {
		return Pagina{}, err
	}
	antesDe := primeraPagina
	if cursor != "" {
		c, err := DecodificarCursor(cursor)
		if err != nil {
			return Pagina{}, err
		}
		antesDe = c
	}
	// Se pide uno de más para saber si hay otra página sin un COUNT.
	filas, err := s.repo.ListarDeUsuario(ctx, usuario, antesDe, limite+1)
	if err != nil {
		return Pagina{}, err
	}
	p := Pagina{Recetas: filas}
	if len(filas) > limite {
		p.Recetas = filas[:limite]
		ultima := p.Recetas[limite-1]
		p.SiguienteCursor = CodificarCursor(Cursor{ActualizadaEn: ultima.ActualizadaEn, ID: ultima.ID})
	}
	return p, nil
}

// ListarPublicasDe devuelve una página de las recetas públicas del perfil nick (con o
// sin '@'), de la más recientemente actualizada a la más vieja. Lo mismo para todos,
// también para el dueño: es lo que ve otra persona. Perfil inexistente → ErrNoEncontrada.
func (s *Servicio) ListarPublicasDe(ctx context.Context, nick, cursor string, limite int) (Pagina, error) {
	limite, err := validarLimite(limite)
	if err != nil {
		return Pagina{}, err
	}
	antesDe := primeraPagina
	if cursor != "" {
		c, err := DecodificarCursor(cursor)
		if err != nil {
			return Pagina{}, err
		}
		antesDe = c
	}
	usuario, ok, err := s.autores.IDPublicoDeNick(ctx, nick)
	if err != nil {
		return Pagina{}, fmt.Errorf("perfil: %w", err)
	}
	if !ok {
		return Pagina{}, ErrNoEncontrada
	}
	filas, err := s.repo.ListarPublicasDeUsuario(ctx, usuario, antesDe, limite+1)
	if err != nil {
		return Pagina{}, err
	}
	p := Pagina{Recetas: filas}
	if len(filas) > limite {
		p.Recetas = filas[:limite]
		ultima := p.Recetas[limite-1]
		p.SiguienteCursor = CodificarCursor(Cursor{ActualizadaEn: ultima.ActualizadaEn, ID: ultima.ID})
	}
	return p, nil
}

// ContarPublicasDe cuenta las recetas públicas de un usuario (perfil; lo usa usuarios).
func (s *Servicio) ContarPublicasDe(ctx context.Context, usuario uuid.UUID) (int, error) {
	return s.repo.ContarPublicasDeUsuario(ctx, usuario)
}

// ResumenVisible es una receta que viewer puede ver, con el nick de su autor.
type ResumenVisible struct {
	ID            uuid.UUID
	Nombre        string
	AutorNick     string
	PorcionesBase int
	Tags          []string
	Portada       *uuid.UUID
}

// ResumenesVisibles devuelve id → resumen de las recetas de ids que viewer puede ver
// (propias o públicas, no borradas; sin sesión, viewer = uuid.Nil). Las que no están
// en el mapa son "no disponible" para viewer (R8). Lo usa colecciones (ARQUITECTURA §2):
// una consulta por PK y una de nicks, sin importar cuántos ids.
func (s *Servicio) ResumenesVisibles(ctx context.Context, viewer uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]ResumenVisible, error) {
	filas, err := s.repo.ResumenesVisibles(ctx, viewer, ids)
	if err != nil {
		return nil, err
	}
	duenos := make([]RecetaDe, len(filas))
	for i, f := range filas {
		duenos[i] = RecetaDe{ID: f.ID, UsuarioID: f.UsuarioID}
	}
	nicks, err := s.nicksDe(ctx, duenos)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]ResumenVisible, len(filas))
	for _, f := range filas {
		out[f.ID] = ResumenVisible{
			ID: f.ID, Nombre: f.Nombre, AutorNick: nicks[f.UsuarioID],
			PorcionesBase: f.PorcionesBase, Tags: f.Tags, Portada: f.Portada,
		}
	}
	return out, nil
}

// BuscarMias busca en las recetas del usuario (q o tag) con la lógica de la
// búsqueda pública. El cursor lleva la página siguiente (vacío = la primera).
func (s *Servicio) BuscarMias(ctx context.Context, usuario uuid.UUID, autenticado bool, q, tag, cursor string) (Pagina, error) {
	if !autenticado {
		return Pagina{}, ErrNoAutenticado
	}
	pagina := 1
	if cursor != "" {
		p, err := decodificarCursorBusqueda(cursor)
		if err != nil {
			return Pagina{}, err
		}
		pagina = p
	}
	filas, hay, err := s.buscador.BuscarMias(ctx, usuario, q, tag, pagina)
	if err != nil {
		return Pagina{}, err
	}
	p := Pagina{Recetas: filas}
	if hay {
		p.SiguienteCursor = codificarCursorBusqueda(pagina + 1)
	}
	return p, nil
}

const prefijoCursorBusqueda = "b|"

func codificarCursorBusqueda(pagina int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(prefijoCursorBusqueda + strconv.Itoa(pagina)))
}

func decodificarCursorBusqueda(s string) (int, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, ErrCursorInvalido
	}
	resto, ok := strings.CutPrefix(string(b), prefijoCursorBusqueda)
	if !ok {
		return 0, ErrCursorInvalido
	}
	p, err := strconv.Atoi(resto)
	if err != nil || p < 1 {
		return 0, ErrCursorInvalido
	}
	return p, nil
}

// MisTags sugiere tags que el usuario ya usó y empiezan con prefijo (normalizado como tag).
func (s *Servicio) MisTags(ctx context.Context, usuario uuid.UUID, autenticado bool, prefijo string) ([]string, error) {
	if !autenticado {
		return nil, ErrNoAutenticado
	}
	return s.repo.TagsDeUsuario(ctx, usuario, NormalizarTag(prefijo), TagsSugeridosMax)
}

// primeraPagina es un cursor posterior a cualquier receta (keyset sin OR en la query).
var primeraPagina = Cursor{
	ActualizadaEn: time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC),
	ID:            uuid.Max,
}

// CodificarCursor arma el cursor opaco (base64url de "actualizada_en|id").
func CodificarCursor(c Cursor) string {
	crudo := c.ActualizadaEn.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(crudo))
}

// DecodificarCursor es la inversa de CodificarCursor. ErrCursorInvalido si no se puede leer.
func DecodificarCursor(s string) (Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, ErrCursorInvalido
	}
	fecha, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return Cursor{}, ErrCursorInvalido
	}
	t, err := time.Parse(time.RFC3339Nano, fecha)
	if err != nil {
		return Cursor{}, ErrCursorInvalido
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, ErrCursorInvalido
	}
	return Cursor{ActualizadaEn: t, ID: u}, nil
}
