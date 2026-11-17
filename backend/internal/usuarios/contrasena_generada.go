package usuarios

import (
	"crypto/rand"
	"fmt"
	"io"
	"math/big"
)

// Alfabetos de GenerarContrasena (ARQUITECTURA §4). Sin caracteres que se confunden al
// leerlos (0 O o 1 l I, y tampoco L) ni signos que molestan al pegar en una terminal:
// comillas, espacio, barra invertida, ni los que el shell interpreta sin comillas
// (! $ & # ~ ; | ^ * ( ) < > ? [ ] { }).
const (
	AlfabetoMayusculas = "ABCDEFGHJKMNPQRSTUVWXYZ"
	AlfabetoMinusculas = "abcdefghijkmnpqrstuvwxyz"
	AlfabetoDigitos    = "23456789"
	AlfabetoSignos     = "%+,-.:=@_"
	// LargoContrasenaGenerada es el largo de las contraseñas que genera el sistema.
	LargoContrasenaGenerada = 12
)

var clasesContrasena = []string{AlfabetoMayusculas, AlfabetoMinusculas, AlfabetoDigitos, AlfabetoSignos}

// GenerarContrasena devuelve una contraseña de LargoContrasenaGenerada caracteres con al
// menos una mayúscula, una minúscula, un dígito y un signo: uno de cada clase, el resto
// del conjunto unido, y todo mezclado con un shuffle uniforme (Fisher–Yates). Cada
// elección es uniforme (rand.Int, sin sesgo de módulo). r es crypto/rand.Reader fuera de
// los tests (nil = crypto/rand.Reader).
func GenerarContrasena(r io.Reader) (string, error) {
	if r == nil {
		r = rand.Reader
	}
	todos := ""
	for _, c := range clasesContrasena {
		todos += c
	}
	out := make([]byte, 0, LargoContrasenaGenerada)
	for _, c := range clasesContrasena {
		i, err := uniforme(r, len(c))
		if err != nil {
			return "", err
		}
		out = append(out, c[i])
	}
	for len(out) < LargoContrasenaGenerada {
		i, err := uniforme(r, len(todos))
		if err != nil {
			return "", err
		}
		out = append(out, todos[i])
	}
	for i := len(out) - 1; i > 0; i-- {
		j, err := uniforme(r, i+1)
		if err != nil {
			return "", err
		}
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

// uniforme es un entero uniforme en [0, n).
func uniforme(r io.Reader, n int) (int, error) {
	v, err := rand.Int(r, big.NewInt(int64(n)))
	if err != nil {
		return 0, fmt.Errorf("generar contraseña: %w", err)
	}
	return int(v.Int64()), nil
}
