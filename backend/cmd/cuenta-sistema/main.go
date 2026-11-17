// Comando cuenta-sistema: crea la cuenta oficial @recetario (catálogo de plantillas, sin
// tope de recetas; ARQUITECTURA §13.38) o rota su contraseña.
//
//	DATABASE_URL  base (obligatoria)
//	--rotar       genera una contraseña nueva y cierra todas las sesiones de la cuenta
//
// Sin flags: si @recetario no existe la crea, genera una contraseña y la imprime una sola
// vez; si ya existe no hace nada y no imprime ninguna. La contraseña solo sale por stdout:
// no se loguea ni se guarda, en la base queda su hash argon2id.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"recetario/internal/plataforma/db"
	"recetario/internal/plataforma/limite"
	"recetario/internal/usuarios"
	"recetario/internal/usuarios/postgres"
)

func main() {
	if err := correr(context.Background(), os.Args[1:], os.Getenv("DATABASE_URL"), os.Stdout, os.Stderr,
		usuarios.ParamsProduccion); err != nil {
		fmt.Fprintln(os.Stderr, "cuenta-sistema:", err)
		os.Exit(1)
	}
}

// correr es el comando entero; los tests lo llaman con su base y parámetros de argon2 baratos.
func correr(ctx context.Context, args []string, url string, stdout, stderr io.Writer, argon usuarios.ParamsArgon2) error {
	flags := flag.NewFlagSet("cuenta-sistema", flag.ContinueOnError)
	flags.SetOutput(stderr)
	rotar := flags.Bool("rotar", false, "genera una contraseña nueva y cierra todas las sesiones de la cuenta")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("argumentos de más: %v", flags.Args())
	}
	if url == "" {
		return errors.New("falta DATABASE_URL")
	}
	pool, err := db.Conectar(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	// El limitador no se usa: el comando no pasa por ingreso ni registro.
	svc := usuarios.NuevoServicio(postgres.NuevoRepositorio(pool), usuarios.NuevoArgon2(argon, 1), limite.NuevoEnMemoria(time.Now), time.Now)

	contrasena, err := usuarios.GenerarContrasena(nil)
	if err != nil {
		return err
	}
	if *rotar {
		if err := svc.RotarContrasenaSistema(ctx, contrasena); err != nil {
			return err
		}
		mostrar(stdout, contrasena, "Se cerraron todas las sesiones de la cuenta.")
		return nil
	}
	creada, err := svc.CrearCuentaSistema(ctx, contrasena)
	if err != nil {
		return err
	}
	if !creada {
		fmt.Fprintf(stderr, "%s ya existe: no se cambió nada. Para una contraseña nueva: make cuenta-sistema rotar=1\n",
			usuarios.NickSistema.Mostrar())
		return nil
	}
	mostrar(stdout, contrasena, "Se creó la cuenta de sistema (sin tope de recetas).")
	return nil
}

func mostrar(w io.Writer, contrasena, detalle string) {
	fmt.Fprintf(w, `%s

  Nick:        %s
  Contraseña:  %s

ATENCIÓN: guardala ahora. No se vuelve a mostrar y no se guarda en ningún lado
(en la base queda solo su hash). Si la perdés: make cuenta-sistema rotar=1
`, detalle, usuarios.NickSistema.Mostrar(), contrasena)
}
