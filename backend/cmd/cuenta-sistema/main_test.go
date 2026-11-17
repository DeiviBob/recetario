package main

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/usuarios"
)

var argonDeTest = usuarios.ParamsArgon2{MemoriaKiB: 64, Iteraciones: 1, Paralelismo: 1}

var patronContrasena = regexp.MustCompile(`(?m)^  Contraseña:  (\S+)$`)

type corrida struct {
	stdout, stderr string
	err            error
}

func correrComando(t *testing.T, pool *pgxpool.Pool, args ...string) corrida {
	t.Helper()
	var out, errOut bytes.Buffer
	err := correr(t.Context(), args, pool.Config().ConnString(), &out, &errOut, argonDeTest)
	return corrida{out.String(), errOut.String(), err}
}

// contrasenaDe saca la contraseña de la salida (la única vez que se muestra).
func contrasenaDe(t *testing.T, salida string) string {
	t.Helper()
	m := patronContrasena.FindAllStringSubmatch(salida, -1)
	if len(m) != 1 {
		t.Fatalf("se esperaba una contraseña en la salida:\n%s", salida)
	}
	if !strings.Contains(salida, "No se vuelve a mostrar") {
		t.Errorf("falta el aviso:\n%s", salida)
	}
	return m[0][1]
}

func hashSistema(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var h string
	if err := pool.QueryRow(t.Context(), `SELECT password_hash FROM usuarios WHERE nick = 'recetario'`).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func verifica(t *testing.T, contrasena, hash string) bool {
	t.Helper()
	ok, err := usuarios.NuevoArgon2(argonDeTest, 1).Verificar(t.Context(), contrasena, hash)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// crearSesion inserta una sesión de la cuenta y devuelve el hash de su token.
func crearSesion(t *testing.T, pool *pgxpool.Pool) []byte {
	t.Helper()
	_, hash, err := sesion.NuevoToken()
	if err != nil {
		t.Fatal(err)
	}
	ahora := time.Now().UTC()
	if _, err := pool.Exec(t.Context(), `INSERT INTO sesiones (token_hash, usuario_id, creada_en, expira_en, ultimo_uso_en)
		SELECT $1, id, $2, $3, $2 FROM usuarios WHERE nick = 'recetario'`, hash, ahora, ahora.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return hash
}

func contarSesiones(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM sesiones s JOIN usuarios u ON u.id = s.usuario_id
		WHERE u.nick = 'recetario'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Todo en orden en un solo test: el nick es fijo y la base es una por paquete.
func TestCuentaSistema(t *testing.T) {
	pool := testdb.Pool(t)

	t.Run("rotar sin cuenta falla y no imprime contraseña", func(t *testing.T) {
		c := correrComando(t, pool, "--rotar")
		if !errors.Is(c.err, usuarios.ErrNoExisteCuentaSistema) || c.stdout != "" {
			t.Errorf("err=%v stdout=%q", c.err, c.stdout)
		}
	})

	t.Run("argumentos de más", func(t *testing.T) {
		if c := correrComando(t, pool, "otra"); c.err == nil || c.stdout != "" {
			t.Errorf("err=%v stdout=%q", c.err, c.stdout)
		}
	})

	t.Run("si @recetario es una cuenta común falla sin imprimir contraseña", func(t *testing.T) {
		if _, err := pool.Exec(t.Context(), `INSERT INTO usuarios (id, nick) VALUES ('019a0000-0000-7000-8000-0000000005b0', 'recetario')`); err != nil {
			t.Fatal(err)
		}
		c := correrComando(t, pool)
		if !errors.Is(c.err, usuarios.ErrNickSistemaOcupado) || c.stdout != "" {
			t.Errorf("err=%v stdout=%q", c.err, c.stdout)
		}
		if _, err := pool.Exec(t.Context(), `DELETE FROM usuarios WHERE nick = 'recetario'`); err != nil {
			t.Fatal(err)
		}
	})

	var primera string
	t.Run("la primera vez crea la cuenta e imprime la contraseña", func(t *testing.T) {
		c := correrComando(t, pool)
		if c.err != nil {
			t.Fatal(c.err)
		}
		primera = contrasenaDe(t, c.stdout)
		if strings.Contains(c.stderr, primera) {
			t.Error("la contraseña salió por stderr")
		}
		h := hashSistema(t, pool)
		if !strings.HasPrefix(h, "$argon2id$") || strings.Contains(h, primera) || !verifica(t, primera, h) {
			t.Errorf("hash = %q", h)
		}
		var esSistema bool
		var tope *int
		if err := pool.QueryRow(t.Context(), `SELECT es_sistema, tope_recetas FROM usuarios WHERE nick = 'recetario'`).
			Scan(&esSistema, &tope); err != nil || !esSistema || tope != nil {
			t.Errorf("es_sistema=%v tope=%v err=%v", esSistema, tope, err)
		}
	})

	t.Run("la segunda vez no hace nada y no imprime nada", func(t *testing.T) {
		antes := hashSistema(t, pool)
		c := correrComando(t, pool)
		if c.err != nil {
			t.Fatal(c.err)
		}
		if c.stdout != "" {
			t.Errorf("stdout = %q, se esperaba vacío", c.stdout)
		}
		if patronContrasena.MatchString(c.stderr) || !strings.Contains(c.stderr, "ya existe") {
			t.Errorf("stderr = %q", c.stderr)
		}
		if hashSistema(t, pool) != antes {
			t.Error("cambió el hash")
		}
	})

	t.Run("rotar cambia el hash y cierra todas las sesiones", func(t *testing.T) {
		crearSesion(t, pool)
		crearSesion(t, pool)
		antes := hashSistema(t, pool)
		c := correrComando(t, pool, "--rotar")
		if c.err != nil {
			t.Fatal(c.err)
		}
		nueva := contrasenaDe(t, c.stdout)
		h := hashSistema(t, pool)
		if h == antes || nueva == primera {
			t.Error("no cambió la contraseña")
		}
		if !verifica(t, nueva, h) || verifica(t, primera, h) {
			t.Error("el hash no corresponde a la contraseña nueva")
		}
		if n := contarSesiones(t, pool); n != 0 {
			t.Errorf("quedaron %d sesiones", n)
		}
	})
}
