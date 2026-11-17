package usuarios_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"recetario/internal/plataforma/db/testdb"
	"recetario/internal/plataforma/limite"
	"recetario/internal/plataforma/sesion"
	"recetario/internal/usuarios"
	"recetario/internal/usuarios/postgres"
)

const contrasena = "una contraseña"

type reloj struct {
	mu sync.Mutex
	t  time.Time
}

func (r *reloj) ahora() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.t
}

func (r *reloj) avanzar(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.t = r.t.Add(d)
}

type entorno struct {
	pool  *pgxpool.Pool
	svc   *usuarios.Servicio
	reloj *reloj
}

func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	pool := testdb.Pool(t)
	r := &reloj{t: time.Now().UTC().Truncate(time.Second)}
	hasheador := usuarios.NuevoArgon2(usuarios.ParamsArgon2{MemoriaKiB: 64, Iteraciones: 1, Paralelismo: 1}, 4)
	svc := usuarios.NuevoServicio(postgres.NuevoRepositorio(pool), hasheador, limite.NuevoEnMemoria(r.ahora), r.ahora)
	return &entorno{pool: pool, svc: svc, reloj: r}
}

// nickUnico evita choques entre tests que comparten la base.
func nickUnico(t *testing.T, prefijo string) string {
	t.Helper()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefijo + "_" + hex.EncodeToString(b)
}

var ipSeq struct {
	sync.Mutex
	n int
}

// ipUnica da una IP distinta por llamada para no mezclar los límites entre tests.
func ipUnica() string {
	ipSeq.Lock()
	defer ipSeq.Unlock()
	ipSeq.n++
	return fmt.Sprintf("10.%d.%d.%d", ipSeq.n>>16&255, ipSeq.n>>8&255, ipSeq.n&255)
}

func (e *entorno) registrar(t *testing.T, nick string) usuarios.Ingreso {
	t.Helper()
	ing, err := e.svc.Registrar(t.Context(), ipUnica(), nick, contrasena)
	if err != nil {
		t.Fatalf("registrar %q: %v", nick, err)
	}
	return ing
}

func campos(t *testing.T, err error) map[string]string {
	t.Helper()
	var v *usuarios.ErrorValidacion
	if !errors.As(err, &v) {
		t.Fatalf("se esperaba ErrorValidacion, vino %v", err)
	}
	m := map[string]string{}
	for _, c := range v.Campos {
		m[c.Campo] = usuarios.Codigo(c.Err)
	}
	return m
}

func TestRegistrar_NormalizaElNick(t *testing.T) {
	e := nuevoEntorno(t)
	base := nickUnico(t, "David")
	ing := e.registrar(t, "@"+base)
	esperado := strings.ToLower(base)
	if string(ing.Usuario.Nick) != esperado || ing.Usuario.Nick.Mostrar() != "@"+esperado {
		t.Fatalf("nick = %q", ing.Usuario.Nick)
	}
	var enDB, hash string
	if err := e.pool.QueryRow(t.Context(), "SELECT nick, password_hash FROM usuarios WHERE id = $1",
		ing.Usuario.ID).Scan(&enDB, &hash); err != nil {
		t.Fatal(err)
	}
	if enDB != esperado {
		t.Errorf("en la base quedó %q", enDB)
	}
	if !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, contrasena) {
		t.Errorf("password_hash = %q", hash)
	}
	if ing.Usuario.ID.Version() != 7 {
		t.Errorf("el id no es UUIDv7: %v", ing.Usuario.ID)
	}
}

func TestRegistrar_DavidConMayusculas(t *testing.T) {
	// Criterio de aceptación literal: @David_93 → david_93. Si ya existe de otra
	// corrida contra la misma base, igual se valida la normalización.
	e := nuevoEntorno(t)
	ing, err := e.svc.Registrar(t.Context(), ipUnica(), "@David_93", contrasena)
	if errors.Is(err, usuarios.ErrNickTomado) {
		return
	}
	if err != nil || ing.Usuario.Nick != "david_93" {
		t.Fatalf("Registrar(@David_93) = %q, %v", ing.Usuario.Nick, err)
	}
}

