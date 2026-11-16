package usuarios

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Parámetros chicos para que los tests sean rápidos (los de producción se prueban una vez).
var paramsTest = ParamsArgon2{MemoriaKiB: 64, Iteraciones: 1, Paralelismo: 1}

func TestArgon2_HashearYVerificar(t *testing.T) {
	h := NuevoArgon2(paramsTest, 2)
	hash, err := h.Hashear(t.Context(), "contraseña larga")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Fatalf("formato PHC inesperado: %q", hash)
	}
	if strings.Contains(hash, "contraseña") {
		t.Fatal("la contraseña aparece en el hash")
	}
	ok, err := h.Verificar(t.Context(), "contraseña larga", hash)
	if err != nil || !ok {
		t.Fatalf("Verificar correcta = %v, %v", ok, err)
	}
	ok, err = h.Verificar(t.Context(), "contraseña largA", hash)
	if err != nil || ok {
		t.Fatalf("Verificar incorrecta = %v, %v", ok, err)
	}
	otro, _ := h.Hashear(t.Context(), "contraseña larga")
	if otro == hash {
		t.Fatal("dos hashes iguales: falta la sal aleatoria")
	}
}

func TestArgon2_ParametrosDentroDelHash(t *testing.T) {
	// Un hash hecho con otros parámetros se verifica con los suyos, no con los actuales.
	viejo, err := NuevoArgon2(ParamsArgon2{MemoriaKiB: 32, Iteraciones: 2, Paralelismo: 1}, 1).Hashear(t.Context(), "12345678")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := NuevoArgon2(paramsTest, 1).Verificar(t.Context(), "12345678", viejo)
	if err != nil || !ok {
		t.Fatalf("Verificar = %v, %v", ok, err)
	}
}

func TestArgon2_ParametrosDeProduccion(t *testing.T) {
	if testing.Short() {
		t.Skip("argon2 con 64 MiB")
	}
	h := NuevoArgon2(ParamsProduccion, 1)
	hash, err := h.Hashear(t.Context(), "12345678")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("hash = %q", hash)
	}
}

func TestArgon2_HashMalFormado(t *testing.T) {
	h := NuevoArgon2(paramsTest, 1)
	for _, malo := range []string{
		"",
		"texto",
		"$argon2i$v=19$m=64,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=64,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=x,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=64,t=1,p=1$!!!$aGFzaA",
		"$argon2id$v=19$m=99999999,t=1,p=1$c2FsdA$aGFzaA",
	} {
		if _, err := h.Verificar(t.Context(), "12345678", malo); err == nil {
			t.Errorf("Verificar(%q) no dio error", malo)
		}
	}
}

func TestArgon2_LimitaConcurrencia(t *testing.T) {
	h := NuevoArgon2(paramsTest, 2)
	var activos, maximo atomic.Int32
	h.alHashear = func() {
		n := activos.Add(1)
		for {
			m := maximo.Load()
			if n <= m || maximo.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		activos.Add(-1)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { _, _ = h.Hashear(t.Context(), "12345678") })
	}
	wg.Wait()
	if m := maximo.Load(); m > 2 {
		t.Fatalf("hubo %d hashes a la vez, el tope es 2", m)
	}
}

func TestArgon2_RespetaElContexto(t *testing.T) {
	h := NuevoArgon2(paramsTest, 1)
	h.sem <- struct{}{} // ocupa el único lugar
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.Hashear(ctx, "12345678"); err == nil {
		t.Fatal("con el semáforo lleno y el contexto cancelado debería fallar")
	}
}
