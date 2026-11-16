package sesion

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

var ahoraFijo = time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

func ahora() time.Time { return ahoraFijo }

type validadorFalso struct {
	hash      []byte
	resultado Resultado
	err       error
	llamadas  int
}

func (v *validadorFalso) ValidarSesion(_ context.Context, h []byte) (Resultado, error) {
	v.llamadas++
	if v.err != nil {
		return Resultado{}, v.err
	}
	if !bytes.Equal(h, v.hash) {
		return Resultado{}, ErrSesionInvalida
	}
	return v.resultado, nil
}

type visto struct {
	usuario   uuid.UUID
	conSesion bool
	hash      []byte
	conHash   bool
}

func servir(t *testing.T, v Validador, cookie *http.Cookie) (*http.Response, visto) {
	t.Helper()
	var vi visto
	h := Cargar(v, Cookies{Secure: true}, ahora, slog.New(slog.DiscardHandler))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			vi.usuario, vi.conSesion = UsuarioDe(r.Context())
			vi.hash, vi.conHash = TokenHashDe(r.Context())
			w.WriteHeader(http.StatusNoContent)
		}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/yo", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result(), vi
}

func TestNuevoToken(t *testing.T) {
	token, hash, err := NuevoToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 || !tokenBienFormado(token) {
		t.Fatalf("token = %q", token)
	}
	if len(hash) != 32 || !bytes.Equal(hash, Hash(token)) {
		t.Fatal("el hash no es el SHA-256 del token")
	}
	otro, _, _ := NuevoToken()
	if otro == token {
		t.Fatal("dos tokens iguales")
	}
}

func TestCargarConSesionValida(t *testing.T) {
	token, hash, _ := NuevoToken()
	id := uuid.New()
	v := &validadorFalso{hash: hash, resultado: Resultado{UsuarioID: id}}
	res, vi := servir(t, v, &http.Cookie{Name: NombreCookie, Value: token})
	if !vi.conSesion || vi.usuario != id {
		t.Fatalf("usuario en contexto = %v %v", vi.usuario, vi.conSesion)
	}
	if !bytes.Equal(vi.hash, hash) {
		t.Fatal("falta el hash en el contexto")
	}
	if len(res.Cookies()) != 0 {
		t.Fatal("sin renovar no se reenvía la cookie")
	}
}

func TestCargarRenuevaLaCookie(t *testing.T) {
	token, hash, _ := NuevoToken()
	expira := ahoraFijo.Add(30 * 24 * time.Hour)
	v := &validadorFalso{hash: hash, resultado: Resultado{UsuarioID: uuid.New(), Renovada: true, ExpiraEn: expira}}
	res, _ := servir(t, v, &http.Cookie{Name: NombreCookie, Value: token})
	cs := res.Cookies()
	if len(cs) != 1 {
		t.Fatalf("cookies = %v", cs)
	}
	c := cs[0]
	if c.Value != token || c.MaxAge != 30*24*3600 || !c.HttpOnly || !c.Secure ||
		c.SameSite != http.SameSiteLaxMode || c.Path != "/api" {
		t.Fatalf("cookie renovada = %+v", c)
	}
}

func TestCargarSinCookieOInvalida(t *testing.T) {
	_, hash, _ := NuevoToken()
	v := &validadorFalso{hash: hash}

	_, vi := servir(t, v, nil)
	if vi.conSesion || vi.conHash {
		t.Fatal("sin cookie no hay sesión ni hash")
	}

	_, vi = servir(t, v, &http.Cookie{Name: NombreCookie, Value: "basura"})
	if vi.conSesion || vi.conHash || v.llamadas != 0 {
		t.Fatal("un token mal formado no llega a la base")
	}

	otro, otroHash, _ := NuevoToken()
	_, vi = servir(t, v, &http.Cookie{Name: NombreCookie, Value: otro})
	if vi.conSesion {
		t.Fatal("sesión inválida no autentica")
	}
	if !bytes.Equal(vi.hash, otroHash) {
		t.Fatal("el hash queda en el contexto aunque la sesión no valga (para cerrarla)")
	}
}

func TestCargarConErrorDeBase(t *testing.T) {
	token, _, _ := NuevoToken()
	v := &validadorFalso{err: errors.New("conexión rechazada")}
	res, _ := servir(t, v, &http.Cookie{Name: NombreCookie, Value: token})
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestCookieBorrar(t *testing.T) {
	s := Cookies{}.Borrar().String()
	for _, parte := range []string{"sesion=", "Path=/api", "Max-Age=0", "HttpOnly", "SameSite=Lax"} {
		if !bytes.Contains([]byte(s), []byte(parte)) {
			t.Errorf("cookie de borrado %q no tiene %q", s, parte)
		}
	}
	if bytes.Contains([]byte(s), []byte("Secure")) {
		t.Errorf("en dev no lleva Secure: %q", s)
	}
}
