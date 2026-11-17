package colecciones

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"recetario/internal/plataforma/ids"
)

// Tamaños de página.
const (
	LimitePorDefecto = 20
	// ListadoLimiteMax es el máximo de "mis colecciones" y del perfil: el tope de
	// colecciones por usuario, así el diálogo "Agregar a colección" las trae todas juntas.
	ListadoLimiteMax = ColeccionesMax
	// ItemsLimiteMax es el máximo de recetas por página de una colección.
	ItemsLimiteMax = 50
)

// Vista es una colección como la devuelve la API: con el nick del dueño y, en
// "mis colecciones" con receta, si la contiene.
type Vista struct {
	Coleccion
	AutorNick      string
	ContieneReceta *bool
}

// Pagina de colecciones. SiguienteCursor vacío = no hay más.
type Pagina struct {
	Colecciones     []Vista
	SiguienteCursor string
}

// PaginaItems es una página de las recetas de una colección.
type PaginaItems struct {
	Items           []ItemVisto
	SiguienteCursor string
}

// Servicio son los casos de uso de colecciones. La autorización vive acá (CLAUDE.md
// regla 5): el usuario siempre sale de la sesión (R14).
type Servicio struct {
	repo     Repositorio
	recetas  Recetas
	usuarios Usuarios
	reloj    func() time.Time
}

// NuevoServicio crea el servicio. reloj es time.Now en main.
func NuevoServicio(repo Repositorio, r Recetas, u Usuarios, reloj func() time.Time) *Servicio {
	return &Servicio{repo: repo, recetas: r, usuarios: u, reloj: reloj}
}

func (s *Servicio) ahora() time.Time {
	return s.reloj().UTC().Truncate(time.Microsecond)
}

// viewerDe es quien mira: uuid.Nil sin sesión.
func viewerDe(usuario uuid.UUID, autenticado bool) uuid.UUID {
	if !autenticado {
		return uuid.Nil
	}
	return usuario
}

func (s *Servicio) vista(ctx context.Context, c Coleccion) (Vista, error) {
	nick, err := s.usuarios.NickDe(ctx, c.UsuarioID)
	if err != nil {
		return Vista{}, fmt.Errorf("dueño de la colección: %w", err)
	}
	return Vista{Coleccion: c, AutorNick: nick}, nil
}

// visible lee una colección que viewer puede ver. Si no la puede ver es igual que si
// no existiera (404, no se filtra su existencia).
func (s *Servicio) visible(ctx context.Context, viewer, id uuid.UUID) (Coleccion, error) {
	c, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Coleccion{}, err
	}
	if !c.PuedeVer(viewer) {
		return Coleccion{}, ErrNoEncontrada
	}
	return c, nil
}

// propia lee (o bloquea, en una transacción) una colección para escribirla. Sin sesión
// → ErrNoAutenticado; privada ajena → ErrNoEncontrada; pública ajena → ErrSinPermiso
// (su existencia ya es pública, ARQUITECTURA §13.12).
func (s *Servicio) propia(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, bloquear bool) (Coleccion, error) {
	if !autenticado {
		return Coleccion{}, ErrNoAutenticado
	}
	leer := s.repo.PorID
	if bloquear {
		leer = s.repo.Bloquear
	}
	c, err := leer(ctx, id)
	if err != nil {
		return Coleccion{}, err
	}
	if !c.PuedeVer(usuario) {
		return Coleccion{}, ErrNoEncontrada
	}
	if !c.EsDe(usuario) {
		return Coleccion{}, ErrSinPermiso
	}
	return c, nil
}

