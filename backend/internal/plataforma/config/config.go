// Package config lee la configuración del proceso desde variables de entorno
// y la valida al iniciar: si falta algo obligatorio, el servidor no arranca.
package config

import (
	"errors"
	"fmt"
	"log/slog"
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
}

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
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return c, nil
}