func TestRegistrar_Validacion(t *testing.T) {
	e := nuevoEntorno(t)
	_, err := e.svc.Registrar(t.Context(), ipUnica(), "@anonimo", contrasena)
	if got := campos(t, err); got["nick"] != "nick_reservado" || len(got) != 1 {
		t.Errorf("@anonimo: %v", got)
	}
	_, err = e.svc.Registrar(t.Context(), ipUnica(), "ab", "corta")
	if got := campos(t, err); got["nick"] != "nick_corto" || got["contrasena"] != "contrasena_corta" {
		t.Errorf("dos campos inválidos: %v", got)
	}
}

func TestRegistrar_NickTomado(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "repetido")
	e.registrar(t, nick)
	_, err := e.svc.Registrar(t.Context(), ipUnica(), "@"+strings.ToUpper(nick), contrasena)
	if !errors.Is(err, usuarios.ErrNickTomado) {
		t.Fatalf("se esperaba ErrNickTomado, vino %v", err)
	}
}

func TestRegistrar_NickDeCuentaEliminadaNoSeLibera(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "borrado")
	ing := e.registrar(t, nick)
	e.eliminarUsuario(t, ing)
	if _, err := e.svc.Registrar(t.Context(), ipUnica(), nick, contrasena); !errors.Is(err, usuarios.ErrNickTomado) {
		t.Fatalf("se esperaba ErrNickTomado, vino %v", err)
	}
}

func (e *entorno) eliminarUsuario(t *testing.T, ing usuarios.Ingreso) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(),
		"UPDATE usuarios SET eliminado_en = now(), password_hash = NULL WHERE id = $1", ing.Usuario.ID); err != nil {
		t.Fatal(err)
	}
}

func TestIngresar(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "ingreso")
	e.registrar(t, nick)

	ing, err := e.svc.Ingresar(t.Context(), ipUnica(), "@"+strings.ToUpper(nick), contrasena, nil)
	if err != nil {
		t.Fatalf("ingresar: %v", err)
	}
	if string(ing.Usuario.Nick) != nick || ing.Token == "" {
		t.Fatalf("ingreso = %+v", ing)
	}
}

func TestIngresar_ContrasenaNFC(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "nfc")
	if _, err := e.svc.Registrar(t.Context(), ipUnica(), nick, "contraseña"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, "contraseña", nil); err != nil {
		t.Fatalf("la ñ descompuesta debería valer igual: %v", err)
	}
}

func TestIngresar_NoDistingueLaCausa(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "causa")
	e.registrar(t, nick)
	eliminado := nickUnico(t, "eliminado")
	e.eliminarUsuario(t, e.registrar(t, eliminado))

	casos := map[string][2]string{
		"contraseña incorrecta": {nick, "otra contraseña"},
		"nick inexistente":      {nickUnico(t, "nadie"), contrasena},
		"nick inválido":         {"juan.perez", contrasena},
		"contraseña corta":      {nick, "x"},
		"cuenta eliminada":      {eliminado, contrasena},
		"anónimo (sin hash)":    {"anonimo", contrasena},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			_, err := e.svc.Ingresar(t.Context(), ipUnica(), c[0], c[1], nil)
			if !errors.Is(err, usuarios.ErrCredencialesInvalidas) || err != usuarios.ErrCredencialesInvalidas { //nolint:errorlint // mismo valor exacto: no se filtra la causa
				t.Fatalf("error = %v, se esperaba exactamente ErrCredencialesInvalidas", err)
			}
		})
	}
}

