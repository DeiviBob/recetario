package busqueda

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"recetario/internal/plataforma/limite"
	"recetario/internal/recetas"
)

// BusquedasPorMinuto por IP en la búsqueda pública (recetas y usuarios juntas):
// es lo más caro de la API y no pide sesión.
const BusquedasPorMinuto = 60

// UsuariosMax es cuántos usuarios devuelve una búsqueda.
const UsuariosMax = 20

var reglaBusquedas = limite.Regla{Max: BusquedasPorMinuto, Ventana: time.Minute}

// LimiteExcedido es ErrDemasiadosIntentos con el tiempo de espera (→ 429 + Retry-After).
type LimiteExcedido struct {
	Espera time.Duration
}

func (e *LimiteExcedido) Error() string { return ErrDemasiadosIntentos.Error() }

// Unwrap permite errors.Is(err, ErrDemasiadosIntentos) y Codigo(err).
func (e *LimiteExcedido) Unwrap() error { return ErrDemasiadosIntentos }

// Resultado es una receta pública encontrada.
type Resultado struct {
	ID            uuid.UUID
	Nombre        string
	AutorNick     string
	PorcionesBase int
	Tags          []string
	Portada       *uuid.UUID
}

// Pagina de resultados de la búsqueda pública. Correccion no vacía = no había
// resultados exactos y se buscó el texto corregido (errores de tipeo).
type Pagina struct {
	Recetas      []Resultado
	Pagina       int
	HaySiguiente bool
	Correccion   string
}

// Servicio son los casos de uso de la búsqueda.
type Servicio struct {
	repo      Repositorio
	autores   Autores
	limitador limite.Limitador
}

// NuevoServicio crea el servicio.
func NuevoServicio(repo Repositorio, autores Autores, limitador limite.Limitador) *Servicio {
	return &Servicio{repo: repo, autores: autores, limitador: limitador}
}

func (s *Servicio) permitir(ip string) error {
	if ok, espera := s.limitador.Permitir("buscar:"+ip, reglaBusquedas); !ok {
		return &LimiteExcedido{Espera: espera}
	}
	return nil
}

// Recetas busca entre las recetas públicas (ARQUITECTURA §6).
func (s *Servicio) Recetas(ctx context.Context, ip, q string, pagina int) (Pagina, error) {
	if err := s.permitir(ip); err != nil {
		return Pagina{}, err
	}
	c, err := NuevaConsulta(q)
	if err != nil {
		return Pagina{}, err
	}
	desde, err := Desde(pagina)
	if err != nil {
		return Pagina{}, err
	}
	filas, hay, err := s.buscar(ctx, Alcance{Publicas: true}, c, desde)
	if err != nil {
		return Pagina{}, err
	}
	correccion := ""
	if len(filas) == 0 && desde == 0 && !c.EsTag() {
		corregida, ok, err := s.corregir(ctx, c)
		if err != nil {
			return Pagina{}, err
		}
		if ok {
			if filas, hay, err = s.buscar(ctx, Alcance{Publicas: true}, corregida, desde); err != nil {
				return Pagina{}, err
			}
			if len(filas) > 0 {
				correccion = corregida.Texto
			}
		}
	}
	duenos := make([]uuid.UUID, 0, len(filas))
	vistos := map[uuid.UUID]bool{}
	for _, f := range filas {
		if !vistos[f.UsuarioID] {
			vistos[f.UsuarioID] = true
			duenos = append(duenos, f.UsuarioID)
		}
	}
	nicks, err := s.autores.NicksDe(ctx, duenos)
	if err != nil {
		return Pagina{}, fmt.Errorf("autores: %w", err)
	}
	p := Pagina{Recetas: make([]Resultado, len(filas)), Pagina: pagina, HaySiguiente: hay, Correccion: correccion}
	for i, f := range filas {
		p.Recetas[i] = Resultado{ID: f.ID, Nombre: f.Nombre, AutorNick: nicks[f.UsuarioID],
			PorcionesBase: f.PorcionesBase, Tags: f.Tags, Portada: f.Portada}
	}
	return p, nil
}