// Crear guarda una colección nueva del usuario de la sesión: siempre privada y vacía.
func (s *Servicio) Crear(ctx context.Context, usuario uuid.UUID, autenticado bool, nombre string, descripcion *string) (Vista, error) {
	if !autenticado {
		return Vista{}, ErrNoAutenticado
	}
	d, err := PrepararDatos(nombre, descripcion)
	if err != nil {
		return Vista{}, err
	}
	id, err := ids.Nuevo()
	if err != nil {
		return Vista{}, err
	}
	err = s.repo.EnTx(ctx, func(ctx context.Context) error {
		vigente, err := s.repo.BloquearUsuario(ctx, usuario)
		if err != nil {
			return err
		}
		if !vigente {
			return ErrNoAutenticado // la cuenta se eliminó (ARQUITECTURA §9)
		}
		n, err := s.repo.ContarDeUsuario(ctx, usuario)
		if err != nil {
			return err
		}
		if n >= ColeccionesMax {
			return invalido("colecciones", ErrDemasiadosElementos)
		}
		return s.repo.Crear(ctx, id, usuario, d, s.ahora())
	})
	if err != nil {
		return Vista{}, err
	}
	c, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Vista{}, err
	}
	return s.vista(ctx, c)
}

// Obtener lee una colección (sin sus recetas). Pública para todos; privada solo para el dueño.
func (s *Servicio) Obtener(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID) (Vista, error) {
	c, err := s.visible(ctx, viewerDe(usuario, autenticado), id)
	if err != nil {
		return Vista{}, err
	}
	return s.vista(ctx, c)
}

// Actualizar cambia nombre, descripción y visibilidad si version es la última (R13).
func (s *Servicio) Actualizar(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, version int, nombre string, descripcion *string, v Visibilidad) (Vista, error) {
	if _, err := s.propia(ctx, usuario, autenticado, id, false); err != nil {
		return Vista{}, err
	}
	d, err := PrepararDatos(nombre, descripcion)
	if err != nil {
		return Vista{}, err
	}
	if !v.Valida() {
		return Vista{}, invalido("visibilidad", ErrVisibilidadInvalida)
	}
	if _, err := s.repo.Actualizar(ctx, id, version, d, v, s.ahora()); err != nil {
		if !errors.Is(err, ErrNoEncontrada) {
			return Vista{}, err
		}
		actual, errLeer := s.repo.PorID(ctx, id)
		if errLeer != nil {
			return Vista{}, errLeer // la borraron mientras tanto → 404
		}
		return Vista{}, &ConflictoVersion{VersionActual: actual.Version}
	}
	c, err := s.repo.PorID(ctx, id)
	if err != nil {
		return Vista{}, err
	}
	return s.vista(ctx, c)
}

// Eliminar hace soft delete de una colección propia. Las recetas no se tocan.
func (s *Servicio) Eliminar(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID) error {
	if _, err := s.propia(ctx, usuario, autenticado, id, false); err != nil {
		return err
	}
	return s.repo.Eliminar(ctx, id, s.ahora())
}

// Agregar suma una receta al final de una colección propia. La receta tiene que ser
// visible para el dueño (propia o pública, no borrada). agregada = false si ya estaba.
// Con la colección bloqueada: el orden sigue contiguo y el tope de RecetasMax se respeta
// con agregados simultáneos.
func (s *Servicio) Agregar(ctx context.Context, usuario uuid.UUID, autenticado bool, id, recetaID uuid.UUID) (agregada bool, err error) {
	err = s.repo.EnTx(ctx, func(ctx context.Context) error {
		c, err := s.propia(ctx, usuario, autenticado, id, true)
		if err != nil {
			return err
		}
		if _, esta, err := s.repo.OrdenDe(ctx, id, recetaID); err != nil || esta {
			return err
		}
		visibles, err := s.recetas.ResumenesVisibles(ctx, usuario, []uuid.UUID{recetaID})
		if err != nil {
			return fmt.Errorf("visibilidad de la receta: %w", err)
		}
		if _, ok := visibles[recetaID]; !ok {
			return invalido("recetaId", ErrRecetaInvalida)
		}
		if c.CantidadRecetas >= RecetasMax {
			return invalido("recetas", ErrDemasiadosElementos)
		}
		ahora := s.ahora()
		if err := s.repo.Insertar(ctx, id, recetaID, c.CantidadRecetas, ahora); err != nil {
			return err
		}
		agregada = true
		return s.repo.Tocar(ctx, id, 1, ahora)
	})
	return agregada, err
}

