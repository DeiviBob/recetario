package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"recetario/internal/plataforma/db"
	"recetario/internal/plataforma/db/testdb"
)

// Un Postgres propio (no el de testdb.Pool): las pruebas crean y borran bases enteras
// y corren pg_dump/pg_restore dentro del contenedor con docker exec, como el comando
// real lo hace con docker compose exec. Nunca se toca la base de desarrollo.
var (
	onceServidor sync.Once
	urlServidor  string
	idServidor   string
	errServidor  error
)

func servidor(t *testing.T) (url, id string) {
	t.Helper()
	if testing.Short() {
		t.Skip("test de integración con Postgres: se saltea con -short")
	}
	onceServidor.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		c, err := postgres.Run(ctx, testdb.Imagen,
			postgres.WithDatabase("recetario"),
			postgres.WithUsername("recetario"),
			postgres.WithPassword("recetario"),
			postgres.BasicWaitStrategies(),
		)
		if err != nil {
			errServidor = err
			return
		}
		idServidor = c.GetContainerID()
		urlServidor, errServidor = c.ConnectionString(ctx, "sslmode=disable")
	})
	if errServidor != nil {
		t.Fatalf("levantar Postgres de test (¿está Docker corriendo?): %v", errServidor)
	}
	return urlServidor, idServidor
}

// urlDe cambia la base de una URL.
func urlDe(t *testing.T, url, base string) string {
	t.Helper()
	antes, despues, ok := strings.Cut(url, "/recetario?")
	if !ok {
		t.Fatalf("URL inesperada: %s", url)
	}
	return antes + "/" + base + "?" + despues
}

// prueba es una base migrada con datos, un MEDIA_DIR con sus fotos y un destino de respaldos.
type prueba struct {
	e       entorno
	salida  *bytes.Buffer
	destino string
}

func nuevaPrueba(t *testing.T, base string) *prueba {
	t.Helper()
	url, id := servidor(t)
	c, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	nombre := pgx.Identifier{base}.Sanitize()
	for _, q := range []string{"DROP DATABASE IF EXISTS " + nombre + " WITH (FORCE)", "CREATE DATABASE " + nombre} {
		if _, err := c.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	_ = c.Close(t.Context())
	urlBase := urlDe(t, url, base)
	if err := testdb.Migrar(t.Context(), urlBase); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	salida := &bytes.Buffer{}
	p := &prueba{
		e: entorno{
			url:             urlBase,
			mediaDir:        filepath.Join(dir, "data", "media"),
			exec:            []string{"docker", "exec", "-i", id},
			basesProhibidas: []string{"recetario_carga", "recetario_e2e"},
			stdin:           strings.NewReader(base + "\n"),
			stdout:          salida,
			ahora:           func() time.Time { return time.Date(2026, 11, 18, 15, 30, 0, 0, time.UTC) },
			espacioLibre:    func(string) (uint64, error) { return 1 << 40, nil },
		},
		salida:  salida,
		destino: filepath.Join(dir, "respaldos"),
	}
	p.sembrar(t)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("salida del comando:\n%s", salida.String())
		}
	})
	return p
}