func TestIngresar_CierraLaSesionPrevia(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "previa")
	primera := e.registrar(t, nick)
	hashPrevio := sesion.Hash(primera.Token)

	segunda, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, contrasena, hashPrevio)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ValidarSesion(t.Context(), hashPrevio); !errors.Is(err, sesion.ErrSesionInvalida) {
		t.Fatalf("la sesión previa sigue viva: %v", err)
	}
	if _, err := e.svc.ValidarSesion(t.Context(), sesion.Hash(segunda.Token)); err != nil {
		t.Fatalf("la sesión nueva no vale: %v", err)
	}
}

func TestIngresar_ContrasenaMalNoCierraLaSesionPrevia(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "previamal")
	primera := e.registrar(t, nick)
	if _, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, "otra contraseña", sesion.Hash(primera.Token)); err == nil {
		t.Fatal("se esperaba error")
	}
	if _, err := e.svc.ValidarSesion(t.Context(), sesion.Hash(primera.Token)); err != nil {
		t.Fatalf("un ingreso fallido no debería cerrar la sesión actual: %v", err)
	}
}

func TestSesion_EnLaBaseSoloHayHash(t *testing.T) {
	e := nuevoEntorno(t)
	ing := e.registrar(t, nickUnico(t, "token"))
	var filas []string
	rows, err := e.pool.Query(t.Context(),
		"SELECT s::text, encode(token_hash, 'hex') FROM sesiones s WHERE usuario_id = $1", ing.Usuario.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var fila, hashHex string
		if err := rows.Scan(&fila, &hashHex); err != nil {
			t.Fatal(err)
		}
		filas = append(filas, fila)
		esperado := sha256.Sum256([]byte(ing.Token))
		if hashHex != hex.EncodeToString(esperado[:]) {
			t.Errorf("token_hash no es el SHA-256 del token")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(filas) != 1 {
		t.Fatalf("sesiones = %d", len(filas))
	}
	tokenHex := hex.EncodeToString([]byte(ing.Token))
	if strings.Contains(filas[0], ing.Token) || strings.Contains(filas[0], tokenHex) {
		t.Fatalf("el token aparece en claro en la fila: %s", filas[0])
	}
}

func TestSesionVigente_VencidaPorExpiraEn(t *testing.T) {
	e := nuevoEntorno(t)
	ing := e.registrar(t, nickUnico(t, "vencida"))
	h := sesion.Hash(ing.Token)
	// Sin uso por 30 días: expira_en queda en el pasado.
	e.reloj.avanzar(usuarios.DuracionSesion)
	if _, err := e.svc.ValidarSesion(t.Context(), h); !errors.Is(err, sesion.ErrSesionInvalida) {
		t.Fatalf("expira_en = ahora debería estar vencida: %v", err)
	}
	// Control: con el reloj un segundo antes, la misma fila vale.
	e.reloj.avanzar(-time.Second)
	if _, err := e.svc.ValidarSesion(t.Context(), h); err != nil {
		t.Fatalf("antes de expira_en debería valer: %v", err)
	}
}

func TestSesionVigente_UsuarioEliminado(t *testing.T) {
	e := nuevoEntorno(t)
	ing := e.registrar(t, nickUnico(t, "elimina"))
	h := sesion.Hash(ing.Token)
	if _, err := e.svc.ValidarSesion(t.Context(), h); err != nil {
		t.Fatalf("antes de eliminar: %v", err)
	}
	e.eliminarUsuario(t, ing)
	if _, err := e.svc.ValidarSesion(t.Context(), h); !errors.Is(err, sesion.ErrSesionInvalida) {
		t.Fatalf("con el usuario eliminado la sesión no vale: %v", err)
	}
}

func TestSesionVigente_TopeAbsoluto(t *testing.T) {
	e := nuevoEntorno(t)
	ing := e.registrar(t, nickUnico(t, "tope"))
	h := sesion.Hash(ing.Token)
	creada := e.reloj.ahora()
	// Se usa cada 20 días: nunca vence por inactividad, pero sí al cumplir 365 días.
	for e.reloj.ahora().Before(creada.Add(usuarios.TopeSesion - 20*24*time.Hour)) {
		e.reloj.avanzar(20 * 24 * time.Hour)
		res, err := e.svc.ValidarSesion(t.Context(), h)
		if err != nil {
			t.Fatalf("a los %v debería valer: %v", e.reloj.ahora().Sub(creada), err)
		}
		if res.ExpiraEn.After(creada.Add(usuarios.TopeSesion)) {
			t.Fatalf("expira_en %v pasa el tope", res.ExpiraEn)
		}
	}
	e.reloj.avanzar(creada.Add(usuarios.TopeSesion).Sub(e.reloj.ahora()))
	if _, err := e.svc.ValidarSesion(t.Context(), h); !errors.Is(err, sesion.ErrSesionInvalida) {
		t.Fatalf("a los 365 días debería vencer aunque se use: %v", err)
	}
}

func TestSesion_RenovacionCadaDiezMinutos(t *testing.T) {
	e := nuevoEntorno(t)
	ing := e.registrar(t, nickUnico(t, "renueva"))
	h := sesion.Hash(ing.Token)

	e.reloj.avanzar(5 * time.Minute)
	res, err := e.svc.ValidarSesion(t.Context(), h)
	if err != nil || res.Renovada {
		t.Fatalf("a los 5 min no se renueva: %+v %v", res, err)
	}
	e.reloj.avanzar(6 * time.Minute)
	res, err = e.svc.ValidarSesion(t.Context(), h)
	if err != nil || !res.Renovada {
		t.Fatalf("a los 11 min se renueva: %+v %v", res, err)
	}
	if want := e.reloj.ahora().Add(usuarios.DuracionSesion); !res.ExpiraEn.Equal(want) {
		t.Errorf("expira = %v, se esperaba %v", res.ExpiraEn, want)
	}
	var expiraDB, usoDB time.Time
	if err := e.pool.QueryRow(t.Context(), "SELECT expira_en, ultimo_uso_en FROM sesiones WHERE token_hash = $1", h).
		Scan(&expiraDB, &usoDB); err != nil {
		t.Fatal(err)
	}
	if !expiraDB.Equal(res.ExpiraEn) || !usoDB.Equal(e.reloj.ahora()) {
		t.Errorf("en la base: expira %v, uso %v", expiraDB, usoDB)
	}
}

func TestSalir(t *testing.T) {
	e := nuevoEntorno(t)
	ing := e.registrar(t, nickUnico(t, "salir"))
	h := sesion.Hash(ing.Token)
	if err := e.svc.Salir(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ValidarSesion(t.Context(), h); !errors.Is(err, sesion.ErrSesionInvalida) {
		t.Fatalf("después de salir la sesión no vale: %v", err)
	}
	if err := e.svc.Salir(t.Context(), h); err != nil {
		t.Fatalf("salir dos veces no es error: %v", err)
	}
	if err := e.svc.Salir(t.Context(), nil); err != nil {
		t.Fatalf("salir sin sesión no es error: %v", err)
	}
}

func TestYo(t *testing.T) {
	e := nuevoEntorno(t)
	ing := e.registrar(t, nickUnico(t, "yo"))
	u, err := e.svc.Yo(t.Context(), ing.Usuario.ID, true)
	if err != nil || u.Nick != ing.Usuario.Nick {
		t.Fatalf("Yo = %+v %v", u, err)
	}
	if _, err := e.svc.Yo(t.Context(), ing.Usuario.ID, false); !errors.Is(err, usuarios.ErrNoAutenticado) {
		t.Fatalf("sin sesión: %v", err)
	}
}

func TestLimite_RegistroPorIP(t *testing.T) {
	e := nuevoEntorno(t)
	ip := ipUnica()
	for i := range usuarios.LimiteRegistroPorIP.Max {
		if _, err := e.svc.Registrar(t.Context(), ip, nickUnico(t, fmt.Sprint("lim", i)), contrasena); err != nil {
			t.Fatalf("registro %d: %v", i+1, err)
		}
	}
	_, err := e.svc.Registrar(t.Context(), ip, nickUnico(t, "limx"), contrasena)
	var lim *usuarios.LimiteExcedido
	if !errors.As(err, &lim) || !errors.Is(err, usuarios.ErrDemasiadosIntentos) || lim.Espera <= 0 {
		t.Fatalf("el sexto registro debería limitarse: %v", err)
	}
	if _, err := e.svc.Registrar(t.Context(), ipUnica(), nickUnico(t, "limy"), contrasena); err != nil {
		t.Fatalf("otra IP no se ve afectada: %v", err)
	}
	e.reloj.avanzar(time.Hour)
	if _, err := e.svc.Registrar(t.Context(), ip, nickUnico(t, "limz"), contrasena); err != nil {
		t.Fatalf("pasada la hora se libera: %v", err)
	}
}

func TestLimite_AtacanteDesdeUnaIPNoTrabaALaVictima(t *testing.T) {
	e := nuevoEntorno(t)
	victima := nickUnico(t, "victima")
	e.registrar(t, victima)
	atacante := ipUnica()
	for range usuarios.LimiteIngresoPorNickIP.Max {
		_, _ = e.svc.Ingresar(t.Context(), atacante, victima, "probando 123", nil)
	}
	if _, err := e.svc.Ingresar(t.Context(), atacante, victima, contrasena, nil); !errors.Is(err, usuarios.ErrDemasiadosIntentos) {
		t.Fatalf("el atacante debería estar limitado: %v", err)
	}
	if _, err := e.svc.Ingresar(t.Context(), ipUnica(), victima, contrasena, nil); err != nil {
		t.Fatalf("la víctima desde su IP debería poder ingresar: %v", err)
	}
}

func TestLimite_PorNickSoloEsMasAlto(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "distribuido")
	e.registrar(t, nick)
	// Muchas IPs distintas, menos del límite por (nick + IP) cada una.
	for range usuarios.LimiteIngresoPorNick.Max {
		_, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, "probando 123", nil)
		if !errors.Is(err, usuarios.ErrCredencialesInvalidas) {
			t.Fatalf("antes del tope por nick: %v", err)
		}
	}
	if _, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, contrasena, nil); !errors.Is(err, usuarios.ErrDemasiadosIntentos) {
		t.Fatalf("pasadas %d en la hora, el nick queda limitado: %v", usuarios.LimiteIngresoPorNick.Max, err)
	}
	e.reloj.avanzar(time.Hour)
	if _, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, contrasena, nil); err != nil {
		t.Fatalf("pasada la hora se libera: %v", err)
	}
}

