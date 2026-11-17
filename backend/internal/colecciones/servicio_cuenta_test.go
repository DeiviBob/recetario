package colecciones_test

import (
	"errors"
	"testing"

	"recetario/internal/colecciones"
)

// Borrado de cuenta (ARQUITECTURA §9): EliminarDe borra todas sus colecciones, y una
// cuenta eliminada no puede crear más (el alta espera al borrado y ve la cuenta eliminada).
func TestEliminarDe(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	ana, beto := e.usuario(t), e.usuario(t)
	publica := e.hacerPublica(t, ana, e.coleccion(t, ana, "Pública"))
	privada := e.coleccion(t, ana, "Privada")
	deBeto := e.coleccion(t, beto, "De Beto")

	if err := e.svc.EliminarDe(ctx, ana); err != nil {
		t.Fatal(err)
	}
	for _, c := range []colecciones.Vista{publica, privada} {
		if _, err := e.svc.Obtener(ctx, beto, true, c.ID); !errors.Is(err, colecciones.ErrNoEncontrada) {
			t.Errorf("colección de Ana después del borrado: %v", err)
		}
	}
	if _, err := e.svc.Obtener(ctx, beto, true, deBeto.ID); err != nil {
		t.Errorf("la de Beto: %v", err)
	}
	if n, err := e.svc.ContarPublicasDe(ctx, ana); err != nil || n != 0 {
		t.Errorf("públicas de Ana = %d, %v", n, err)
	}

	if _, err := e.pool.Exec(ctx, `UPDATE usuarios SET eliminado_en = now() WHERE id = $1`, ana); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Crear(ctx, ana, true, "Otra", nil); !errors.Is(err, colecciones.ErrNoAutenticado) {
		t.Errorf("crear con la cuenta eliminada: %v, se esperaba no_autenticado", err)
	}
}
