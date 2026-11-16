package limite

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

type reloj struct{ t time.Time }

func (r *reloj) ahora() time.Time        { return r.t }
func (r *reloj) avanzar(d time.Duration) { r.t = r.t.Add(d) }

func nuevo() (*EnMemoria, *reloj) {
	r := &reloj{t: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}
	return NuevoEnMemoria(r.ahora), r
}

func TestPermiteHastaElMaximo(t *testing.T) {
	l, r := nuevo()
	regla := Regla{Max: 3, Ventana: time.Minute}
	for i := range 3 {
		if ok, _ := l.Permitir("ip:1", regla); !ok {
			t.Fatalf("intento %d rechazado", i+1)
		}
	}
	ok, espera := l.Permitir("ip:1", regla)
	if ok {
		t.Fatal("el cuarto intento debería rechazarse")
	}
	if espera != time.Minute {
		t.Errorf("espera = %v, se esperaba 1m", espera)
	}

	r.avanzar(40 * time.Second)
	if _, espera := l.Permitir("ip:1", regla); espera != 20*time.Second {
		t.Errorf("espera = %v, se esperaba 20s", espera)
	}

	r.avanzar(20 * time.Second)
	if ok, _ := l.Permitir("ip:1", regla); !ok {
		t.Fatal("al terminar la ventana debería volver a permitir")
	}
}

func TestClavesIndependientes(t *testing.T) {
	l, _ := nuevo()
	regla := Regla{Max: 1, Ventana: time.Hour}
	if ok, _ := l.Permitir("a", regla); !ok {
		t.Fatal("a")
	}
	if ok, _ := l.Permitir("b", regla); !ok {
		t.Fatal("b no debería verse afectada por a")
	}
	if ok, _ := l.Permitir("a", regla); ok {
		t.Fatal("a debería estar limitada")
	}
}

func TestBarreVentanasVencidas(t *testing.T) {
	l, r := nuevo()
	regla := Regla{Max: 1, Ventana: 10 * time.Second}
	for i := range 100 {
		l.Permitir(fmt.Sprint("ip:", i), regla)
	}
	r.avanzar(2 * time.Minute)
	l.Permitir("otra", regla)
	if n := l.Tamano(); n != 1 {
		t.Fatalf("quedaron %d claves, se esperaba 1", n)
	}
}

func TestConcurrente(t *testing.T) {
	l, _ := nuevo()
	regla := Regla{Max: 50, Ventana: time.Minute}
	var wg sync.WaitGroup
	var mu sync.Mutex
	permitidos := 0
	for range 200 {
		wg.Go(func() {
			if ok, _ := l.Permitir("x", regla); ok {
				mu.Lock()
				permitidos++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if permitidos != 50 {
		t.Fatalf("permitidos = %d, se esperaba 50", permitidos)
	}
}

func TestSinLimite(t *testing.T) {
	for range 1000 {
		if ok, _ := (SinLimite{}).Permitir("x", Regla{Max: 1, Ventana: time.Hour}); !ok {
			t.Fatal("SinLimite rechazó")
		}
	}
}