func TestLimite_ValoresAcordados(t *testing.T) {
	// ARQUITECTURA §4. Si cambian, que sea a propósito (y actualizar el doc y el contrato).
	casos := map[string]struct {
		regla limite.Regla
		max   int
		vent  time.Duration
	}{
		"registro por IP":     {usuarios.LimiteRegistroPorIP, 5, time.Hour},
		"ingreso por IP":      {usuarios.LimiteIngresoPorIP, 30, time.Minute},
		"ingreso por nick+IP": {usuarios.LimiteIngresoPorNickIP, 10, time.Minute},
		"ingreso por nick":    {usuarios.LimiteIngresoPorNick, 100, time.Hour},
	}
	for nombre, c := range casos {
		if c.regla.Max != c.max || c.regla.Ventana != c.vent {
			t.Errorf("%s = %d/%v, se esperaba %d/%v", nombre, c.regla.Max, c.regla.Ventana, c.max, c.vent)
		}
	}
}

func TestLimite_IngresoPorIP(t *testing.T) {
	e := nuevoEntorno(t)
	ip := ipUnica()
	for i := range usuarios.LimiteIngresoPorIP.Max {
		// Nicks distintos: el que corta es el límite por IP, no el de nick + IP.
		_, err := e.svc.Ingresar(t.Context(), ip, nickUnico(t, fmt.Sprint("spray", i)), contrasena, nil)
		if !errors.Is(err, usuarios.ErrCredencialesInvalidas) {
			t.Fatalf("intento %d de %d desde la IP debería pasar el límite: %v", i+1, usuarios.LimiteIngresoPorIP.Max, err)
		}
	}
	if _, err := e.svc.Ingresar(t.Context(), ip, nickUnico(t, "spray"), contrasena, nil); !errors.Is(err, usuarios.ErrDemasiadosIntentos) {
		t.Fatalf("la IP debería estar limitada: %v", err)
	}
}

