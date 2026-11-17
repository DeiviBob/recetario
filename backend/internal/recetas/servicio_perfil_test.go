package recetas_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/recetas"
)

// publicada crea una receta y la hace pública (publicar está en servicio_referencias_test.go).
func (e *entorno) publicada(t *testing.T, usuario uuid.UUID, nombre string) recetas.Detalle {
	t.Helper()
	d, err := e.svc.Crear(t.Context(), usuario, true, recetas.Contenido{Nombre: nombre, PorcionesBase: 2})
	if err != nil {
		t.Fatal(err)
	}
	return e.publicar(t, usuario, d)
}

func TestListarPublicasDe_SoloPublicasConCursor(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	ana := e.usuario(t)
	nick, _ := e.autores.nicks.Load(ana)

	var publicas []uuid.UUID
	for _, n := range []string{"Uno", "Dos", "Tres"} {
		publicas = append(publicas, e.publicada(t, ana, n).ID)
	}
	if _, err := e.svc.Crear(ctx, ana, true, recetas.Contenido{Nombre: "Privada", PorcionesBase: 1}); err != nil {
		t.Fatal(err)
	}
	borrada := e.publicada(t, ana, "Borrada")
	if err := e.svc.Eliminar(ctx, ana, true, borrada.ID, true); err != nil {
		t.Fatal(err)
	}

	var got []uuid.UUID
	cursor := ""
	for {
		p, err := e.svc.ListarPublicasDe(ctx, "@"+strings.ToUpper(nick.(string)), cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range p.Recetas {
			if r.Visibilidad != recetas.Publica {
				t.Errorf("%s es %s", r.Nombre, r.Visibilidad)
			}
			got = append(got, r.ID)
		}
		if p.SiguienteCursor == "" {
			break
		}
		cursor = p.SiguienteCursor
	}
	// De la más reciente a la más vieja.
	if len(got) != 3 || got[0] != publicas[2] || got[2] != publicas[0] {
		t.Errorf("ids = %v, se esperaba %v al revés", got, publicas)
	}
	n, err := e.svc.ContarPublicasDe(ctx, ana)
	if err != nil || n != 3 {
		t.Errorf("ContarPublicasDe = %d, %v", n, err)
	}
	if _, err := e.svc.ListarPublicasDe(ctx, "nadie_por_aca", "", 0); !errors.Is(err, recetas.ErrNoEncontrada) {
		t.Errorf("perfil inexistente: err = %v", err)
	}
}

func TestResumenesVisibles(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	yo, otro := e.usuario(t), e.usuario(t)
	mia, err := e.svc.Crear(ctx, yo, true, recetas.Contenido{Nombre: "Mía privada", PorcionesBase: 2, Tags: []string{"salsa"}})
	if err != nil {
		t.Fatal(err)
	}
	publica := e.publicada(t, otro, "Pública ajena")
	privada, err := e.svc.Crear(ctx, otro, true, recetas.Contenido{Nombre: "Privada ajena", PorcionesBase: 2})
	if err != nil {
		t.Fatal(err)
	}
	borrada := e.publicada(t, otro, "Borrada")
	if err := e.svc.Eliminar(ctx, otro, true, borrada.ID, true); err != nil {
		t.Fatal(err)
	}
	ids := []uuid.UUID{mia.ID, publica.ID, privada.ID, borrada.ID, uuid.New()}

	got, err := e.svc.ResumenesVisibles(ctx, yo, ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[mia.ID].Nombre != "Mía privada" || got[publica.ID].Nombre != "Pública ajena" {
		t.Fatalf("visibles para mí = %+v", got)
	}
	otroNick, _ := e.autores.nicks.Load(otro)
	if got[publica.ID].AutorNick != otroNick || len(got[mia.ID].Tags) != 1 {
		t.Errorf("tarjetas = %+v", got)
	}

	sinSesion, err := e.svc.ResumenesVisibles(ctx, uuid.Nil, ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(sinSesion) != 1 || sinSesion[publica.ID].ID != publica.ID {
		t.Errorf("visibles sin sesión = %+v", sinSesion)
	}
	if vacio, err := e.svc.ResumenesVisibles(ctx, yo, nil); err != nil || len(vacio) != 0 {
		t.Errorf("sin ids = %v, %v", vacio, err)
	}
}
