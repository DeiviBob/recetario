package usuarios_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/usuarios"
)

// contador falso: recetas y colecciones tienen sus propios tests de conteo.
type contador map[uuid.UUID]int

func (c contador) ContarPublicasDe(_ context.Context, id uuid.UUID) (int, error) { return c[id], nil }

func TestPerfil(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	nick := nickUnico(t, "perfil")
	ing, err := e.svc.Registrar(ctx, ipUnica(), nick, contrasena)
	if err != nil {
		t.Fatal(err)
	}
	e.svc.UsarContadores(contador{ing.Usuario.ID: 3}, contador{ing.Usuario.ID: 1})

	for _, entrada := range []string{nick, "@" + nick, " @" + strings.ToUpper(nick) + " "} {
		p, err := e.svc.Perfil(ctx, entrada)
		if err != nil {
			t.Fatalf("%q: %v", entrada, err)
		}
		if string(p.Nick) != nick || p.EsSistema || p.RecetasPublicas != 3 || p.ColeccionesPublicas != 1 {
			t.Errorf("%q: perfil = %+v", entrada, p)
		}
		id, ok, err := e.svc.IDPublicoDeNick(ctx, entrada)
		if err != nil || !ok || id != ing.Usuario.ID {
			t.Errorf("%q: IDPublicoDeNick = %v %v %v", entrada, id, ok, err)
		}
	}

	eliminado, err := e.svc.Registrar(ctx, ipUnica(), nickUnico(t, "borrado"), contrasena)
	if err != nil {
		t.Fatal(err)
	}
	e.eliminarUsuario(t, eliminado)
	for _, entrada := range []string{string(eliminado.Usuario.Nick), "anonimo", "@anonimo", "no_existe_xyz", "con espacio", "ab", ""} {
		if _, err := e.svc.Perfil(ctx, entrada); !errors.Is(err, usuarios.ErrPerfilNoEncontrado) {
			t.Errorf("%q: err = %v, se esperaba ErrPerfilNoEncontrado", entrada, err)
		}
		if _, ok, err := e.svc.IDPublicoDeNick(ctx, entrada); ok || err != nil {
			t.Errorf("%q: IDPublicoDeNick ok=%v err=%v", entrada, ok, err)
		}
	}
}