// Quitar saca una receta de una colección propia (también una no disponible).
// Idempotente. Las de atrás suben un lugar.
func (s *Servicio) Quitar(ctx context.Context, usuario uuid.UUID, autenticado bool, id, recetaID uuid.UUID) error {
	return s.repo.EnTx(ctx, func(ctx context.Context) error {
		if _, err := s.propia(ctx, usuario, autenticado, id, true); err != nil {
			return err
		}
		ok, err := s.repo.Quitar(ctx, id, recetaID)
		if err != nil || !ok {
			return err
		}
		return s.repo.Tocar(ctx, id, -1, s.ahora())
	})
}

// Mover lleva una receta de la colección a posicion (0 = primera; más allá del final
// queda última). Subir/bajar = posición actual ∓ 1.
func (s *Servicio) Mover(ctx context.Context, usuario uuid.UUID, autenticado bool, id, recetaID uuid.UUID, posicion int) error {
	return s.repo.EnTx(ctx, func(ctx context.Context) error {
		c, err := s.propia(ctx, usuario, autenticado, id, true)
		if err != nil {
			return err
		}
		if posicion < 0 {
			return invalido("posicion", ErrPosicionInvalida)
		}
		desde, esta, err := s.repo.OrdenDe(ctx, id, recetaID)
		if err != nil {
			return err
		}
		if !esta {
			return invalido("recetaId", ErrRecetaInvalida)
		}
		hasta := PosicionAcotada(posicion, c.CantidadRecetas)
		if hasta == desde {
			return nil
		}
		if err := s.repo.Mover(ctx, id, recetaID, desde, hasta); err != nil {
			return err
		}
		return s.repo.Tocar(ctx, id, 0, s.ahora())
	})
}

// Items devuelve una página de las recetas de una colección como las ve quien mira
// (R8: las que no puede ver, sin datos). Misma visibilidad que Obtener.
func (s *Servicio) Items(ctx context.Context, usuario uuid.UUID, autenticado bool, id uuid.UUID, cursor string, limite int) (PaginaItems, error) {
	limite, err := validarLimite(limite, ItemsLimiteMax)
	if err != nil {
		return PaginaItems{}, err
	}
	despuesDe := -1
	if cursor != "" {
		if despuesDe, err = decodificarCursorOrden(cursor); err != nil {
			return PaginaItems{}, err
		}
	}
	viewer := viewerDe(usuario, autenticado)
	c, err := s.visible(ctx, viewer, id)
	if err != nil {
		return PaginaItems{}, err
	}
	items, err := s.repo.ListarItems(ctx, id, despuesDe, limite+1)
	if err != nil {
		return PaginaItems{}, err
	}
	var p PaginaItems
	if len(items) > limite {
		items = items[:limite]
		p.SiguienteCursor = codificarCursorOrden(items[limite-1].Orden)
	}
	recetaIDs := make([]uuid.UUID, len(items))
	for i, it := range items {
		recetaIDs[i] = it.RecetaID
	}
	visibles, err := s.recetas.ResumenesVisibles(ctx, viewer, recetaIDs)
	if err != nil {
		return PaginaItems{}, fmt.Errorf("recetas de la colección: %w", err)
	}
	tarjetas := make(map[uuid.UUID]Tarjeta, len(visibles))
	for rid, r := range visibles {
		tarjetas[rid] = Tarjeta{
			ID: r.ID, Nombre: r.Nombre, AutorNick: r.AutorNick,
			PorcionesBase: r.PorcionesBase, Tags: r.Tags, Portada: r.Portada,
		}
	}
	p.Items = Ver(items, tarjetas, c.EsDe(viewer))
	return p, nil
}