func TestLimite_NickIPCortaAntesQueLaIP(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "nickip")
	e.registrar(t, nick)
	otro := nickUnico(t, "vecino")
	e.registrar(t, otro)
	ip := ipUnica()
	for range usuarios.LimiteIngresoPorNickIP.Max {
		_, _ = e.svc.Ingresar(t.Context(), ip, nick, "probando 123", nil)
	}
	if _, err := e.svc.Ingresar(t.Context(), ip, nick, contrasena, nil); !errors.Is(err, usuarios.ErrDemasiadosIntentos) {
		t.Fatalf("a los %d intentos contra el mismo nick desde la IP debería cortar: %v", usuarios.LimiteIngresoPorNickIP.Max, err)
	}
	// La IP todavía no llegó a su límite: otra persona detrás de la misma IP puede ingresar.
	if _, err := e.svc.Ingresar(t.Context(), ip, otro, contrasena, nil); err != nil {
		t.Fatalf("otro nick desde la misma IP debería poder ingresar: %v", err)
	}
}

func TestIngresar_BorraSesionesVencidasDelUsuario(t *testing.T) {
	e := nuevoEntorno(t)
	nick := nickUnico(t, "limpieza")
	vieja := e.registrar(t, nick)
	e.reloj.avanzar(usuarios.DuracionSesion + time.Hour)
	if _, err := e.svc.Ingresar(t.Context(), ipUnica(), nick, contrasena, nil); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM sesiones WHERE token_hash = $1",
		sesion.Hash(vieja.Token)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("la sesión vencida debería haberse borrado al ingresar")
	}
}

