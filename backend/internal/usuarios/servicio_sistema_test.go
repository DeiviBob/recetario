package usuarios_test

import (
	"errors"
	"testing"

	"recetario/internal/usuarios"
)

// Cuenta de sistema @recetario (ARQUITECTURA §13.38). El nick es fijo y la base se
// comparte en el paquete: todo va en un solo test, en orden.
func TestCuentaSistema(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	b := e.conBorrado()
	e.svc.UsarContadores(contador{}, contador{})

	hashDe := func(t *testing.T) string {
		t.Helper()
		var h string
		if err := e.pool.QueryRow(ctx, `SELECT password_hash FROM usuarios WHERE nick = 'recetario'`).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}

	t.Run("rotar sin cuenta es un error", func(t *testing.T) {
		if err := e.svc.RotarContrasenaSistema(ctx, "Abcdef2345%x"); !errors.Is(err, usuarios.ErrNoExisteCuentaSistema) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("el registro rechaza recetario", func(t *testing.T) {
		for _, n := range []string{"recetario", "@Recetario", " RECETARIO "} {
			_, err := e.svc.Registrar(ctx, ipUnica(), n, contrasena)
			if got := campos(t, err)["nick"]; got != "nick_reservado" {
				t.Errorf("%q: nick = %q", n, got)
			}
		}
	})

	t.Run("un @recetario que no es de sistema es un error", func(t *testing.T) {
		if _, err := e.pool.Exec(ctx, `INSERT INTO usuarios (id, nick) VALUES ('019a0000-0000-7000-8000-0000000005a0', 'recetario')`); err != nil {
			t.Fatal(err)
		}
		_, err := e.svc.CrearCuentaSistema(ctx, "Abcdef2345%x")
		if !errors.Is(err, usuarios.ErrNickSistemaOcupado) {
			t.Errorf("err = %v", err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM usuarios WHERE nick = 'recetario'`); err != nil {
			t.Fatal(err)
		}
	})

	const primera = "Abcdef2345%x"
	t.Run("crea la cuenta sin tope", func(t *testing.T) {
		creada, err := e.svc.CrearCuentaSistema(ctx, primera)
		if err != nil || !creada {
			t.Fatalf("creada=%v err=%v", creada, err)
		}
		var esSistema bool
		var tope *int
		var hash string
		if err := e.pool.QueryRow(ctx, `SELECT es_sistema, tope_recetas, password_hash FROM usuarios WHERE nick = 'recetario'`).
			Scan(&esSistema, &tope, &hash); err != nil {
			t.Fatal(err)
		}
		if !esSistema || tope != nil || hash == primera || hash == "" {
			t.Errorf("es_sistema=%v tope=%v hash=%q", esSistema, tope, hash)
		}
	})

	t.Run("crear de nuevo no cambia nada", func(t *testing.T) {
		antes := hashDe(t)
		creada, err := e.svc.CrearCuentaSistema(ctx, "Otra2345%xyz")
		if err != nil || creada {
			t.Fatalf("creada=%v err=%v", creada, err)
		}
		if hashDe(t) != antes {
			t.Error("cambió el hash")
		}
	})

	var ing usuarios.Ingreso
	t.Run("ingresa y tiene perfil", func(t *testing.T) {
		var err error
		ing, err = e.svc.Ingresar(ctx, ipUnica(), "@recetario", primera, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := e.svc.Perfil(ctx, "@Recetario")
		if err != nil || p.Nick != usuarios.NickSistema || !p.EsSistema {
			t.Errorf("perfil = %+v, err = %v", p, err)
		}
		if _, ok, err := e.svc.IDPublicoDeNick(ctx, "recetario"); !ok || err != nil {
			t.Errorf("IDPublicoDeNick ok=%v err=%v", ok, err)
		}
	})

	t.Run("no se puede eliminar y no gasta intentos", func(t *testing.T) {
		for range usuarios.LimiteEliminarPorUsuario.Max + 2 {
			err := e.svc.EliminarCuenta(ctx, ipUnica(), ing.Usuario.ID, true, primera, true)
			if !errors.Is(err, usuarios.ErrCuentaSistema) {
				t.Fatalf("err = %v", err)
			}
		}
		if len(b.recetas) != 0 || len(b.colecciones) != 0 {
			t.Errorf("se tocaron recetas o colecciones: %v %v", b.recetas, b.colecciones)
		}
		if !e.sesionVale(t, ing) {
			t.Error("se cerró la sesión")
		}
		var eliminada bool
		if err := e.pool.QueryRow(ctx, `SELECT eliminado_en IS NOT NULL FROM usuarios WHERE nick = 'recetario'`).Scan(&eliminada); err != nil || eliminada {
			t.Errorf("eliminada=%v err=%v", eliminada, err)
		}
	})

	t.Run("rotar cambia el hash y cierra todas las sesiones", func(t *testing.T) {
		otra, err := e.svc.Ingresar(ctx, ipUnica(), "recetario", primera, nil)
		if err != nil {
			t.Fatal(err)
		}
		antes := hashDe(t)
		const nueva = "Nueva2345%xy"
		if err := e.svc.RotarContrasenaSistema(ctx, nueva); err != nil {
			t.Fatal(err)
		}
		if hashDe(t) == antes {
			t.Error("no cambió el hash")
		}
		if e.sesionVale(t, ing) || e.sesionVale(t, otra) {
			t.Error("quedó una sesión abierta")
		}
		if _, err := e.svc.Ingresar(ctx, ipUnica(), "recetario", primera, nil); !errors.Is(err, usuarios.ErrCredencialesInvalidas) {
			t.Errorf("la vieja: err = %v", err)
		}
		if _, err := e.svc.Ingresar(ctx, ipUnica(), "recetario", nueva, nil); err != nil {
			t.Errorf("la nueva: err = %v", err)
		}
	})
}
