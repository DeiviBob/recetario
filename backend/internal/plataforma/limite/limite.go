// Package limite implementa el rate limit en memoria (ARQUITECTURA §4). La
// interfaz Limitador permite pasarlo a Redis cuando haya varias instancias.
package limite

import (
	"sync"
	"time"
)

// Regla es "como mucho Max intentos por Ventana".
type Regla struct {
	Max     int
	Ventana time.Duration
}

// Limitador cuenta intentos por clave.
type Limitador interface {
	// Permitir registra un intento para la clave. Si se pasó del máximo,
	// devuelve false y cuánto falta para que se libere.
	Permitir(clave string, r Regla) (bool, time.Duration)
}

// SinLimite deja pasar todo. Solo para dev/e2e (config LIMITES_DESACTIVADOS).
type SinLimite struct{}

// Permitir siempre deja pasar.
func (SinLimite) Permitir(string, Regla) (bool, time.Duration) { return true, 0 }

// intervaloBarrido es cada cuánto se borran las ventanas vencidas.
const intervaloBarrido = time.Minute

type ventana struct {
	fin    time.Time
	cuenta int
}

// EnMemoria es un limitador de ventana fija. Es seguro para uso concurrente.
// No lanza goroutines: barre las ventanas vencidas como mucho una vez por minuto,
// en una llamada a Permitir.
type EnMemoria struct {
	ahora func() time.Time

	mu            sync.Mutex
	ventanas      map[string]*ventana
	ultimoBarrido time.Time
}

// NuevoEnMemoria crea el limitador. ahora es el reloj (time.Now en main).
func NuevoEnMemoria(ahora func() time.Time) *EnMemoria {
	return &EnMemoria{ahora: ahora, ventanas: map[string]*ventana{}, ultimoBarrido: ahora()}
}

// Permitir implementa Limitador.
func (l *EnMemoria) Permitir(clave string, r Regla) (bool, time.Duration) {
	ahora := l.ahora()
	l.mu.Lock()
	defer l.mu.Unlock()

	if ahora.Sub(l.ultimoBarrido) >= intervaloBarrido {
		for k, v := range l.ventanas {
			if !ahora.Before(v.fin) {
				delete(l.ventanas, k)
			}
		}
		l.ultimoBarrido = ahora
	}

	v, ok := l.ventanas[clave]
	if !ok || !ahora.Before(v.fin) {
		v = &ventana{fin: ahora.Add(r.Ventana)}
		l.ventanas[clave] = v
	}
	if v.cuenta >= r.Max {
		return false, v.fin.Sub(ahora)
	}
	v.cuenta++
	return true, 0
}

// Tamano es la cantidad de claves en memoria (para tests).
func (l *EnMemoria) Tamano() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.ventanas)
}
