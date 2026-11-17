package usuarios_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/plataforma/sesion"
	"recetario/internal/usuarios"
)

// Borrado de cuenta (ARQUITECTURA §9) en el servicio. Recetas y colecciones son falsas
// (anotan las llamadas); el flujo completo con los módulos reales está en cmd/server.

type borradoFalso struct {
	mu          sync.Mutex
	recetas     []uuid.UUID
	conservar   []bool
	colecciones []uuid.UUID
	falla       error
}

func (b *borradoFalso) AnonimizarOEliminarDe(_ context.Context, id uuid.UUID, conservar bool, anonimo uuid.UUID) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if anonimo != usuarios.IDAnonimo {
		return errors.New("anonimo equivocado")
	}
	b.recetas, b.conservar = append(b.recetas, id), append(b.conservar, conservar)
	return nil
}

func (b *borradoFalso) EliminarDe(_ context.Context, id uuid.UUID) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.colecciones = append(b.colecciones, id)
	return b.falla
}

func (e *entorno) conBorrado() *borradoFalso {
	b := &borradoFalso{}
	e.svc.UsarBorrado(b, b)
	return b
}

func (e *entorno) sesionVale(t *testing.T, ing usuarios.Ingreso) bool {
	t.Helper()
	_, err := e.svc.ValidarSesion(t.Context(), sesion.Hash(ing.Token))
	return err == nil
}

func TestEliminarCuenta_BorraYCierraSesiones(t *testing.T) {
	e := nuevoEntorno(t)
	b := e.conBorrado()
	nick := nickUnico(t, "borrar")
	ing := e.registrar(t, nick)
	otra, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, contrasena, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := e.svc.EliminarCuenta(t.Context(), ipUnica(), ing.Usuario.ID, true, contrasena, true); err != nil {
		t.Fatal(err)
	}
	if len(b.recetas) != 1 || b.recetas[0] != ing.Usuario.ID || !b.conservar[0] || len(b.colecciones) != 1 {
		t.Errorf("llamadas: recetas=%v conservar=%v colecciones=%v", b.recetas, b.conservar, b.colecciones)
	}
	if e.sesionVale(t, ing) || e.sesionVale(t, otra) {
		t.Error("alguna sesión sigue valiendo")
	}
	var sesiones int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM sesiones WHERE usuario_id = $1`, ing.Usuario.ID).Scan(&sesiones); err != nil {
		t.Fatal(err)
	}
	if sesiones != 0 {
		t.Errorf("quedaron %d sesiones", sesiones)
	}
	if _, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, contrasena, nil); !errors.Is(err, usuarios.ErrCredencialesInvalidas) {
		t.Errorf("ingresar después del borrado: %v", err)
	}
	if _, err := e.svc.Registrar(t.Context(), ipUnica(), nick, contrasena); !errors.Is(err, usuarios.ErrNickTomado) {
		t.Errorf("registrar el mismo nick: %v, se esperaba nick_tomado", err)
	}
	// El autor se ve como anonimo en todos lados.
	if n, err := e.svc.NickDe(t.Context(), ing.Usuario.ID); err != nil || n != "anonimo" {
		t.Errorf("NickDe = %q, %v", n, err)
	}
	// Otra vez: la cuenta ya no existe.
	if err := e.svc.EliminarCuenta(t.Context(), ipUnica(), ing.Usuario.ID, true, contrasena, true); !errors.Is(err, usuarios.ErrNoAutenticado) {
		t.Errorf("segunda vez: %v", err)
	}
}

func TestEliminarCuenta_ContrasenaIncorrectaNoCambiaNada(t *testing.T) {
	e := nuevoEntorno(t)
	b := e.conBorrado()
	ing := e.registrar(t, nickUnico(t, "borrar"))
	for _, c := range []string{"otra contraseña", "", "corta"} {
		if err := e.svc.EliminarCuenta(t.Context(), ipUnica(), ing.Usuario.ID, true, c, false); !errors.Is(err, usuarios.ErrContrasenaIncorrecta) {
			t.Errorf("contraseña %q: %v", c, err)
		}
	}
	if len(b.recetas)+len(b.colecciones) != 0 || !e.sesionVale(t, ing) {
		t.Error("una contraseña incorrecta cambió algo")
	}
	if err := e.svc.EliminarCuenta(t.Context(), ipUnica(), uuid.Nil, false, contrasena, false); !errors.Is(err, usuarios.ErrNoAutenticado) {
		t.Errorf("sin sesión: %v", err)
	}
}

func TestEliminarCuenta_LimiteDeIntentos(t *testing.T) {
	e := nuevoEntorno(t)
	e.conBorrado()
	ing := e.registrar(t, nickUnico(t, "borrar"))
	for i := range usuarios.LimiteEliminarPorUsuario.Max {
		if err := e.svc.EliminarCuenta(t.Context(), ipUnica(), ing.Usuario.ID, true, "otra contraseña", true); !errors.Is(err, usuarios.ErrContrasenaIncorrecta) {
			t.Fatalf("intento %d: %v", i+1, err)
		}
	}
	// El sexto se corta aunque la contraseña sea la correcta y venga de otra IP.
	err := e.svc.EliminarCuenta(t.Context(), ipUnica(), ing.Usuario.ID, true, contrasena, true)
	var limite *usuarios.LimiteExcedido
	if !errors.As(err, &limite) || limite.Espera <= 0 {
		t.Fatalf("sexto intento: %v", err)
	}
	if !e.sesionVale(t, ing) {
		t.Error("el límite cerró la sesión")
	}
	// Pasada la hora se puede de nuevo.
	e.reloj.avanzar(usuarios.LimiteEliminarPorUsuario.Ventana)
	if err := e.svc.EliminarCuenta(t.Context(), ipUnica(), ing.Usuario.ID, true, contrasena, true); err != nil {
		t.Errorf("después de la ventana: %v", err)
	}
}

func TestEliminarCuenta_FallaAdentroDeshaceTodo(t *testing.T) {
	e := nuevoEntorno(t)
	b := e.conBorrado()
	b.falla = errors.New("falla en colecciones")
	ing := e.registrar(t, nickUnico(t, "borrar"))

	err := e.svc.EliminarCuenta(t.Context(), ipUnica(), ing.Usuario.ID, true, contrasena, true)
	var noSePudo *usuarios.NoSePudoEliminar
	if !errors.As(err, &noSePudo) || !errors.Is(err, b.falla) {
		t.Fatalf("err = %v, se esperaba NoSePudoEliminar con la causa", err)
	}
	if !e.sesionVale(t, ing) {
		t.Error("la sesión dejó de valer")
	}
	var eliminado bool
	if err := e.pool.QueryRow(t.Context(), `SELECT eliminado_en IS NOT NULL FROM usuarios WHERE id = $1`, ing.Usuario.ID).Scan(&eliminado); err != nil {
		t.Fatal(err)
	}
	if eliminado {
		t.Error("la cuenta quedó eliminada")
	}
}