// corregir cambia cada palabra (de CorregirMin letras o más) por la más parecida
// del vocabulario. ok = cambió alguna.
func (s *Servicio) corregir(ctx context.Context, c Consulta) (Consulta, bool, error) {
	var largas []string
	for _, p := range c.Palabras {
		if utf8.RuneCountInString(p) >= CorregirMin {
			largas = append(largas, p)
		}
	}
	if len(largas) == 0 {
		return c, false, nil
	}
	var corregidas []string
	err := s.repo.EnLectura(ctx, func(ctx context.Context) error {
		var err error
		corregidas, err = s.repo.Corregir(ctx, largas)
		return err
	})
	if err != nil {
		return c, false, err
	}
	nuevas := make([]string, len(c.Palabras))
	cambio := false
	j := 0
	for i, p := range c.Palabras {
		nuevas[i] = p
		if utf8.RuneCountInString(p) >= CorregirMin && j < len(corregidas) {
			if corregidas[j] != "" && corregidas[j] != p {
				nuevas[i] = corregidas[j]
				cambio = true
			}
			j++
		}
	}
	return c.ConPalabras(nuevas), cambio, nil
}

// RefrescarVocabulario recalcula el vocabulario del corrector (tarea horaria en main).
func (s *Servicio) RefrescarVocabulario(ctx context.Context) error {
	return s.repo.RefrescarVocabulario(ctx)
}

// buscar devuelve la página que empieza en desde (y si hay otra). Para texto pide
// los niveles en orden (3 nombre, 2 tags, 1 cualquier campo) y solo pasa al
// siguiente si le faltan resultados: una palabra común no rankea sus decenas de
// miles de coincidencias en los tres niveles. Todo en una transacción de lectura.
func (s *Servicio) buscar(ctx context.Context, a Alcance, c Consulta, desde int) ([]Fila, bool, error) {
	necesarias := desde + PorPagina + 1 // una de más para saber si hay otra página
	var todas []Fila
	err := s.repo.EnLectura(ctx, func(ctx context.Context) error {
		if c.EsTag() {
			filas, err := s.repo.Tag(ctx, a, c.Tag, desde, PorPagina+1)
			todas = filas
			desde = 0
			return err
		}
		for nivel := 3; nivel >= 1 && len(todas) < necesarias; nivel-- {
			filas, err := s.repo.Nivel(ctx, a, nivel, c, necesarias-len(todas))
			if err != nil {
				return err
			}
			todas = append(todas, filas...)
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if desde >= len(todas) {
		return []Fila{}, false, nil
	}
	pagina := todas[desde:]
	hay := len(pagina) > PorPagina
	if hay {
		pagina = pagina[:PorPagina]
	}
	return pagina, hay, nil
}

// BuscarMias busca entre las recetas del usuario (privadas incluidas) con la misma
// lógica: q (texto o #tag) o tag (exacto), no los dos. Implementa recetas.Buscador.
func (s *Servicio) BuscarMias(ctx context.Context, usuario uuid.UUID, q, tag string, pagina int) ([]recetas.Resumen, bool, error) {
	var c Consulta
	var err error
	switch {
	case q != "" && tag != "", q == "" && tag == "":
		return nil, false, ErrBusquedaInvalida
	case tag != "":
		c, err = NuevaConsulta("#" + tag)
	default:
		c, err = NuevaConsulta(q)
	}
	if err != nil {
		return nil, false, err
	}
	desde, err := Desde(pagina)
	if err != nil {
		return nil, false, err
	}
	filas, hay, err := s.buscar(ctx, Alcance{Usuario: usuario}, c, desde)
	if err != nil {
		return nil, false, err
	}
	out := make([]recetas.Resumen, len(filas))
	for i, f := range filas {
		out[i] = recetas.Resumen{ID: f.ID, Nombre: f.Nombre, Visibilidad: recetas.Visibilidad(f.Visibilidad),
			PorcionesBase: f.PorcionesBase, Tags: f.Tags, ActualizadaEn: f.ActualizadaEn, Portada: f.Portada}
	}
	return out, hay, nil
}

// MisRecetas es BuscarMias para los tests y el handler (mismo comportamiento).
func (s *Servicio) MisRecetas(ctx context.Context, usuario uuid.UUID, q, tag string, pagina int) ([]recetas.Resumen, bool, error) {
	return s.BuscarMias(ctx, usuario, q, tag, pagina)
}

// Usuarios busca usuarios por nick (prefijo primero, después parecidos).
func (s *Servicio) Usuarios(ctx context.Context, ip, q string) ([]string, error) {
	if err := s.permitir(ip); err != nil {
		return nil, err
	}
	limpio, err := NuevaConsultaUsuarios(q)
	if err != nil {
		return nil, err
	}
	var nicks []string
	err = s.repo.EnLectura(ctx, func(ctx context.Context) error {
		var err error
		nicks, err = s.repo.Usuarios(ctx, recetas.EscaparLike(limpio), limpio, UsuariosMax)
		return err
	})
	return nicks, err
}
