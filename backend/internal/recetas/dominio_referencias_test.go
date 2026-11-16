package recetas

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"recetario/internal/plataforma/casos"
)

type segmentoJSON struct {
	Ref   string `json:"ref,omitempty"`
	Texto string `json:"texto"`
}

type parseoJSON struct {
	Segmentos []segmentoJSON `json:"segmentos"`
	IDs       []string       `json:"ids"`
}

func TestParsearReferencias_CasosCompartidos(t *testing.T) {
	archivo := casos.Cargar[string, parseoJSON](t, "referencias.json")
	if len(archivo.Casos) == 0 {
		t.Fatal("referencias.json no trae casos")
	}
	for _, c := range archivo.Casos {
		t.Run(c.Nombre, func(t *testing.T) {
			if !c.TieneEsperado || c.Esperado == nil {
				t.Fatalf("caso sin esperado")
			}
			segs, ids := ParsearReferencias(c.Entrada)
			got := parseoJSON{Segmentos: make([]segmentoJSON, len(segs)), IDs: make([]string, len(ids))}
			for i, s := range segs {
				got.Segmentos[i] = segmentoJSON{Texto: s.Texto}
				if s.Ref != uuid.Nil {
					got.Segmentos[i].Ref = s.Ref.String()
				}
			}
			for i, id := range ids {
				got.IDs[i] = id.String()
			}
			if !slices.Equal(got.Segmentos, c.Esperado.Segmentos) {
				t.Errorf("segmentos = %+v, se esperaba %+v", got.Segmentos, c.Esperado.Segmentos)
			}
			if !slices.Equal(got.IDs, c.Esperado.IDs) {
				t.Errorf("ids = %q, se esperaba %q", got.IDs, c.Esperado.IDs)
			}
		})
	}
}

func uuidN(n int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("019a2b3c-0000-7000-8000-%012d", n))
}

func ref(id uuid.UUID, texto string) string { return "[[" + id.String() + "|" + texto + "]]" }

func TestReferenciasDe_RecorrePasosNotasYObservaciones(t *testing.T) {
	a, b, c := uuidN(1), uuidN(2), uuidN(3)
	nota := "Ver " + ref(b, "b")
	cont := Contenido{
		Ingredientes:  []Ingrediente{{Nombre: "x"}, {Nombre: "y", Nota: &nota}},
		Pasos:         []Paso{{Texto: "Usar " + ref(a, "a") + " y " + ref(b, "otra vez b")}},
		Observaciones: []Observacion{{Texto: ref(c, "c") + ref(a, "a")}},
	}
	refs := ReferenciasDe(cont)
	// Orden de aparición: ingredientes (notas), pasos, observaciones; ids sin repetir.
	if got, want := IDsDe(refs), []uuid.UUID{b, a, c}; !slices.Equal(got, want) {
		t.Fatalf("ids = %v, se esperaba %v", got, want)
	}
	if refs[0].Campo != "ingredientes[1].nota" || refs[1].Campo != "pasos[0].texto" || refs[2].Campo != "observaciones[0].texto" {
		t.Fatalf("campos = %+v", refs)
	}
}

func TestValidarReferencias_PropiaYTope(t *testing.T) {
	yo := uuidN(99)
	cont := Contenido{Pasos: []Paso{{Texto: "Ver " + ref(yo, "esta")}}}
	err := ValidarReferencias(ReferenciasDe(cont), yo)
	var v *ErrorValidacion
	if !errors.As(err, &v) || len(v.Campos) != 1 || v.Campos[0].Campo != "pasos[0].texto" ||
		!errors.Is(v.Campos[0].Err, ErrReferenciaPropia) || v.Campos[0].Ref == nil || *v.Campos[0].Ref != yo {
		t.Fatalf("err = %v, se esperaba referencia_propia en pasos[0].texto", err)
	}

	texto := ""
	for i := range ReferenciasMax + 1 {
		texto += ref(uuidN(i), "r")
	}
	cont = Contenido{Pasos: []Paso{{Texto: texto}}}
	err = ValidarReferencias(ReferenciasDe(cont), uuid.Nil)
	if !errors.As(err, &v) || v.Campos[0].Campo != "referencias" || !errors.Is(v.Campos[0].Err, ErrDemasiadasReferencias) {
		t.Fatalf("err = %v, se esperaba demasiadas_referencias", err)
	}

	cont = Contenido{Pasos: []Paso{{Texto: texto[:len(texto)-len(ref(uuidN(0), "r"))]}}}
	if err := ValidarReferencias(ReferenciasDe(cont), uuid.Nil); err != nil {
		t.Fatalf("%d referencias deberían valer: %v", ReferenciasMax, err)
	}
}

func TestParsearReferencias_UUIDNuloEsTexto(t *testing.T) {
	texto := "Ver [[00000000-0000-0000-0000-000000000000|x]]"
	segs, ids := ParsearReferencias(texto)
	if len(ids) != 0 || len(segs) != 1 || segs[0].Texto != texto {
		t.Fatalf("segs = %+v, ids = %v", segs, ids)
	}
}

func TestParsearReferencias_RecorteComoElFront(t *testing.T) {
	id := uuidN(7)
	segs, _ := ParsearReferencias("[[" + id.String() + "|\u00a0x\u3000]]")
	if len(segs) != 1 || segs[0].Texto != "x" {
		t.Fatalf("segs = %+v", segs)
	}
	segs, _ = ParsearReferencias("[[" + id.String() + "|\ufeffx]]")
	if len(segs) != 1 || segs[0].Texto != "\ufeffx" {
		t.Fatalf("U+FEFF no es espacio: segs = %+v", segs)
	}
}

func TestAvisoDeCiclo_OcultaLasQueNoVe(t *testing.T) {
	a, b, c := uuidN(1), uuidN(2), uuidN(3)
	aviso := AvisoDeCiclo([]uuid.UUID{a, b, c, a}, map[uuid.UUID]string{a: "A", c: "C"})
	want := []ResumenRef{{a, "A"}, {c, "C"}, {a, "A"}}
	if aviso.Codigo != AvisoCicloReferencias || aviso.Ocultas != 1 || !slices.Equal(aviso.Recetas, want) {
		t.Fatalf("aviso = %+v", aviso)
	}
}
