// Comando respaldo: respalda y restaura la base de desarrollo y sus fotos (MEDIA_DIR).
//
//	respaldar --nombre <etiqueta> --destino <dir>   → <dir>/<AAAA-MM-DD-HHMM>-<etiqueta>/
//	restaurar --desde <carpeta>                     → borra la base y MEDIA_DIR y los repone
//	verificar-media                                 → filas de media sin archivos y archivos sin fila
//
//	DATABASE_URL   base (obligatoria)
//	MEDIA_DIR      fotos; por defecto ./data/media, igual que el servidor (se corre desde backend/)
//	RESPALDO_EXEC  prefijo para correr pg_dump/pg_restore; por defecto "docker compose exec -T db",
//	               así se usa la misma versión de Postgres que la base (los tests lo cambian)
//	CARGA_DB, E2E_DB  bases contra las que restaurar se niega a correr
//
// Se usa con make respaldo / make restaurar / make verificar-media (ver README).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"recetario/internal/plataforma/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	e := entornoDelProceso()
	if err := correr(ctx, os.Args[1:], e); err != nil {
		fmt.Fprintln(os.Stderr, "respaldo:", err)
		stop()
		os.Exit(1)
	}
}

// entorno es todo lo que el comando toma de afuera; los tests arman el suyo.
type entorno struct {
	url      string
	mediaDir string
	// exec es el prefijo con el que se corren las herramientas de Postgres.
	exec            []string
	basesProhibidas []string
	stdin           io.Reader
	stdout          io.Writer
	ahora           func() time.Time
	// espacioLibre devuelve los bytes disponibles en el sistema de archivos de dir.
	espacioLibre func(dir string) (uint64, error)
}

func entornoDelProceso() entorno {
	mediaDir := os.Getenv("MEDIA_DIR")
	if mediaDir == "" {
		mediaDir = config.MediaDirDev
	}
	prefijo := strings.Fields(os.Getenv("RESPALDO_EXEC"))
	if len(prefijo) == 0 {
		prefijo = []string{"docker", "compose", "exec", "-T", "db"}
	}
	prohibidas := []string{"recetario_carga", "recetario_e2e"}
	for _, v := range []string{"CARGA_DB", "E2E_DB"} {
		if b := os.Getenv(v); b != "" {
			prohibidas = append(prohibidas, b)
		}
	}
	return entorno{
		url:             os.Getenv("DATABASE_URL"),
		mediaDir:        mediaDir,
		exec:            prefijo,
		basesProhibidas: prohibidas,
		stdin:           os.Stdin,
		stdout:          os.Stdout,
		ahora:           time.Now,
		espacioLibre:    espacioLibre,
	}
}

// correr es el comando entero: los tests lo llaman con su entorno.
func correr(ctx context.Context, args []string, e entorno) error {
	if len(args) == 0 {
		return errors.New("falta el subcomando: respaldar, restaurar o verificar-media")
	}
	if e.url == "" {
		return errors.New("falta DATABASE_URL")
	}
	sub, resto := args[0], args[1:]
	flags := flag.NewFlagSet(sub, flag.ContinueOnError)
	flags.SetOutput(e.stdout)
	switch sub {
	case "respaldar":
		nombre := flags.String("nombre", "", "etiqueta del respaldo ([a-z0-9-])")
		destino := flags.String("destino", "../respaldos", "directorio donde se crea la carpeta del respaldo")
		if err := parsear(flags, resto); err != nil {
			return err
		}
		carpeta, err := respaldar(ctx, e, *nombre, *destino)
		if err != nil {
			return err
		}
		fmt.Fprintf(e.stdout, "Respaldo listo en %s\nGuardá una copia fuera de esta máquina.\n", carpeta)
		return nil
	case "restaurar":
		desde := flags.String("desde", "", "carpeta del respaldo (con manifiesto.json)")
		if err := parsear(flags, resto); err != nil {
			return err
		}
		return restaurar(ctx, e, *desde)
	case "verificar-media":
		if err := parsear(flags, resto); err != nil {
			return err
		}
		return verificarMedia(ctx, e)
	default:
		return fmt.Errorf("subcomando desconocido %q: respaldar, restaurar o verificar-media", sub)
	}
}

func parsear(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("argumentos de más: %v", flags.Args())
	}
	return nil
}