func (p *prueba) conn(t *testing.T) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(t.Context(), p.e.url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func (p *prueba) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := p.conn(t).Exec(t.Context(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// sembrar: 2 usuarios (+ anonimo de la migración), 3 recetas (una con soft delete),
// 2 fotos con sus archivos y 1 sesión.
func (p *prueba) sembrar(t *testing.T) {
	t.Helper()
	u1, u2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	p.exec(t, `INSERT INTO usuarios (id, nick) VALUES ($1, 'ana'), ($2, 'beto')`, u1, u2)
	var recetas []uuid.UUID
	for i := range 3 {
		r := uuid.Must(uuid.NewV7())
		recetas = append(recetas, r)
		p.exec(t, `INSERT INTO recetas (id, usuario_id, nombre, porciones_base, ingredientes, pasos, observaciones, fotos,
			tags, tags_busqueda, nombre_busqueda, ingredientes_busqueda, creada_en, actualizada_en, eliminado_en)
			VALUES ($1, $2, $3, 1, '[]', '[]', '[]', '[]', '{}', '{}', 'r', '', now(), now(), $4)`,
			r, u1, fmt.Sprintf("Receta %d", i), map[bool]any{true: time.Now(), false: nil}[i == 2])
	}
	for i := range 2 {
		m := uuid.Must(uuid.NewV7())
		s := m.String()
		mini, pant := s[len(s)-2:]+"/"+s+"-miniatura.jpg", s[len(s)-2:]+"/"+s+"-pantalla.jpg"
		p.exec(t, `INSERT INTO media (id, usuario_id, receta_id, clave_miniatura, clave_pantalla, ancho, alto, bytes, creado_en)
			VALUES ($1, $2, $3, $4, $5, 10, 10, 100, now())`, m, u1, recetas[i], mini, pant)
		escribir(t, filepath.Join(p.e.mediaDir, filepath.FromSlash(mini)), "mini "+s)
		escribir(t, filepath.Join(p.e.mediaDir, filepath.FromSlash(pant)), "pantalla "+s)
	}
	p.exec(t, `INSERT INTO sesiones (token_hash, usuario_id, creada_en, expira_en, ultimo_uso_en)
		VALUES ($1, $2, now(), now() + interval '1 day', now())`, bytes.Repeat([]byte{7}, 32), u1)
}

func (p *prueba) cantidades(t *testing.T) Cantidades {
	t.Helper()
	q, err := leerCantidades(t.Context(), p.conn(t))
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func (p *prueba) contar(t *testing.T, tabla string) int {
	t.Helper()
	var n int
	if err := p.conn(t).QueryRow(t.Context(), "SELECT count(*) FROM "+tabla).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (p *prueba) respaldar(t *testing.T) string {
	t.Helper()
	carpeta, err := respaldar(t.Context(), p.e, "prueba", p.destino)
	if err != nil {
		t.Fatalf("respaldar: %v", err)
	}
	return carpeta
}

// conConfirmacion devuelve el entorno con otra respuesta a la confirmación.
func (p *prueba) conConfirmacion(respuesta string) entorno {
	e := p.e
	e.stdin = strings.NewReader(respuesta + "\n")
	return e
}

// marcar agrega un usuario después del respaldo: si sigue ahí, la base no se tocó.
func (p *prueba) marcar(t *testing.T) {
	t.Helper()
	p.exec(t, `INSERT INTO usuarios (id, nick) VALUES ($1, 'marcador')`, uuid.Must(uuid.NewV7()))
}

func (p *prueba) sigueMarcada(t *testing.T) {
	t.Helper()
	var n int
	if err := p.conn(t).QueryRow(t.Context(), `SELECT count(*) FROM usuarios WHERE nick = 'marcador'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("la base se tocó: marcador = %d, %v", n, err)
	}
}

func (p *prueba) sinRestosDeRestauracion(t *testing.T) {
	t.Helper()
	for _, d := range []string{p.e.mediaDir + ".restaurando", p.e.mediaDir + ".anterior"} {
		if _, err := os.Lstat(d); err == nil {
			t.Errorf("quedó %s", d)
		}
	}
}

func TestRespaldarYRestaurar(t *testing.T) {
	p := nuevaPrueba(t, "respaldo_punta_a_punta")
	fotos := contenido(t, p.e.mediaDir)
	antes := p.cantidades(t)
	// Un temporal a medio escribir del almacén no entra en el respaldo.
	escribir(t, filepath.Join(p.e.mediaDir, "zz", "x.jpg.tmp-0011223344556677"), "temporal")

	carpeta := p.respaldar(t)
	if filepath.Base(carpeta) != "2026-11-18-1530-prueba" {
		t.Fatalf("carpeta = %s", carpeta)
	}
	if _, err := os.Stat(carpeta + sufijoIncompleto); err == nil {
		t.Fatal("quedó la carpeta .incompleto")
	}
	m, err := leerManifiesto(carpeta)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Cantidades{Usuarios: 3, Recetas: 3, Media: 2}); m.Cantidades != want || antes != want {
		t.Fatalf("cantidades: manifiesto %+v, base %+v, se esperaba %+v", m.Cantidades, antes, want)
	}
	if m.VersionGoose < 15 || !strings.HasPrefix(m.VersionPostgres, "17") || m.Base != "respaldo_punta_a_punta" || m.Etiqueta != "prueba" {
		t.Fatalf("manifiesto: %+v", m)
	}
	if err := verificarArchivos(carpeta, m); err != nil {
		t.Fatalf("los sha256 del manifiesto no coinciden con los archivos: %v", err)
	}
	if _, err := respaldar(t.Context(), p.e, "prueba", p.destino); !errors.Is(err, ErrRespaldoExiste) {
		t.Fatalf("segundo respaldo con el mismo nombre: err = %v", err)
	}

	// Cambios después del respaldo: la restauración tiene que deshacerlos todos.
	p.marcar(t)
	p.exec(t, `DELETE FROM sesiones`)
	p.exec(t, `INSERT INTO sesiones (token_hash, usuario_id, creada_en, expira_en, ultimo_uso_en)
		SELECT $1, id, now(), now() + interval '1 day', now() FROM usuarios WHERE nick = 'beto'`, bytes.Repeat([]byte{9}, 32))
	for k := range fotos {
		if err := os.Remove(filepath.Join(p.e.mediaDir, filepath.FromSlash(k))); err != nil {
			t.Fatal(err)
		}
		break
	}
	escribir(t, filepath.Join(p.e.mediaDir, "ff", "suelto.jpg"), "sin fila")

	if err := restaurar(t.Context(), p.e, carpeta); err != nil {
		t.Fatalf("restaurar: %v", err)
	}
	if got := p.cantidades(t); got != m.Cantidades {
		t.Fatalf("cantidades restauradas %+v, manifiesto %+v", got, m.Cantidades)
	}
	if n := p.contar(t, "sesiones"); n != 0 {
		t.Fatalf("sesiones restauradas = %d: el respaldo no lleva sus filas", n)
	}
	if n := p.contar(t, "recetas WHERE eliminado_en IS NOT NULL"); n != 1 {
		t.Fatalf("recetas con soft delete = %d, se esperaba 1", n)
	}
	got := contenido(t, p.e.mediaDir)
	if len(got) != len(fotos) {
		t.Fatalf("MEDIA_DIR restaurado tiene %d archivos, se esperaban %d: %v", len(got), len(fotos), got)
	}
	for k, v := range fotos {
		if got[k] != v {
			t.Errorf("%s restaurado = %q, se esperaba %q", k, got[k], v)
		}
	}
	p.sinRestosDeRestauracion(t)
	if !strings.Contains(p.salida.String(), "Cantidades iguales al manifiesto") ||
		!strings.Contains(p.salida.String(), "0 archivos faltantes, 0 archivos sin fila") {
		t.Fatalf("la salida no informa la verificación:\n%s", p.salida.String())
	}
	if err := verificarMedia(t.Context(), p.e); err != nil {
		t.Fatalf("verificar-media después de restaurar: %v", err)
	}
}

func TestRestaurarFrenaConSha256Alterado(t *testing.T) {
	p := nuevaPrueba(t, "respaldo_alterado")
	carpeta := p.respaldar(t)
	fotos := contenido(t, p.e.mediaDir)
	p.marcar(t)

	t.Run("un byte cambiado en media.tar", func(t *testing.T) {
		ruta := filepath.Join(carpeta, archivoMedia)
		original, err := os.ReadFile(ruta)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.WriteFile(ruta, original, 0o600) })
		alterado := bytes.Clone(original)
		alterado[len(alterado)/2] ^= 0xff
		if err := os.WriteFile(ruta, alterado, 0o600); err != nil {
			t.Fatal(err)
		}
		err = restaurar(t.Context(), p.e, carpeta)
		if !errors.Is(err, ErrArchivoAlterado) || !strings.Contains(err.Error(), archivoMedia) {
			t.Fatalf("err = %v, se esperaba ErrArchivoAlterado por media.tar", err)
		}
	})
	t.Run("sha256 cambiado en el manifiesto", func(t *testing.T) {
		m, err := leerManifiesto(carpeta)
		if err != nil {
			t.Fatal(err)
		}
		original := m
		a := m.Archivos[archivoDump]
		a.Sha256 = strings.Repeat("0", 64)
		m.Archivos = map[string]Archivo{archivoDump: a, archivoMedia: m.Archivos[archivoMedia]}
		if err := escribirManifiesto(carpeta, m); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = escribirManifiesto(carpeta, original) })
		if err := restaurar(t.Context(), p.e, carpeta); !errors.Is(err, ErrArchivoAlterado) || !strings.Contains(err.Error(), archivoDump) {
			t.Fatalf("err = %v, se esperaba ErrArchivoAlterado por recetario.dump", err)
		}
	})
	p.sigueMarcada(t)
	if got := contenido(t, p.e.mediaDir); len(got) != len(fotos) {
		t.Fatalf("MEDIA_DIR cambió: %v", got)
	}
	p.sinRestosDeRestauracion(t)
}

func TestSinEspacio(t *testing.T) {
	p := nuevaPrueba(t, "respaldo_sin_espacio")
	carpeta := p.respaldar(t)
	p.marcar(t)
	e := p.e
	e.espacioLibre = func(string) (uint64, error) { return 1024, nil }

	_, err := respaldar(t.Context(), e, "otro", p.destino)
	if !errors.Is(err, ErrSinEspacio) || !strings.Contains(err.Error(), "faltan") {
		t.Fatalf("respaldar: err = %v, se esperaba ErrSinEspacio con lo que falta", err)
	}
	if _, err := os.Stat(filepath.Join(p.destino, "2026-11-18-1530-otro"+sufijoIncompleto)); err == nil {
		t.Fatal("creó la carpeta del respaldo sin espacio")
	}

	// media.tar de este respaldo pesa unos KB: con 1 KB libre no entra.
	err = restaurar(t.Context(), e, carpeta)
	if !errors.Is(err, ErrSinEspacio) || !strings.Contains(err.Error(), "faltan") {
		t.Fatalf("restaurar: err = %v, se esperaba ErrSinEspacio con lo que falta", err)
	}
	p.sigueMarcada(t)
	p.sinRestosDeRestauracion(t)
}

func TestRestaurarConTarInvalidoNoTocaLaBase(t *testing.T) {
	p := nuevaPrueba(t, "respaldo_tar_invalido")
	carpeta := p.respaldar(t)
	fotos := contenido(t, p.e.mediaDir)
	p.marcar(t)

	// Un tar con una entrada que se sale del directorio, con el manifiesto al día: los
	// sha256 pasan y la extracción tiene que frenar antes del DROP.
	datos := tarCon(t, []tar.Header{
		{Typeflag: tar.TypeDir, Name: "media/", Mode: 0o750},
		{Typeflag: tar.TypeReg, Name: "media/ab/bien.jpg", Size: 3, Mode: 0o600},
		{Typeflag: tar.TypeReg, Name: "media/../fuera.jpg", Size: 3, Mode: 0o600},
	})
	if err := os.WriteFile(filepath.Join(carpeta, archivoMedia), datos, 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := leerManifiesto(carpeta)
	if err != nil {
		t.Fatal(err)
	}
	if m.Archivos[archivoMedia], err = describirArchivo(filepath.Join(carpeta, archivoMedia)); err != nil {
		t.Fatal(err)
	}
	if err := escribirManifiesto(carpeta, m); err != nil {
		t.Fatal(err)
	}

	if err := restaurar(t.Context(), p.e, carpeta); !errors.Is(err, ErrEntradaNoSoportada) {
		t.Fatalf("err = %v, se esperaba ErrEntradaNoSoportada", err)
	}
	p.sigueMarcada(t)
	if got := contenido(t, p.e.mediaDir); len(got) != len(fotos) {
		t.Fatalf("MEDIA_DIR cambió: %v", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(p.e.mediaDir), "fuera.jpg")); err == nil {
		t.Fatal("escribió fuera del directorio")
	}
	p.sinRestosDeRestauracion(t)
}

func TestRestaurarConfirmacionYBasesProhibidas(t *testing.T) {
	p := nuevaPrueba(t, "respaldo_confirmacion")
	carpeta := p.respaldar(t)
	p.marcar(t)

	for _, respuesta := range []string{"", "si", "recetario", "RESPALDO_CONFIRMACION"} {
		if err := restaurar(t.Context(), p.conConfirmacion(respuesta), carpeta); !errors.Is(err, ErrCancelado) {
			t.Fatalf("confirmación %q: err = %v, se esperaba ErrCancelado", respuesta, err)
		}
	}
	e := p.e
	e.stdin = strings.NewReader("") // stdin cerrado sin respuesta
	if err := restaurar(t.Context(), e, carpeta); !errors.Is(err, ErrCancelado) {
		t.Fatalf("sin stdin: err = %v", err)
	}
	p.sigueMarcada(t)
	p.sinRestosDeRestauracion(t)

	// Contra las bases de carga y e2e se niega sin conectarse (puerto 1: nada escucha).
	for _, base := range []string{"recetario_carga", "recetario_e2e"} {
		e := p.conConfirmacion(base)
		e.url = "postgres://recetario:recetario@127.0.0.1:1/" + base + "?sslmode=disable"
		if err := restaurar(t.Context(), e, carpeta); !errors.Is(err, ErrBaseProhibida) {
			t.Fatalf("%s: err = %v, se esperaba ErrBaseProhibida", base, err)
		}
	}
}

func TestNoCorreConLaAPIConectada(t *testing.T) {
	p := nuevaPrueba(t, "respaldo_api")
	carpeta := p.respaldar(t)
	p.marcar(t)
	api, err := db.ConectarComo(t.Context(), p.e.url, db.NombreAPI)
	if err != nil {
		t.Fatal(err)
	}
	defer api.Close()

	if _, err := respaldar(t.Context(), p.e, "con-api", p.destino); !errors.Is(err, ErrAPICorriendo) {
		t.Fatalf("respaldar con la API conectada: err = %v", err)
	}
	if err := restaurar(t.Context(), p.e, carpeta); !errors.Is(err, ErrAPICorriendo) {
		t.Fatalf("restaurar con la API conectada: err = %v", err)
	}
	p.sigueMarcada(t)

	// Otras conexiones (psql, un test) solo generan un aviso.
	api.Close()
	otra, err := db.ConectarComo(t.Context(), p.e.url, "psql")
	if err != nil {
		t.Fatal(err)
	}
	defer otra.Close()
	p.salida.Reset()
	if _, err := respaldar(t.Context(), p.e, "sin-api", p.destino); err != nil {
		t.Fatalf("respaldar con otra conexión abierta: %v", err)
	}
	if !strings.Contains(p.salida.String(), "Aviso: hay otras conexiones abiertas") {
		t.Fatalf("falta el aviso de otras conexiones:\n%s", p.salida.String())
	}
}

func TestVerificarMedia(t *testing.T) {
	p := nuevaPrueba(t, "respaldo_consistencia")
	var clave string
	if err := p.conn(t).QueryRow(t.Context(), `SELECT clave_pantalla FROM media ORDER BY id LIMIT 1`).Scan(&clave); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p.e.mediaDir, filepath.FromSlash(clave))); err != nil {
		t.Fatal(err)
	}
	escribir(t, filepath.Join(p.e.mediaDir, "ff", "suelto.jpg"), "sin fila")

	inf, err := consistencia(t.Context(), p.conn(t), p.e.mediaDir)
	if err != nil {
		t.Fatal(err)
	}
	if inf.Filas != 2 || len(inf.Faltantes) != 1 || !strings.HasPrefix(inf.Faltantes[0], clave) ||
		len(inf.SinFila) != 1 || inf.SinFila[0] != "ff/suelto.jpg" {
		t.Fatalf("informe = %+v", inf)
	}
	if err := verificarMedia(t.Context(), p.e); !errors.Is(err, ErrMediaFaltante) {
		t.Fatalf("verificar-media: err = %v, se esperaba ErrMediaFaltante", err)
	}
	if !strings.Contains(p.salida.String(), clave) || !strings.Contains(p.salida.String(), "ff/suelto.jpg") {
		t.Fatalf("el informe no lista los archivos:\n%s", p.salida.String())
	}

	// Solo archivos sin fila: aviso, no error.
	escribir(t, filepath.Join(p.e.mediaDir, filepath.FromSlash(clave)), "de vuelta")
	if err := verificarMedia(t.Context(), p.e); err != nil {
		t.Fatalf("solo archivos sin fila: %v", err)
	}
}

func TestCorrerSubcomandos(t *testing.T) {
	e := entorno{url: "postgres://x@localhost/x", stdout: &bytes.Buffer{}, ahora: time.Now}
	for _, args := range [][]string{{}, {"otro"}, {"restaurar", "de-mas"}, {"verificar-media", "x"}} {
		if err := correr(t.Context(), args, e); err == nil {
			t.Errorf("correr(%v) no falló", args)
		}
	}
	if err := correr(t.Context(), []string{"respaldar", "--nombre", "Mal"}, e); !errors.Is(err, ErrEtiquetaInvalida) {
		t.Errorf("etiqueta inválida: %v", err)
	}
	if err := correr(t.Context(), []string{"respaldar"}, entorno{stdout: &bytes.Buffer{}}); err == nil {
		t.Error("sin DATABASE_URL no falló")
	}
}
