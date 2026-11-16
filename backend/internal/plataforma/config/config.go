// Package config lee la configuración del proceso desde variables de entorno
// y la valida al iniciar: si falta algo obligatorio, el servidor no arranca.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
)

// Entorno distingue desarrollo de producción (afecta, por ejemplo, la cookie Secure).
type Entorno string

// Entornos válidos.
const (
	EntornoDev  Entorno = "dev"
	EntornoProd Entorno = "prod"
)

// Config es la configuración ya validada.
type Config struct {
	DatabaseURL string
	HTTPAddr    string
	Entorno     Entorno
	LogNivel    slog.Level
	// OrigenesPermitidos son los Origin aceptados en métodos que escriben (CSRF, ARQUITECTURA §4).
	OrigenesPermitidos []string
	// LimitesDesactivados apaga el rate limit. Solo se acepta en dev (lo usa el e2e).
	LimitesDesactivados bool
	// MediaDir es el directorio de las fotos (almacén en disco, ARQUITECTURA §8).
	MediaDir string
	// MediaMemoriaBytes es el presupuesto de memoria para procesar fotos a la vez.
	MediaMemoriaBytes int64
}

// MediaDirDev es el directorio de fotos por defecto en desarrollo.
const MediaDirDev = "./data/media"

// mediaMemoriaMBPorDefecto alcanza para ~4 fotos de 12 MP a la vez (media.BytesPorPixel).
const mediaMemoriaMBPorDefecto = 512

// OrigenDev es el origen de Vite en desarrollo.
const OrigenDev = "http://localhost:5173"

// ErrFaltaVariable indica una variable obligatoria sin valor.
var ErrFaltaVariable = errors.New("falta una variable de entorno obligatoria")

// ErrValorInvalido indica una variable con un valor que no se entiende.
var ErrValorInvalido = errors.New("valor de variable de entorno inválido")

// Cargar arma la Config. Recibe la función de lectura (os.LookupEnv en main)
// para poder testearla sin tocar el entorno real.
func Cargar(leer func(string) (string, bool)) (Config, error) {
	valor := func(nombre, porDefecto string) string {
		if v, ok := leer(nombre); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return porDefecto
	}

	c := Config{
		DatabaseURL: valor("DATABASE_URL", ""),
		HTTPAddr:    valor("HTTP_ADDR", ":8080"),
		Entorno:     Entorno(valor("ENTORNO", string(EntornoDev))),
	}

	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("%w: DATABASE_URL", ErrFaltaVariable))
	}
	if c.Entorno != EntornoDev && c.Entorno != EntornoProd {
		errs = append(errs, fmt.Errorf("%w: ENTORNO=%q (dev|prod)", ErrValorInvalido, c.Entorno))
	}
	if err := c.LogNivel.UnmarshalText([]byte(valor("LOG_NIVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("%w: LOG_NIVEL (debug|info|warn|error): %w", ErrValorInvalido, err))
	}

	origenes := valor("ORIGENES_PERMITIDOS", "")
	switch {
	case origenes != "":
		for _, o := range strings.Split(origenes, ",") {
			o = strings.TrimRight(strings.TrimSpace(o), "/")
			if !origenValido(o) {
				errs = append(errs, fmt.Errorf("%w: ORIGENES_PERMITIDOS tiene %q (se espera esquema://host[:puerto])", ErrValorInvalido, o))
				continue
			}
			c.OrigenesPermitidos = append(c.OrigenesPermitidos, o)
		}
	case c.Entorno == EntornoDev:
		c.OrigenesPermitidos = []string{OrigenDev}
	default:
		errs = append(errs, fmt.Errorf("%w: ORIGENES_PERMITIDOS (obligatoria fuera de dev)", ErrFaltaVariable))
	}

	switch v := valor("LIMITES_DESACTIVADOS", "0"); v {
	case "0", "false":
	case "1", "true":
		if c.Entorno != EntornoDev {
			errs = append(errs, fmt.Errorf("%w: LIMITES_DESACTIVADOS solo se permite con ENTORNO=dev", ErrValorInvalido))
		}
		c.LimitesDesactivados = true
	default:
		errs = append(errs, fmt.Errorf("%w: LIMITES_DESACTIVADOS=%q (0|1)", ErrValorInvalido, v))
	}

	switch c.MediaDir = valor("MEDIA_DIR", ""); {
	case c.MediaDir != "":
	case c.Entorno == EntornoDev:
		c.MediaDir = MediaDirDev
	default:
		errs = append(errs, fmt.Errorf("%w: MEDIA_DIR (obligatoria fuera de dev)", ErrFaltaVariable))
	}
	mb, err := strconv.Atoi(valor("MEDIA_MEMORIA_MB", strconv.Itoa(mediaMemoriaMBPorDefecto)))
	if err != nil || mb <= 0 {
		errs = append(errs, fmt.Errorf("%w: MEDIA_MEMORIA_MB (entero mayor que 0)", ErrValorInvalido))
	}
	c.MediaMemoriaBytes = int64(mb) << 20

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return c, nil
}

// origenValido acepta "esquema://host[:puerto]" sin ruta, como llega en el header Origin.
func origenValido(o string) bool {
	u, err := url.Parse(o)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.Path == "" && u.RawQuery == "" && u.User == nil
}