// ListarMias devuelve una página de las colecciones del usuario, la actualizada más
// recientemente primero. Con receta ≠ uuid.Nil, cada una dice si la contiene.
func (s *Servicio) ListarMias(ctx context.Context, usuario uuid.UUID, autenticado bool, receta uuid.UUID, cursor string, limite int) (Pagina, error) {
	if !autenticado {
		return Pagina{}, ErrNoAutenticado
	}
	limite, antesDe, err := paginacion(cursor, limite)
	if err != nil {
		return Pagina{}, err
	}
	filas, err := s.repo.ListarDeUsuario(ctx, usuario, receta, antesDe, limite+1)
	if err != nil {
		return Pagina{}, err
	}
	nick, err := s.usuarios.NickDe(ctx, usuario)
	if err != nil {
		return Pagina{}, fmt.Errorf("dueño: %w", err)
	}
	var p Pagina
	if len(filas) > limite {
		filas = filas[:limite]
		p.SiguienteCursor = codificarCursor(filas[limite-1].Coleccion)
	}
	p.Colecciones = make([]Vista, len(filas))
	for i, f := range filas {
		p.Colecciones[i] = Vista{Coleccion: f.Coleccion, AutorNick: nick}
		if receta != uuid.Nil {
			contiene := f.ContieneReceta
			p.Colecciones[i].ContieneReceta = &contiene
		}
	}
	return p, nil
}

// ListarPublicasDe devuelve una página de las colecciones públicas del perfil nick (con
// o sin '@'). Igual para todos, también para el dueño. Sin perfil → ErrNoEncontrada.
func (s *Servicio) ListarPublicasDe(ctx context.Context, nick, cursor string, limite int) (Pagina, error) {
	limite, antesDe, err := paginacion(cursor, limite)
	if err != nil {
		return Pagina{}, err
	}
	usuario, ok, err := s.usuarios.IDPublicoDeNick(ctx, nick)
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
	autor, err := s.usuarios.NickDe(ctx, usuario)
	if err != nil {
		return Pagina{}, fmt.Errorf("dueño: %w", err)
	}
	var p Pagina
	if len(filas) > limite {
		filas = filas[:limite]
		p.SiguienteCursor = codificarCursor(filas[limite-1])
	}
	p.Colecciones = make([]Vista, len(filas))
	for i, f := range filas {
		p.Colecciones[i] = Vista{Coleccion: f, AutorNick: autor}
	}
	return p, nil
}

// EliminarDe borra (soft delete) todas las colecciones de un usuario: lo usa el borrado
// de cuenta (ARQUITECTURA §9), dentro de su transacción. Sus ítems quedan ocultos detrás
// de la colección borrada.
func (s *Servicio) EliminarDe(ctx context.Context, usuario uuid.UUID) error {
	return s.repo.EliminarDeUsuario(ctx, usuario, s.ahora())
}

// ContarPublicasDe cuenta las colecciones públicas de un usuario (perfil; lo usa usuarios).
func (s *Servicio) ContarPublicasDe(ctx context.Context, usuario uuid.UUID) (int, error) {
	return s.repo.ContarPublicasDeUsuario(ctx, usuario)
}

func validarLimite(limite, maximo int) (int, error) {
	if limite == 0 {
		return LimitePorDefecto, nil
	}
	if limite < 1 || limite > maximo {
		return 0, invalido("limite", ErrLimiteInvalido)
	}
	return limite, nil
}

func paginacion(cursor string, limite int) (int, Cursor, error) {
	limite, err := validarLimite(limite, ListadoLimiteMax)
	if err != nil {
		return 0, Cursor{}, err
	}
	if cursor == "" {
		return limite, primeraPagina, nil
	}
	c, err := decodificarCursor(cursor)
	return limite, c, err
}

// primeraPagina es un cursor posterior a cualquier colección (keyset sin OR en la query).
var primeraPagina = Cursor{
	ActualizadaEn: time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC),
	ID:            uuid.Max,
}

// codificarCursor arma el cursor opaco (base64url de "actualizada_en|id").
func codificarCursor(c Coleccion) string {
	crudo := c.ActualizadaEn.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(crudo))
}

func decodificarCursor(s string) (Cursor, error) {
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

// El cursor de los ítems es el orden del último (base64url de "o|<orden>").
const prefijoCursorOrden = "o|"

func codificarCursorOrden(orden int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(prefijoCursorOrden + strconv.Itoa(orden)))
}

func decodificarCursorOrden(s string) (int, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, ErrCursorInvalido
	}
	resto, ok := strings.CutPrefix(string(b), prefijoCursorOrden)
	if !ok {
		return 0, ErrCursorInvalido
	}
	o, err := strconv.Atoi(resto)
	if err != nil || o < 0 {
		return 0, ErrCursorInvalido
	}
	return o, nil
}