func TestNicksDe(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	a, err := e.svc.Registrar(ctx, ipUnica(), nickUnico(t, "va"), contrasena)
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.svc.Registrar(ctx, ipUnica(), nickUnico(t, "vb"), contrasena)
	if err != nil {
		t.Fatal(err)
	}
	e.eliminarUsuario(t, b)
	got, err := e.svc.NicksDe(ctx, []uuid.UUID{a.Usuario.ID, b.Usuario.ID, a.Usuario.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got[a.Usuario.ID] != string(a.Usuario.Nick) || got[b.Usuario.ID] != "anonimo" || len(got) != 2 {
		t.Fatalf("NicksDe = %v", got)
	}
	if _, err := e.svc.NicksDe(ctx, []uuid.UUID{uuid.New()}); !errors.Is(err, usuarios.ErrNoEncontrado) {
		t.Fatalf("id inexistente: err = %v", err)
	}
	if got, err := e.svc.NicksDe(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("NicksDe(nil) = %v, %v", got, err)
	}
}

func TestNickDe(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := t.Context()
	nick := nickUnico(t, "autor")
	ing, err := e.svc.Registrar(ctx, ipUnica(), nick, contrasena)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.NickDe(ctx, ing.Usuario.ID)
	if err != nil || got != nick {
		t.Fatalf("NickDe = %q, %v; se esperaba %q", got, err, nick)
	}
	// Un autor eliminado se muestra como anonimo (ARQUITECTURA §9).
	if _, err := e.pool.Exec(ctx, "UPDATE usuarios SET eliminado_en = now() WHERE id = $1", ing.Usuario.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.NickDe(ctx, ing.Usuario.ID); err != nil || got != "anonimo" {
		t.Fatalf("eliminado: NickDe = %q, %v", got, err)
	}
	if _, err := e.svc.NickDe(ctx, [16]byte{1}); !errors.Is(err, usuarios.ErrNoEncontrado) {
		t.Fatalf("inexistente: %v", err)
	}
}

// insertarSesiones crea n sesiones del usuario con creada_en y expira_en dados (SQL
// directo: el servicio no deja crear sesiones en el pasado).
func insertarSesiones(t *testing.T, pool *pgxpool.Pool, usuario uuid.UUID, n int, creada, expira time.Time) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO sesiones (token_hash, usuario_id, creada_en, expira_en, ultimo_uso_en)
		SELECT sha256(gen_random_uuid()::text::bytea), $1, $2, $3, $2 FROM generate_series(1, $4)`,
		usuario, creada, expira, n); err != nil {
		t.Fatal(err)
	}
}

func contarSesiones(t *testing.T, pool *pgxpool.Pool, usuario uuid.UUID, vigentes bool, ahora time.Time) int {
	t.Helper()
	var n int
	q := `SELECT count(*) FROM sesiones WHERE usuario_id = $1 AND (expira_en > $2) = $3`
	if err := pool.QueryRow(t.Context(), q, usuario, ahora, vigentes).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBarrerSesionesVencidas(t *testing.T) {
	e := nuevoEntorno(t)
	ahora := e.reloj.ahora()
	ana := e.registrar(t, nickUnico(t, "barre"))
	beto := e.registrar(t, nickUnico(t, "barre"))
	// Más de dos lotes vencidas por inactividad, repartidas entre dos usuarios.
	insertarSesiones(t, e.pool, ana.Usuario.ID, 1500, ahora.Add(-40*24*time.Hour), ahora.Add(-10*24*time.Hour))
	insertarSesiones(t, e.pool, beto.Usuario.ID, 1200, ahora.Add(-31*24*time.Hour), ahora.Add(-time.Second))
	// Vence justo ahora (expira_en = ahora): vencida, como en SesionVigente.
	insertarSesiones(t, e.pool, beto.Usuario.ID, 1, ahora.Add(-30*24*time.Hour), ahora)
	// Llegó al tope de 365 días aunque se usó: expira_en = creada_en + 365 días, ya pasado.
	creadaTope := ahora.Add(-usuarios.TopeSesion - time.Hour)
	insertarSesiones(t, e.pool, ana.Usuario.ID, 1, creadaTope, creadaTope.Add(usuarios.TopeSesion))
	// Vigentes: la del registro de cada uno y una cerca del tope que todavía no llegó.
	insertarSesiones(t, e.pool, ana.Usuario.ID, 3, ahora.Add(-364*24*time.Hour), ahora.Add(24*time.Hour))

	n, err := e.svc.BarrerSesionesVencidas(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Otros tests de este paquete pueden dejar vencidas: al menos las nuestras.
	if n < 1500+1200+1+1 {
		t.Errorf("borró %d, se esperaban al menos %d", n, 1500+1200+1+1)
	}
	for _, u := range []usuarios.Ingreso{ana, beto} {
		if v := contarSesiones(t, e.pool, u.Usuario.ID, false, ahora); v != 0 {
			t.Errorf("%s: quedaron %d vencidas", u.Usuario.Nick, v)
		}
	}
	if v := contarSesiones(t, e.pool, ana.Usuario.ID, true, ahora); v != 4 {
		t.Errorf("ana: %d vigentes, se esperaban 4", v)
	}
	if v := contarSesiones(t, e.pool, beto.Usuario.ID, true, ahora); v != 1 {
		t.Errorf("beto: %d vigentes, se esperaba 1", v)
	}
	if _, err := e.svc.ValidarSesion(t.Context(), sesion.Hash(ana.Token)); err != nil {
		t.Errorf("la sesión vigente de ana dejó de valer: %v", err)
	}
	// Sin nada para borrar, 0 y sin error.
	if n, err := e.svc.BarrerSesionesVencidas(t.Context()); err != nil || n != 0 {
		t.Errorf("segunda pasada: %d, %v", n, err)
	}
}
