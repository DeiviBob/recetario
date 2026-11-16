package usuarios

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// ParamsArgon2 son los parámetros de argon2id. Viajan dentro del hash, así que
// se pueden subir sin invalidar los hashes viejos.
type ParamsArgon2 struct {
	MemoriaKiB  uint32
	Iteraciones uint32
	Paralelismo uint8
}

// ParamsProduccion son los de ARQUITECTURA §4: m=64 MiB, t=3, p=2.
var ParamsProduccion = ParamsArgon2{MemoriaKiB: 64 * 1024, Iteraciones: 3, Paralelismo: 2}

const (
	bytesSal   = 16
	bytesClave = 32
	// memoriaMaxKiB evita que un hash corrupto pida memoria sin límite.
	memoriaMaxKiB = 1024 * 1024
)

var b64 = base64.RawStdEncoding

// ErrHashInvalido indica un hash guardado que no se entiende.
var ErrHashInvalido = errors.New("hash de contraseña inválido")

// Argon2 hashea y verifica contraseñas con argon2id en formato PHC
// ($argon2id$v=19$m=…,t=…,p=…$sal$clave). Cada hash usa MemoriaKiB de RAM, así
// que la cantidad de hashes simultáneos tiene tope: sin él, un pico de
// ingresos se puede comer la memoria del proceso.
type Argon2 struct {
	params ParamsArgon2
	sem    chan struct{}
	// alHashear es un gancho para tests (medir concurrencia).
	alHashear func()
}

// NuevoArgon2 crea el hasheador con a lo sumo maxSimultaneos hashes a la vez.
func NuevoArgon2(p ParamsArgon2, maxSimultaneos int) *Argon2 {
	if maxSimultaneos < 1 {
		maxSimultaneos = 1
	}
	return &Argon2{params: p, sem: make(chan struct{}, maxSimultaneos)}
}

// Hashear devuelve el hash PHC de la contraseña.
func (a *Argon2) Hashear(ctx context.Context, contrasena string) (string, error) {
	sal := make([]byte, bytesSal)
	if _, err := rand.Read(sal); err != nil {
		return "", fmt.Errorf("generar sal: %w", err)
	}
	clave, err := a.derivar(ctx, contrasena, sal, a.params)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		a.params.MemoriaKiB, a.params.Iteraciones, a.params.Paralelismo,
		b64.EncodeToString(sal), b64.EncodeToString(clave)), nil
}

// Verificar compara en tiempo constante. Un hash mal formado es un error, no un "false".
func (a *Argon2) Verificar(ctx context.Context, contrasena, hash string) (bool, error) {
	p, sal, esperada, err := parsearHash(hash)
	if err != nil {
		return false, err
	}
	clave, err := a.derivar(ctx, contrasena, sal, p)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(clave, esperada) == 1, nil
}

func (a *Argon2) derivar(ctx context.Context, contrasena string, sal []byte, p ParamsArgon2) ([]byte, error) {
	select {
	case a.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("esperar para hashear: %w", ctx.Err())
	}
	defer func() { <-a.sem }()
	if a.alHashear != nil {
		a.alHashear()
	}
	return argon2.IDKey([]byte(contrasena), sal, p.Iteraciones, p.MemoriaKiB, p.Paralelismo, bytesClave), nil
}

func parsearHash(hash string) (ParamsArgon2, []byte, []byte, error) {
	partes := strings.Split(hash, "$")
	// "", "argon2id", "v=19", "m=…,t=…,p=…", sal, clave
	if len(partes) != 6 || partes[0] != "" || partes[1] != "argon2id" {
		return ParamsArgon2{}, nil, nil, ErrHashInvalido
	}
	var version int
	if _, err := fmt.Sscanf(partes[2], "v=%d", &version); err != nil || version != argon2.Version {
		return ParamsArgon2{}, nil, nil, ErrHashInvalido
	}
	var p ParamsArgon2
	if _, err := fmt.Sscanf(partes[3], "m=%d,t=%d,p=%d", &p.MemoriaKiB, &p.Iteraciones, &p.Paralelismo); err != nil ||
		p.MemoriaKiB == 0 || p.MemoriaKiB > memoriaMaxKiB || p.Iteraciones == 0 || p.Paralelismo == 0 {
		return ParamsArgon2{}, nil, nil, ErrHashInvalido
	}
	sal, err := b64.DecodeString(partes[4])
	if err != nil || len(sal) == 0 {
		return ParamsArgon2{}, nil, nil, ErrHashInvalido
	}
	clave, err := b64.DecodeString(partes[5])
	if err != nil || len(clave) == 0 {
		return ParamsArgon2{}, nil, nil, ErrHashInvalido
	}
	return p, sal, clave, nil
}
